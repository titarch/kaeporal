package player

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// trustSeed accepts the seed mod's code in the profile's trust.json, as the Mods tab's yes would: Longshot 4 leaves a
// mod's ExeFS patches out of the build until the player accepts them, and zootr's client needs its patch.
func (r *runner) trustSeed(ctx context.Context) error {
	l := r.Layout
	cmd := exec.CommandContext(ctx, l.Builder(), "--profile", l.Profile(), "--output", "json", "mod", "installed")
	cmd.Env = append(r.env(), r.builderEnv()...)
	cmd.Dir = l.Root
	cmd.Stderr = r.log
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("longshot-builder mod installed: %w", err)
	}
	id, hash, accepted, err := seedCode(out, l.SeedMod())
	if err != nil || accepted {
		return err
	}
	from, err := contentFrom(l.SeedMod())
	if err != nil {
		return err
	}
	if err := addTrust(l.Trust(), id, from, hash); err != nil {
		return err
	}
	r.note("accepted the seed's code for Longshot (%s %s)", id, hash)
	return nil
}

// seedCode finds the mod in folder in `mod installed`'s JSON: its id, its code's hash and whether it is accepted.
func seedCode(out []byte, folder string) (id, hash string, accepted bool, err error) {
	var doc struct {
		Result struct {
			Mods []struct {
				ID       string  `json:"id"`
				Folder   *string `json:"folder"`
				CodeHash *string `json:"code_hash"`
				Trust    *struct {
					Accepted bool `json:"accepted"`
				} `json:"trust"`
			} `json:"mods"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return "", "", false, fmt.Errorf("mod installed: %w", err)
	}
	for _, m := range doc.Result.Mods {
		if m.Folder == nil || filepath.Clean(*m.Folder) != filepath.Clean(folder) {
			continue
		}
		if m.CodeHash == nil || *m.CodeHash == "" {
			return m.ID, "", true, nil // (no code: nothing to accept)
		}
		return m.ID, *m.CodeHash, m.Trust != nil && m.Trust.Accepted, nil
	}
	return "", "", false, fmt.Errorf("Longshot does not list the seed mod %s", folder)
}

// contentFrom is a hand-added mod's "from" (Longshot's code_mods::from_content): the SHA-256 over mod.toml, sites.toml
// and every file under src/, in byte order of their names, each as name, 0, size (8 bytes LE), bytes.
func contentFrom(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "mod.toml")); err == nil {
		// (a manifest's `entry` outside src/ counts too, and kaeporal does not read manifests)
		return "", errors.New("the seed mod has a mod.toml: kaeporal cannot work out its trust entry")
	}
	var names []string
	if st, err := os.Stat(filepath.Join(dir, "sites.toml")); err == nil && st.Mode().IsRegular() {
		names = append(names, "sites.toml")
	}
	err := filepath.WalkDir(filepath.Join(dir, "src"), func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return fs.SkipDir
		}
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, p)
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return "", err
		}
		h.Write([]byte(n))
		h.Write([]byte{0})
		binary.Write(h, binary.LittleEndian, uint64(len(b)))
		h.Write(b)
	}
	return "content:sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// addTrust sets id's entry in trust.json to accept hash from `from`, keeping every other entry and key.
func addTrust(path, id, from, hash string) error {
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &doc); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	mods, _ := doc["mods"].([]any)
	keep := []any{}
	for _, m := range mods {
		if e, ok := m.(map[string]any); ok && e["id"] == id {
			continue
		}
		keep = append(keep, m)
	}
	doc["mods"] = append(keep, map[string]any{"id": id, "from": from, "accepted": hash})
	return writeJSON(path, doc)
}
