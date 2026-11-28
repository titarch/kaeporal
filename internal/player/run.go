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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/invite"
	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/room"
)

// ErrRestarted: kaeporal updated itself and started the new version.
var ErrRestarted = errors.New("restarted after an update")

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
}

func (r *runner) say(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	fmt.Fprintln(r.Out, line)
	fmt.Fprintf(r.log, "%s kaeporal: %s\n", time.Now().Format(time.TimeOnly), line)
}

// Run does one start: setup when needed, updates, the current game, then play until the game closes.
func Run(ctx context.Context, o Options) error {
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
	r.say("kaeporal %s, log %s", o.Version, f.Name())
	cleanOld()

	cfg, err := r.config()
	if err != nil {
		return err
	}
	r.say("checking versions")
	v, err := manifest.Fetch(ctx, o.ManifestURL, o.PublicKey)
	if err != nil {
		return err
	}
	if o.Version != "dev" && v.Kaeporal.Version != "" && v.Kaeporal.Version != o.Version {
		return r.selfUpdate(ctx, v.Kaeporal)
	}
	act, err := r.active(ctx, cfg.Invite)
	if err != nil {
		return err
	}
	var st State
	_ = readJSON(l.State(), &st)
	builderSrc, longshot := os.Getenv("KAEPORAL_BUILDER"), v.Longshot.Version
	if builderSrc != "" {
		longshot = "override:" + builderSrc
	}
	_, gerr := os.Stat(l.Game())
	p := Decide(st, v.Zootr.Version, longshot, act.Game, gerr == nil)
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
	if err := r.zootrConfig(cfg); err != nil {
		return err
	}
	if p.Slot {
		if err := r.slot(ctx, cfg, act); err != nil {
			return err
		}
	}
	switch {
	case p.Build:
		r.say("building the game from your dump: 10 to 45 minutes the first time")
		if err := r.builder(ctx, "build", "--profile", l.Profile(), "--game", cfg.Dump, "--language", cfg.Language); err != nil {
			return err
		}
		st.Built = longshot
	case p.Update:
		r.say("rebuilding the game for the new seed")
		if err := r.builder(ctx, "update", "--profile", l.Profile()); err != nil {
			return err
		}
	}
	if p.Slot {
		st.Game = act.Game
	}
	if err := writeJSON(l.State(), st); err != nil {
		return err
	}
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
		line := r.ask("Paste the invite line the host sent you (it starts with kaeporal-invite-v1:), then Enter:")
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
		cfg.Dump = strings.Trim(r.ask("Drag your game dump (.nup) into this window, or type its path, then Enter:"), `"' `)
	}
	if cfg.Language == "" {
		cfg.Language = "en-US"
	}
	return cfg, writeJSON(l.Config(), cfg)
}

func (r *runner) ask(prompt string) string {
	fmt.Fprintln(r.Out, prompt)
	line, err := r.in.ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimSpace(line)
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
	if !strings.HasPrefix(a.Room, "wss://") && !strings.HasPrefix(a.Room, "ws://") {
		return a, fmt.Errorf("active.json: bad room %q", a.Room)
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

func (r *runner) zootrConfig(cfg Config) error {
	l := r.Layout
	return writeJSON(l.ZootrConfig(), map[string]any{
		"game":   cfg.Dump,
		"picked": "kaeporal",
		"targets": []map[string]any{{
			"name": "kaeporal", "app": l.Game(), "mod_dir": l.SeedMod(), "bridge": l.Bridge(),
		}},
	})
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

func (r *runner) builder(ctx context.Context, args ...string) error {
	if root := os.Getenv("KAEPORAL_BUILDER_ROOT"); root != "" {
		args = append(args, "--root", root)
	}
	return r.exec(ctx, nil, r.Layout.Builder(), args...)
}

func (r *runner) env() []string {
	return append(os.Environ(), "ZOOTR_CONFIG="+r.Layout.ZootrConfig())
}

// exec runs a tool, its output into the log; stage lines and errors also on screen.
func (r *runner) exec(ctx context.Context, extra []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(r.env(), extra...)
	cmd.Dir = r.Layout.Root
	return r.watch(cmd, true)
}

func (r *runner) watch(cmd *exec.Cmd, wait bool) error {
	fmt.Fprintf(r.log, "%s run: %s %s\n", time.Now().Format(time.TimeOnly), cmd.Path, strings.Join(cmd.Args[1:], " "))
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
	r.say("starting the game")
	game := exec.CommandContext(ctx, l.Builder(), "--profile", l.Profile(), "play")
	game.Env = append(r.env(), "HOS_CONTROL="+bridge, "HOS_CONTROL_MEM=rw", "HOS_MODS="+l.Mods())
	game.Dir = l.Version()
	game.Stdout, game.Stderr = r.log, r.log
	if err := game.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- game.Wait() }()

	cctx, stop := context.WithCancel(ctx)
	defer stop()
	go r.client(cctx, a, bridge)
	err := <-exited
	stop()
	r.say("the game closed")
	return err
}

// client keeps zootr's Archipelago client connected while the game runs.
func (r *runner) client(ctx context.Context, a room.Active, bridge string) {
	for {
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
	for tries := 0; tries < 30; tries++ {
		cmd := exec.CommandContext(ctx, r.Layout.Zootr(), "ap", "connect", a.Room, "--password", a.Password)
		cmd.Env = r.env()
		cmd.Dir = r.Layout.Root
		err := r.watch(cmd, true)
		if ctx.Err() != nil {
			return
		}
		r.say("the room connection stopped (%v), trying again", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
	r.say("could not stay connected to the room: see the log")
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
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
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
