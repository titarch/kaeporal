package player

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/titarch/kaeporal/internal/invite"
)

// Layout is kaeporal's folder. Everything it makes lives under Root.
type Layout struct{ Root string }

// DefaultRoot is %LOCALAPPDATA%\kaeporal on Windows, $XDG_DATA_HOME/kaeporal (~/.local/share) elsewhere.
func DefaultRoot() (string, error) {
	if d := os.Getenv("KAEPORAL_HOME"); d != "" {
		return d, nil
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "kaeporal"), nil
		}
	} else if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "kaeporal"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "AppData", "Local", "kaeporal"), nil
	}
	return filepath.Join(home, ".local", "share", "kaeporal"), nil
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (l Layout) Config() string      { return filepath.Join(l.Root, "config.json") }
func (l Layout) State() string       { return filepath.Join(l.Root, "state.json") }
func (l Layout) Tools() string       { return filepath.Join(l.Root, "tools") }
func (l Layout) Zootr() string       { return filepath.Join(l.Tools(), exe("zootr")) }
func (l Layout) ZootrConfig() string { return filepath.Join(l.Tools(), "zootr-config.json") }
func (l Layout) Version() string     { return filepath.Join(l.Root, "longshot") }
func (l Layout) Builder() string     { return filepath.Join(l.Version(), exe("longshot-builder")) }
func (l Layout) Game() string {
	return filepath.Join(l.Version(), "builds", "default", exe("longshot"))
}
func (l Layout) Profile() string      { return filepath.Join(l.Root, "profile") }
func (l Layout) Cache() string        { return filepath.Join(l.Root, "cache") }
func (l Layout) Tree() string         { return filepath.Join(l.Root, "tree") }
func (l Layout) Mods() string         { return filepath.Join(l.Profile(), "mods") }
func (l Layout) SeedMod() string      { return filepath.Join(l.Mods(), "zootr") }
func (l Layout) Slots() string        { return filepath.Join(l.Root, "slots") }
func (l Layout) Logs() string         { return filepath.Join(l.Root, "logs") }
func (l Layout) Slot(g string) string { return filepath.Join(l.Slots(), g+".apznx") }

// Bridge is the game's control socket (Linux) or pipe (Windows) that zootr reads the game through.
func (l Layout) Bridge() string {
	if runtime.GOOS == "windows" {
		return `\\.\pipe\kaeporal-control`
	}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "kaeporal", "control.sock")
	}
	return filepath.Join(l.Root, "control.sock")
}

// Config is what the player gives once: the invite and the dump.
type Config struct {
	Invite   invite.Invite `json:"invite"`
	Dump     string        `json:"dump"`
	Language string        `json:"language"`
	SendLogs *bool         `json:"send_logs"`
}

// State is what kaeporal last installed.
type State struct {
	Serial   int    `json:"serial"`
	Zootr    string `json:"zootr"`
	Longshot string `json:"longshot"`
	Built    string `json:"built"`
	Tree     string `json:"tree"`
	Game     string `json:"game"`
}

func readJSON(p string, v any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Inputs sorts the files dropped on kaeporal: a .nup is the dump, a file holding an invite is the invite.
func Inputs(args []string) (dump string, inv *invite.Invite, err error) {
	for _, a := range args {
		if strings.EqualFold(filepath.Ext(a), ".nup") {
			abs, err := filepath.Abs(a)
			if err != nil {
				return "", nil, err
			}
			dump = abs
			continue
		}
		b, rerr := os.ReadFile(a)
		if rerr != nil {
			return "", nil, fmt.Errorf("%s: %w", a, rerr)
		}
		i, derr := invite.Decode(string(b))
		if derr != nil {
			return "", nil, fmt.Errorf("%s: not a .nup dump or a kaeporal invite", a)
		}
		inv = &i
	}
	return dump, inv, nil
}

// Plan says what a start must do, from what is installed now and what versions.json and active.json want.
type Plan struct {
	Zootr, Longshot, Slot, Build, Update bool
}

// Decide compares the state with the wanted versions and game. stamp names the tree a build must come from (the
// builder's version and the hotpatches); built says whether the game folder exists.
func Decide(st State, zootr, longshot, stamp, game string, built bool) Plan {
	p := Plan{Zootr: st.Zootr != zootr, Longshot: st.Longshot != longshot, Slot: game != "" && st.Game != game}
	switch {
	case !built || st.Built != stamp:
		p.Build = true
	case p.Slot:
		p.Update = true
	}
	return p
}

// SlotPath checks a slot's file path from active.json: relative, slash-separated, staying under the files root.
func SlotPath(file string) error {
	if file == "" || strings.Contains(file, "\\") || strings.Contains(file, "://") || path.IsAbs(file) ||
		path.Clean(file) != file || strings.HasPrefix(file, "../") || file == ".." {
		return errors.New("active.json: bad slot path " + file)
	}
	return nil
}
