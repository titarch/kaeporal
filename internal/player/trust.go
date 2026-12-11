package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// trustSeed accepts the seed mod's code in the profile's trust.json, as the Mods tab's yes would: Longshot 4 leaves a
// mod's ExeFS patches out of the build until the player accepts them, and zootr's client needs its patch.
func (r *runner) trustSeed(ctx context.Context) error {
	l := r.Layout
	if _, err := os.Stat(l.SeedMod()); err != nil {
		return nil // (no seed installed yet)
	}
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

// emptyFrom is Longshot's "from" (code_mods::from_content) of a mod with no mod.toml, sites.toml or src/: the
// SHA-256 of nothing, a zootr seed's.
const emptyFrom = "content:sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// contentFrom: kaeporal accepts only a seed of ExeFS patches and RomFS files, the pinned zootr's output. A seed with
// scripts, sites or a manifest (code zootr does not write) is refused, not trusted.
func contentFrom(dir string) (string, error) {
	for _, n := range []string{"mod.toml", "sites.toml", "src"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return "", fmt.Errorf("the seed mod has %s: kaeporal trusts only zootr's ExeFS patches", n)
		}
	}
	return emptyFrom, nil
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
