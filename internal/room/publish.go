// Package room publishes a generated Archipelago game for the players: active.json and each player's slot file.
package room

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"time"
)

// Active is active.json: the game both players play now.
type Active struct {
	Version  int             `json:"version"`
	Game     string          `json:"game"`
	Room     string          `json:"room"`
	Password string          `json:"password"`
	Zootr    string          `json:"zootr"`
	Created  time.Time       `json:"created"`
	Slots    map[string]Slot `json:"slots"`
}

// Slot is one player's slot file, relative to the public folder.
type Slot struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// Options say what goes into active.json besides the slots.
type Options struct {
	Room, Password, Zootr string
	Now                   time.Time
}

const maxSlot = 16 << 20

var slotName = regexp.MustCompile(`^(AP_[0-9]+)_P[0-9]+_(.+)\.apznx$`)

// Publish extracts the slot files of game (a multiworld .zip) into public/games/<game>/, writes public/active.json,
// and removes older games from public/games.
func Publish(game, public string, o Options) (Active, error) {
	a := Active{Version: 1, Room: o.Room, Password: o.Password, Zootr: o.Zootr, Created: o.Now.UTC(), Slots: map[string]Slot{}}
	z, err := zip.OpenReader(game)
	if err != nil {
		return a, err
	}
	defer z.Close()
	for _, f := range z.File {
		m := slotName.FindStringSubmatch(f.Name)
		if m == nil || path.Base(f.Name) != f.Name {
			continue
		}
		if a.Game == "" {
			a.Game = m[1]
		} else if a.Game != m[1] {
			return a, fmt.Errorf("%s: slot files of two games (%s, %s)", game, a.Game, m[1])
		}
		if _, dup := a.Slots[m[2]]; dup {
			return a, fmt.Errorf("%s: two slots for %q", game, m[2])
		}
		rel := path.Join("games", a.Game, f.Name)
		sum, err := extract(f, filepath.Join(public, filepath.FromSlash(rel)))
		if err != nil {
			return a, err
		}
		a.Slots[m[2]] = Slot{File: rel, SHA256: sum}
	}
	if len(a.Slots) == 0 {
		return a, fmt.Errorf("%s: no .apznx slot file", game)
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return a, err
	}
	if err := writeAtomic(filepath.Join(public, "active.json"), append(data, '\n')); err != nil {
		return a, err
	}
	var prev Gifts
	if b, err := os.ReadFile(filepath.Join(public, "gifts.json")); err != nil || json.Unmarshal(b, &prev) != nil || prev.Game != a.Game {
		if err := writeGifts(public, Gifts{Game: a.Game, Players: map[string][]Gift{}}); err != nil {
			return a, err
		}
	}
	old, _ := os.ReadDir(filepath.Join(public, "games"))
	for _, e := range old {
		if e.Name() != a.Game {
			if err := os.RemoveAll(filepath.Join(public, "games", e.Name())); err != nil {
				return a, err
			}
		}
	}
	return a, nil
}

func extract(f *zip.File, dst string) (string, error) {
	if f.UncompressedSize64 > maxSlot {
		return "", fmt.Errorf("%s: %d bytes, over the %d limit", f.Name, f.UncompressedSize64, maxSlot)
	}
	r, err := f.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	// (the header's size can lie: read one byte past the limit to catch it)
	data, err := io.ReadAll(io.LimitReader(r, maxSlot+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSlot {
		return "", fmt.Errorf("%s: over the %d limit", f.Name, maxSlot)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), writeAtomic(dst, data)
}

func writeAtomic(dst string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
