package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/files"
	"github.com/titarch/kaeporal/internal/invite"
	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/player"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/roomurl"
	"github.com/titarch/kaeporal/internal/sig"
)

// version is set at build time: -ldflags "-X main.version=v0.1.0"
var version = "dev"

const usage = `usage:
  kaeporal [FILE...]                           play: drop the dump (.nup) and the invite on it the first time
  kaeporal invite  -files URL [-auth FILE] [-out DIR] PLAYER  write DIR/PLAYER.kaeporal-invite for that player
  kaeporal serve   [-dir DIR] [-addr ADDR] [-logs DIR]  serve DIR read-only; take player logs into -logs
  kaeporal publish [-games DIR] [-public DIR]  publish the newest game in DIR; needs ROOM_URL, ROOM_PASSWORD, ZNX_VERSION
  kaeporal gift    [-public DIR] PLAYER ITEM   give ITEM (an item actor) once into PLAYER's game at their next start
  kaeporal keygen  [-key FILE]                 make the host's signing key, print its public key
  kaeporal sign    [-key FILE] [-out FILE] FILE  sign FILE (versions.src.json) into -out (versions.json)
  kaeporal versions -tag vX.Y.Z [-sums FILE|URL]  versions.pins.json + that release into versions.src.json`

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 || os.Args[1] == "play" || isFile(os.Args[1]) {
		args := os.Args[1:]
		if len(args) > 0 && args[0] == "play" {
			args = args[1:]
		}
		os.Exit(play(args))
	}
	var err error
	switch os.Args[1] {
	case "invite":
		err = makeInvite(os.Args[2:])
	case "serve":
		err = serve(os.Args[2:])
	case "publish":
		err = publish(os.Args[2:])
	case "gift":
		err = gift(os.Args[2:])
	case "keygen":
		err = keygen(os.Args[2:])
	case "sign":
		err = signFile(os.Args[2:])
	case "versions":
		err = composeVersions(os.Args[2:])
	default:
		err = errors.New(usage)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func gift(args []string) error {
	fl := flag.NewFlagSet("gift", flag.ExitOnError)
	public := fl.String("public", "/room/public", "folder that serve shares")
	fl.Parse(args)
	if fl.NArg() != 2 {
		return errors.New(usage)
	}
	g, err := room.AddGift(*public, fl.Arg(0), fl.Arg(1))
	if err != nil {
		return err
	}
	fmt.Printf("gift %d for %s: %s\n", g.ID, fl.Arg(0), g.Item)
	return nil
}

func serve(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	dir := fl.String("dir", "/srv", "folder to serve")
	addr := fl.String("addr", ":38282", "listen address")
	logs := fl.String("logs", "", "folder for the players' log uploads (none: uploads off)")
	fl.Parse(args)
	s := &http.Server{
		Addr:              *addr,
		Handler:           files.Mux(os.DirFS(*dir), *logs),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      2 * time.Minute,
	}
	log.Printf("serving %s on %s", *dir, *addr)
	return s.ListenAndServe()
}

func publish(args []string) error {
	fl := flag.NewFlagSet("publish", flag.ExitOnError)
	games := fl.String("games", "/room/games", "folder of generated games (.zip)")
	public := fl.String("public", "/room/public", "folder that serve shares")
	fl.Parse(args)
	o := room.Options{Room: os.Getenv("ROOM_URL"), Password: os.Getenv("ROOM_PASSWORD"), Zootr: os.Getenv("ZNX_VERSION"), Now: time.Now()}
	if o.Room == "" || o.Password == "" || o.Zootr == "" {
		return errors.New("publish: ROOM_URL, ROOM_PASSWORD and ZNX_VERSION must be set")
	}
	addr, err := roomurl.Normalize(o.Room)
	if err != nil {
		return fmt.Errorf("publish: ROOM_URL: %w", err)
	}
	o.Room = addr
	game, err := newest(*games)
	if err != nil {
		return err
	}
	a, err := room.Publish(game, *public, o)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(a.Slots))
	for n := range a.Slots {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("published %s for %v\n", a.Game, names)
	return nil
}

func newest(dir string) (string, error) {
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	if err != nil || len(zips) == 0 {
		return "", fmt.Errorf("no game in %s: run 'just room-generate' first", dir)
	}
	best, bestT := "", time.Time{}
	for _, z := range zips {
		if st, err := os.Stat(z); err == nil && st.ModTime().After(bestT) {
			best, bestT = z, st.ModTime()
		}
	}
	return best, nil
}

func defaultKey() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "signing.key"
	}
	return filepath.Join(dir, "kaeporal", "signing.key")
}

func keygen(args []string) error {
	fl := flag.NewFlagSet("keygen", flag.ExitOnError)
	key := fl.String("key", defaultKey(), "private key file to create")
	fl.Parse(args)
	if err := os.MkdirAll(filepath.Dir(*key), 0o700); err != nil {
		return err
	}
	pub, err := sig.GenerateKey(*key)
	if err != nil {
		return err
	}
	fmt.Printf("private key: %s (keep it off git, back it up)\npublic key:  %s\n", *key, pub)
	return nil
}

func signFile(args []string) error {
	fl := flag.NewFlagSet("sign", flag.ExitOnError)
	key := fl.String("key", defaultKey(), "private key file")
	out := fl.String("out", "versions.json", "signed file to write")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("sign: one file to sign")
	}
	data, err := os.ReadFile(fl.Arg(0))
	if err != nil {
		return err
	}
	s, err := sig.Sign(*key, data)
	if err != nil {
		return err
	}
	return os.WriteFile(*out, manifest.Signed(s, data), 0o644)
}

func isFile(arg string) bool {
	st, err := os.Stat(arg)
	return err == nil && st.Mode().IsRegular()
}

func play(args []string) int {
	code := 0
	root, err := player.DefaultRoot()
	if err == nil {
		err = player.Run(context.Background(), player.Options{
			Layout:      player.Layout{Root: root},
			Version:     version,
			ManifestURL: envOr("KAEPORAL_MANIFEST", manifest.URL),
			PublicKey:   envOr("KAEPORAL_PUBLIC_KEY", manifest.PublicKey),
			Args:        args,
			In:          os.Stdin,
			Out:         os.Stdout,
		})
	}
	if errors.Is(err, player.ErrRestarted) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kaeporal: "+err.Error())
		code = 1
	}
	// a double-clicked console closes at once: keep the last message readable
	if runtime.GOOS == "windows" {
		fmt.Println("Press Enter to close.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	return code
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func makeInvite(args []string) error {
	fl := flag.NewFlagSet("invite", flag.ExitOnError)
	filesURL := fl.String("files", "", "the files URL, https://...")
	auth := fl.String("auth", "host/files.auth", "file holding user:pass for the files")
	dir := fl.String("out", "host/invites", "folder for the invite (git-ignored)")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("invite: one player name, as in their options .yaml")
	}
	raw, err := os.ReadFile(*auth)
	if err != nil {
		return err
	}
	user, pass, ok := strings.Cut(strings.TrimSpace(string(raw)), ":")
	if !ok {
		return fmt.Errorf("%s: not user:pass", *auth)
	}
	line, err := invite.Invite{Files: *filesURL, User: user, Pass: pass, Player: fl.Arg(0)}.Encode()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return err
	}
	out := filepath.Join(*dir, fl.Arg(0)+".kaeporal-invite")
	if err := os.WriteFile(out, []byte(line+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Printf("wrote %s: send it to %s privately\n", out, fl.Arg(0))
	return nil
}

const releases = "https://github.com/titarch/kaeporal/releases/download"

func composeVersions(args []string) error {
	fl := flag.NewFlagSet("versions", flag.ExitOnError)
	tag := fl.String("tag", "", "the kaeporal release, vX.Y.Z")
	sums := fl.String("sums", "", "its SHA256SUMS, a file or a URL (default: the release's)")
	pinsPath := fl.String("pins", "versions.pins.json", "the Longshot builder and zootr pins")
	current := fl.String("current", "versions.json", "the versions.json now published, for its serial")
	out := fl.String("out", "versions.src.json", "file to write, then sign")
	fl.Parse(args)
	if !strings.HasPrefix(*tag, "v") {
		return errors.New("versions: -tag vX.Y.Z")
	}
	local, err := localBuild(*tag)
	if err != nil {
		return err
	}
	if *sums == "" {
		*sums = releases + "/" + *tag + "/SHA256SUMS"
	}
	var raw []byte
	if strings.Contains(*sums, "://") {
		raw, err = fetch.Get(context.Background(), *sums, nil, 1<<20)
	} else {
		raw, err = os.ReadFile(*sums)
	}
	if err != nil {
		return err
	}
	var pins manifest.Versions
	pb, err := os.ReadFile(*pinsPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(pb, &pins); err != nil {
		return fmt.Errorf("%s: %w", *pinsPath, err)
	}
	serial := 1
	if *current != "" {
		cur, err := os.ReadFile(*current)
		if err != nil {
			return fmt.Errorf("%w (for the very first versions.json, pass -current \"\")", err)
		}
		var prev manifest.Versions
		_, body, ok := strings.Cut(string(cur), "\n")
		if !ok || json.Unmarshal([]byte(body), &prev) != nil {
			return fmt.Errorf("%s: cannot read its serial", *current)
		}
		serial = prev.Serial + 1
	}
	sumsOf := manifest.ParseSums(string(raw))
	for name, sum := range local {
		if sumsOf[name] != sum {
			return fmt.Errorf("%s: the release's SHA-256 %q differs from a local build's %s: do not sign it", name, sumsOf[name], sum)
		}
	}
	v, err := manifest.Compose(pins, *tag, releases, sumsOf, serial)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s: kaeporal %s, Longshot %s, zootr %s, serial %d\n", *out, v.Kaeporal.Version, v.Longshot.Version, v.Zootr.Version, v.Serial)
	return nil
}

// localBuild builds the release binaries of tag from this checkout, which must be tag's commit with no change, with
// the release's Go version and flags; it returns their SHA-256 by file name.
func localBuild(tag string) (map[string]string, error) {
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", args...).Output()
		return strings.TrimSpace(string(out)), err
	}
	want, err := git("rev-parse", tag+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("no tag %s here: fetch the tags first", tag)
	}
	if head, _ := git("rev-parse", "HEAD"); head != want {
		return nil, fmt.Errorf("check out %s first (git checkout %s)", tag, tag)
	}
	if dirty, _ := git("status", "--porcelain", "--untracked-files=no"); dirty != "" {
		return nil, errors.New("the checkout has changes: commit or stash them first")
	}
	// (the official toolchain, as on the release runner: a distribution's own Go build may not give the same bytes)
	toolchain := "GOTOOLCHAIN=go" + manifest.ReleaseGo
	goenv := exec.Command("go", "env", "GOVERSION")
	goenv.Env = append(os.Environ(), toolchain)
	out, err := goenv.Output()
	if err != nil || strings.TrimSpace(string(out)) != "go"+manifest.ReleaseGo {
		return nil, fmt.Errorf("the release builds with go%s, this PC has %s", manifest.ReleaseGo, strings.TrimSpace(string(out)))
	}
	dir, err := os.MkdirTemp("", "kaeporal-release-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	sums := map[string]string{}
	for _, t := range [][3]string{{"linux", "amd64", "kaeporal-linux-x64"}, {"windows", "amd64", "kaeporal-windows-x64.exe"}} {
		dst := filepath.Join(dir, t[2])
		args := append([]string{"build"}, strings.Fields(manifest.ReleaseFlags)...)
		args = append(args, "-ldflags", manifest.ReleaseLdflags(tag), "-o", dst, "./cmd/kaeporal")
		cmd := exec.Command("go", args...)
		cmd.Env = append(os.Environ(), toolchain, "CGO_ENABLED=0", "GOOS="+t[0], "GOARCH="+t[1])
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("local build for %s: %v\n%s", t[0], err, out)
		}
		b, err := os.ReadFile(dst)
		if err != nil {
			return nil, err
		}
		h := sha256.Sum256(b)
		sums[t[2]] = hex.EncodeToString(h[:])
	}
	return sums, nil
}
