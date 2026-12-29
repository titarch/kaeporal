// Package player is kaeporal's player side: set up once, then at each start update, install the current game and play.
package player

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/invite"
	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/roomurl"
)

// ErrRestarted: kaeporal updated itself and ran the new version to its end; RestartCode is its exit code.
var ErrRestarted = errors.New("restarted after an update")

var RestartCode int

// Options are what main gives Run.
type Options struct {
	Layout      Layout
	Version     string
	ManifestURL string
	PublicKey   string
	Args        []string
	In          io.Reader
	Out         io.Writer
}

type runner struct {
	Options
	log *os.File
	in  *bufio.Reader

	mu    sync.Mutex
	notes []string

	splitCLI   bool
	game       string // the game program, as the builder names its folder
	unlock     func()
	invite     invite.Invite
	hostFixes  bool // the player's yes to the host's fixes
	sendStatus bool // the player's yes to logs, which covers the live status
}

func (r *runner) say(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	fmt.Fprintln(r.Out, line)
	r.note("%s", line)
}

// note logs a kaeporal line and keeps it, so a cut log still sends it
func (r *runner) note(format string, a ...any) {
	line := time.Now().Format(time.TimeOnly) + " kaeporal: " + fmt.Sprintf(format, a...)
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintln(r.log, line)
	if len(r.notes) == maxNotes {
		r.notes = r.notes[1:]
	}
	r.notes = append(r.notes, line)
}

const maxNotes = 200

// Run does one start: setup when needed, updates, the current game, then play until the game closes.
func Run(ctx context.Context, o Options) (err error) {
	l := o.Layout
	if err := os.MkdirAll(l.Logs(), 0o700); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(l.Logs(), "kaeporal-"+time.Now().Format("20060102-150405")+".log"))
	if err != nil {
		return err
	}
	defer f.Close()
	r := &runner{Options: o, log: f, in: bufio.NewReader(o.In)}
	var cfg Config
	defer func() {
		if err != nil && !errors.Is(err, ErrRestarted) {
			fmt.Fprintf(f, "%s kaeporal: error: %v\n", time.Now().Format(time.TimeOnly), err)
		}
		// (restarted: the new version sends the log, once it is done)
		if cfg.SendLogs != nil && *cfg.SendLogs && !errors.Is(err, ErrRestarted) {
			r.upload(cfg.Invite, f.Name())
		}
	}()
	r.say("kaeporal %s, log %s", o.Version, f.Name())
	unlock, err := lock(filepath.Join(l.Root, "kaeporal.lock"))
	if err != nil {
		return errors.New("kaeporal is already running: use the other window")
	}
	var once sync.Once
	r.unlock = func() { once.Do(unlock) }
	defer r.unlock()
	cleanOld()
	os.RemoveAll(filepath.Join(l.Root, "tree")) // (the patched tree of kaeporal 0.1.x)

	if cfg, err = r.config(); err != nil {
		return err
	}
	r.say("checking versions")
	v, err := manifest.Fetch(ctx, o.ManifestURL, o.PublicKey)
	if err != nil {
		return err
	}
	var st State
	_ = readJSON(l.State(), &st)
	if v.Serial < st.Serial {
		return fmt.Errorf("versions.json serial %d is older than the %d this PC saw: refusing a downgrade", v.Serial, st.Serial)
	}
	st.Serial = v.Serial
	if err := writeJSON(l.State(), st); err != nil {
		return err
	}
	if o.Version != "dev" && newer(v.Kaeporal.Version, o.Version) {
		if os.Getenv("KAEPORAL_UPDATED_TO") == v.Kaeporal.Version {
			return fmt.Errorf("updated to %s but this program says %s: the release is wrong, tell the host", v.Kaeporal.Version, o.Version)
		}
		return r.selfUpdate(ctx, v.Kaeporal)
	}
	act, err := r.active(ctx, cfg.Invite)
	if err != nil {
		return err
	}
	if act.Zootr != v.Zootr.Version {
		return fmt.Errorf("the host made this game with zootr %s but versions.json names %s: the host must align them", act.Zootr, v.Zootr.Version)
	}
	if err := r.prepareDiagnostics(ctx, v); err != nil {
		return err
	}
	builderSrc, longshot := os.Getenv("KAEPORAL_BUILDER"), v.Longshot.Version
	if builderSrc != "" {
		longshot = "override:" + builderSrc
	}
	_, built := r.buildInfo(ctx)
	p := Decide(st, v.Zootr.Version, longshot, act.Game, built)
	if _, err := os.Stat(l.Zootr()); err != nil {
		p.Zootr = true
	}
	if _, err := os.Stat(l.Builder()); err != nil {
		p.Longshot = true
	}

	if p.Zootr {
		r.say("getting zootr %s", v.Zootr.Version)
		if err := r.tool(ctx, v.Zootr, l.Zootr()); err != nil {
			return err
		}
		st.Zootr = v.Zootr.Version
	}
	if p.Longshot {
		r.say("getting the Longshot builder %s", longshot)
		if builderSrc != "" {
			err = copyFile(builderSrc, l.Builder())
		} else {
			err = r.tool(ctx, v.Longshot, l.Builder())
		}
		if err != nil {
			return err
		}
		st.Longshot = longshot
	}
	if err := writeJSON(l.State(), st); err != nil {
		return err
	}
	if err := r.zootrConfig(cfg, act.Zootr); err != nil {
		return err
	}
	if !p.Slot && checksHistory(act.Zootr) {
		if err := l.checkInstalled(act, cfg.Invite.Player); err != nil {
			r.say("refreshing the installed slot (%v)", err)
			p.Slot, p.Update = true, !p.Build
		}
	}
	if p.Slot {
		if err := r.slot(ctx, cfg, act); err != nil {
			return err
		}
		if checksHistory(act.Zootr) {
			if err := l.checkInstalled(act, cfg.Invite.Player); err != nil {
				return fmt.Errorf("checking the new zootr install: %w", err)
			}
		}
	}
	// every start: an upgrade from Longshot 3 keeps the game but has no trust.json yet
	if err := r.trustSeed(ctx); err != nil {
		return fmt.Errorf("accepting the seed's code: %w", err)
	}
	if _, ok := r.buildInfo(ctx); !ok && !p.Build {
		p.Update = true
	}
	switch {
	case p.Build:
		r.say("building the game from your dump: 10 to 45 minutes the first time")
		if err := r.builder(ctx, "build", "--profile", l.Profile(), "--game", cfg.Dump, "--language", cfg.Language); err != nil {
			return err
		}
		st.Built = longshot
	case p.Update:
		r.say("rebuilding the game: a new seed or a new Longshot")
		if err := r.builder(ctx, "build", "--profile", l.Profile()); err != nil {
			return err
		}
	}
	game, ok := r.buildInfo(ctx)
	if !ok {
		return errors.New("Longshot says the game is not built for this seed: the log has the build's lines")
	}
	r.game = game
	if gone := cleanBuilds(filepath.Join(l.Version(), "builds"), filepath.Dir(game)); len(gone) > 0 {
		r.note("removed the old game folders %v", gone)
	}
	if err := r.zootrConfig(cfg, act.Zootr); err != nil {
		return err
	}
	if checksHistory(act.Zootr) {
		if err := l.checkInstalled(act, cfg.Invite.Player); err != nil {
			return fmt.Errorf("checking the installed slot before launch: %w", err)
		}
	}
	if dir, err := l.archivePreviousSaves(st.Game, act.Game); err != nil {
		return fmt.Errorf("preserving the previous game's saves: %w", err)
	} else if dir != "" {
		r.say("kept the previous game's saves in %s", dir)
	}
	st.Game = act.Game
	if err := writeJSON(l.State(), st); err != nil {
		return err
	}
	r.invite = cfg.Invite
	r.hostFixes = cfg.HostFixes != nil && *cfg.HostFixes
	r.sendStatus = cfg.SendLogs != nil && *cfg.SendLogs
	return r.play(ctx, act)
}

func (r *runner) config() (Config, error) {
	l := r.Layout
	var cfg Config
	_ = readJSON(l.Config(), &cfg)
	dump, inv, err := Inputs(r.Args)
	if err != nil {
		return cfg, err
	}
	if inv != nil {
		cfg.Invite = *inv
	}
	if dump != "" {
		cfg.Dump = dump
	}
	for cfg.Invite.Files == "" {
		line, err := r.ask("Paste the invite line the host sent you (it starts with kaeporal-invite-v1:), then Enter:")
		if err != nil {
			return cfg, err
		}
		i, err := invite.Decode(line)
		if err != nil {
			r.say("%v", err)
			continue
		}
		cfg.Invite = i
	}
	for {
		if cfg.Dump != "" {
			if st, err := os.Stat(cfg.Dump); err == nil && st.Mode().IsRegular() {
				break
			}
			r.say("no game dump at %s", cfg.Dump)
		}
		line, err := r.ask("Drag your game dump (.nup) into this window, or type its path, then Enter:")
		if err != nil {
			return cfg, err
		}
		cfg.Dump = strings.Trim(line, `"' `)
	}
	if cfg.Language == "" {
		cfg.Language = "en-US"
	}
	if cfg.SendLogs == nil {
		line, err := r.ask("Send each session's log to the host, to help fix problems? It holds no personal files. [Y/n]")
		if err != nil {
			return cfg, err
		}
		yes := !strings.HasPrefix(strings.ToLower(line), "n")
		cfg.SendLogs = &yes
	}
	if cfg.HostFixes == nil {
		line, err := r.ask("Let the host fix your game while you play (signed fixes: game values and items only)? [Y/n]")
		if err != nil {
			return cfg, err
		}
		yes := !strings.HasPrefix(strings.ToLower(line), "n")
		cfg.HostFixes = &yes
	}
	return cfg, writeJSON(l.Config(), cfg)
}

func (r *runner) ask(prompt string) (string, error) {
	fmt.Fprintln(r.Out, prompt)
	line, err := r.in.ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no answer: start kaeporal by double-clicking it, or drop the files on it")
	}
	return strings.TrimSpace(line), nil
}

var gameName = regexp.MustCompile(`^AP_[0-9]+$`)

// newer says whether version a (vX.Y.Z) is above b; a version that is not vX.Y.Z is never newer.
func newer(a, b string) bool {
	pa, oka := semver(a)
	pb, okb := semver(b)
	if !oka {
		return false
	}
	if !okb {
		return true
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func basicAuth(i invite.Invite) http.Header {
	h := http.Header{}
	h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(i.User+":"+i.Pass)))
	return h
}

func (r *runner) active(ctx context.Context, i invite.Invite) (room.Active, error) {
	var a room.Active
	b, err := fetch.Get(ctx, strings.TrimRight(i.Files, "/")+"/active.json", basicAuth(i), 1<<20)
	if err != nil {
		return a, fmt.Errorf("the host's files: %w (is the host's room up?)", err)
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return a, fmt.Errorf("active.json: %w", err)
	}
	if a.Room, err = roomurl.Normalize(a.Room); err != nil {
		return a, fmt.Errorf("active.json: %w", err)
	}
	if !gameName.MatchString(a.Game) {
		return a, fmt.Errorf("active.json: bad game name %q", a.Game)
	}
	s, ok := a.Slots[i.Player]
	if !ok {
		return a, fmt.Errorf("the current game has no slot for %q", i.Player)
	}
	if err := SlotPath(s.File); err != nil {
		return a, err
	}
	r.say("current game %s, room %s", a.Game, a.Room)
	return a, nil
}

func (r *runner) tool(ctx context.Context, t manifest.Tool, dst string) error {
	a, err := t.For(runtime.GOOS)
	if err != nil {
		return err
	}
	if a.Exe == "" {
		if err := fetch.File(ctx, a.URL, a.SHA256, dst, nil); err != nil {
			return err
		}
		return os.Chmod(dst, 0o755)
	}
	archive := dst + ".download" + archiveExt(a.URL)
	defer os.Remove(archive)
	if err := fetch.File(ctx, a.URL, a.SHA256, archive, nil); err != nil {
		return err
	}
	return fetch.Unpack(archive, a.Exe, dst)
}

func archiveExt(url string) string {
	for _, e := range []string{".tar.gz", ".tgz", ".zip"} {
		if strings.HasSuffix(url, e) {
			return e
		}
	}
	return ""
}

func checksHistory(version string) bool { return !newer("v0.36.0", version) }

// Only the developer build reads harness targets. Starting at 0.39 the
// released CLI omits developer commands and reads player targets again.
func splitCLI(version string) bool { return !newer("v0.39.0", version) }

func (r *runner) zootrConfig(cfg Config, version string) error {
	l := r.Layout
	app := r.game
	if app == "" {
		app = filepath.Join(l.Version(), "builds", "default", exe("longshot-game")) // (not built yet: rewritten after the build)
	}
	target := map[string]any{"name": "kaeporal", "app": app, "mod_dir": l.SeedMod(), "bridge": l.Bridge()}
	write := func(path string, harness bool) error {
		target["harness"] = harness
		return writeJSON(path, map[string]any{
			"game": cfg.Dump, "picked": "kaeporal", "targets": []map[string]any{target},
		})
	}
	if splitCLI(version) {
		if err := write(l.DiagnosticsConfig(), true); err != nil {
			return err
		}
	}
	return write(l.ZootrConfig(), checksHistory(version) && !splitCLI(version))
}

func (r *runner) slot(ctx context.Context, cfg Config, a room.Active) error {
	l := r.Layout
	s := a.Slots[cfg.Invite.Player]
	r.say("installing your slot for %s", a.Game)
	dst := l.Slot(a.Game)
	url := strings.TrimRight(cfg.Invite.Files, "/") + "/" + s.File
	if err := fetch.File(ctx, url, s.SHA256, dst, basicAuth(cfg.Invite)); err != nil {
		return err
	}
	if err := os.MkdirAll(l.SeedMod(), 0o755); err != nil {
		return err
	}
	if err := r.exec(ctx, nil, l.Zootr(), "--game", cfg.Dump, "ap", "open", dst, "--mod-dir", l.SeedMod()); err != nil {
		return fmt.Errorf("zootr ap open: %w", err)
	}
	// Longshot builds a mod's code patch only from a profile mod with mod.json
	return os.WriteFile(filepath.Join(l.SeedMod(), "mod.json"), []byte("{}\n"), 0o644)
}

// builder runs longshot-builder on the tree it carries (or KAEPORAL_BUILDER_ROOT, a developer's checkout).
func (r *runner) builder(ctx context.Context, args ...string) error {
	// text output = no builder window
	return r.exec(ctx, r.builderEnv(), r.Layout.Builder(), append(args, "--output", "text")...)
}

// buildInfo asks the builder for the profile's game program (Longshot 4 names the folder after the profile's code mods)
// and whether it is built and current. No answer (no builder yet, an old one): not built.
func (r *runner) buildInfo(ctx context.Context) (string, bool) {
	l := r.Layout
	cmd := exec.CommandContext(ctx, l.Builder(), "info", "--profile", l.Profile(), "--output", "json")
	cmd.Env = append(r.env(), r.builderEnv()...)
	cmd.Dir = l.Root
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return gameFromInfo(out)
}

func gameFromInfo(out []byte) (string, bool) {
	var info struct {
		Build struct {
			Folder   string `json:"folder"`
			Present  bool   `json:"present"`
			UpToDate bool   `json:"up_to_date"`
		} `json:"build"`
	}
	if json.Unmarshal(out, &info) != nil || info.Build.Folder == "" {
		return "", false
	}
	return filepath.Join(info.Build.Folder, exe("longshot-game")), info.Build.Present && info.Build.UpToDate
}

// cleanBuilds removes the other game folders in builds: Longshot 4 builds a profile's code mods into a folder named
// after them (16 hex), about 1.5 GB per seed, and kaeporal 0.1.x built into default. Only when keep's own name is a
// folder of builds: a path spelt another way (\\?\, letter case) must not remove the game.
func cleanBuilds(builds, keep string) []string {
	name := filepath.Base(keep)
	if st, err := os.Stat(filepath.Join(builds, name)); err != nil || !st.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(builds)
	if err != nil {
		return nil
	}
	var gone []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || strings.EqualFold(n, name) || (n != "default" && !buildHash.MatchString(n)) {
			continue
		}
		if os.RemoveAll(filepath.Join(builds, n)) == nil {
			gone = append(gone, n)
		}
	}
	return gone
}

var buildHash = regexp.MustCompile(`^[0-9a-f]{16}$`)

// LONGSHOT_ROOT makes the builder compile the game's Rust itself (fails on a release's tree): dev checkout only
func (r *runner) builderEnv() []string {
	env := []string{"LONGSHOT_CACHE=" + r.Layout.Cache()}
	if root := os.Getenv("KAEPORAL_BUILDER_ROOT"); root != "" {
		env = append(env, "LONGSHOT_ROOT="+root)
	}
	return env
}

func (r *runner) env() []string {
	return append(filterEnv(os.Environ()), "ZOOTR_CONFIG="+r.Layout.ZootrConfig())
}

// filterEnv drops CLAUDECODE: zootr takes it as its own dev harness and then wants a play-queue session.
func filterEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "CLAUDECODE=") {
			out = append(out, kv)
		}
	}
	return out
}

// exec runs a tool, its output into the log; stage lines and errors also on screen.
func (r *runner) exec(ctx context.Context, extra []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(r.env(), extra...)
	cmd.Dir = r.Layout.Root
	return r.watch(cmd, true)
}

func (r *runner) watch(cmd *exec.Cmd, wait bool) error {
	fmt.Fprintf(r.log, "%s run: %s %s\n", time.Now().Format(time.TimeOnly), cmd.Path, strings.Join(redact(cmd.Args[1:]), " "))
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			fmt.Fprintln(r.log, line)
			if strings.HasPrefix(line, "== ") || strings.HasPrefix(strings.ToLower(line), "error") {
				fmt.Fprintln(r.Out, "  "+line)
			}
		}
		io.Copy(io.Discard, pr)
	}()
	if err := cmd.Start(); err != nil {
		pw.Close()
		<-done
		return err
	}
	if !wait {
		go func() { cmd.Wait(); pw.Close() }()
		return nil
	}
	err := cmd.Wait()
	pw.Close()
	<-done
	return err
}

func (r *runner) play(ctx context.Context, a room.Active) error {
	l := r.Layout
	bridge := l.Bridge()
	if runtime.GOOS != "windows" {
		if err := os.MkdirAll(filepath.Dir(bridge), 0o700); err != nil {
			return err
		}
		os.Remove(bridge)
	}
	for _, d := range []string{l.Mods(), filepath.Join(l.Profile(), "saves", "save"), filepath.Join(l.Profile(), "saves", "save-work")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	r.say("starting the game")
	// Longshot 4's game starts only through the builder, which also serves the bridge
	game := exec.CommandContext(ctx, l.Builder(), "play", "--profile", l.Profile(), "--output", "text")
	game.Env = append(append(r.env(), r.builderEnv()...), "HOS_CONTROL="+bridge, "HOS_CONTROL_MEM=rw")
	game.Dir = l.Root
	game.Stdout, game.Stderr = r.log, r.log
	if err := game.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- game.Wait() }()

	cctx, stop := context.WithCancel(ctx)
	defer stop()
	clientDone := make(chan struct{})
	go func() { defer close(clientDone); r.client(cctx, a, bridge) }()
	go r.fixes(cctx, a.Game)
	err := <-exited
	stop()
	// wait for zootr to be killed, or kaeporal could exit and leave it running
	select {
	case <-clientDone:
	case <-time.After(10 * time.Second):
	}
	r.say("the game closed")
	return err
}

func redact(args []string) []string {
	out := append([]string(nil), args...)
	for i := 1; i < len(out); i++ {
		if out[i-1] == "--password" {
			out[i] = "***"
		}
	}
	return out
}

// client keeps zootr's Archipelago client connected while the game runs. It gives up after 20 minutes of failures in
// a row (the first start prepares shaders before the bridge opens).
func (r *runner) client(ctx context.Context, a room.Active, bridge string) {
	// (Windows: a stat of the pipe can take its one instance, so no wait there; the retries cover it)
	for runtime.GOOS != "windows" {
		if _, err := os.Stat(bridge); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	r.say("connecting to the room")
	failing := time.Now()
	for {
		started := time.Now()
		cmd := exec.CommandContext(ctx, r.Layout.Zootr(), "ap", "connect", a.Room, "--password", a.Password)
		cmd.Env = r.env()
		cmd.Dir = r.Layout.Root
		err := r.watch(cmd, true)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			failing = time.Now()
			r.say("the room connection stopped (%v), connecting again", err)
		}
		if time.Since(failing) > 20*time.Minute {
			r.say("could not connect to the room for 20 minutes: see the log")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (r *runner) selfUpdate(ctx context.Context, t manifest.Tool) error {
	a, err := t.For(runtime.GOOS)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	r.say("updating kaeporal to %s", t.Version)
	next := self + ".new"
	if err := fetch.File(ctx, a.URL, a.SHA256, next, nil); err != nil {
		return err
	}
	if err := os.Chmod(next, 0o755); err != nil {
		return err
	}
	// Windows can rename a running program but not overwrite it
	if err := os.Rename(self, self+".old"); err != nil {
		return err
	}
	if err := os.Rename(next, self); err != nil {
		os.Rename(self+".old", self)
		return err
	}
	cmd := exec.Command(self, r.Args...)
	cmd.Env = append(os.Environ(), "KAEPORAL_UPDATED_TO="+t.Version)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// wait: exiting now gives a terminal its prompt back while the new version still reads its keys
	signal.Ignore(os.Interrupt) // (Ctrl+C reaches both: the new version handles it)
	r.unlock()                  // (the new version takes the lock)
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return err
		}
		RestartCode = exit.ExitCode()
	}
	return ErrRestarted
}

func cleanOld() {
	if self, err := os.Executable(); err == nil {
		os.Remove(self + ".old")
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// upload sends the run's log to the host: the home folder written as ~, at most the last 20 MB. Failures only warn.
func (r *runner) upload(i invite.Invite, logPath string) {
	data, err := os.ReadFile(logPath)
	if err != nil {
		return
	}
	data = Redact(data)
	const max = 20<<20 - 1024
	if len(data) > max {
		r.mu.Lock()
		head := Redact([]byte("[kaeporal lines]\n" + strings.Join(r.notes, "\n") + "\n[start cut]\n"))
		r.mu.Unlock()
		data = append(head, data[len(data)-max+len(head):]...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	url := strings.TrimRight(i.Files, "/") + "/logs/" + neturl.PathEscape(i.Player)
	if err := fetch.Post(ctx, url, basicAuth(i), data); err != nil {
		fmt.Fprintf(r.Out, "(could not send the log to the host: %v)\n", err)
		return
	}
	fmt.Fprintln(r.Out, "log sent to the host")
}

// Redact writes the home folder as ~ (both slash styles, Rust's doubled backslashes, any letter case), so the user
// name does not leave the PC.
func Redact(data []byte) []byte {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 3 {
		return data
	}
	back := strings.ReplaceAll(home, "/", "\\")
	s := string(data)
	for _, h := range []string{strings.ReplaceAll(back, "\\", "\\\\"), back, filepath.ToSlash(home), home} {
		s = replaceFold(s, h, "~")
	}
	return []byte(s)
}

// replaceFold replaces old in s whatever its letter case (ASCII); with other letters, exact matches only.
func replaceFold(s, old, repl string) string {
	ls, lo := strings.ToLower(s), strings.ToLower(old)
	if len(ls) != len(s) || len(lo) != len(old) {
		return strings.ReplaceAll(s, old, repl)
	}
	var b strings.Builder
	for {
		i := strings.Index(ls, lo)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(repl)
		s, ls = s[i+len(old):], ls[i+len(old):]
	}
}
