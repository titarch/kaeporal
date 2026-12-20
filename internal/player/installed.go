package player

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/titarch/kaeporal/internal/room"
)

// zootr uses the selected history entry to connect. A mod alone cannot identify the slot.
type seedIdentity struct {
	Seed   uint64
	Player int
	Slot   string
}

func (l Layout) checkInstalled(a room.Active, player string) error {
	data, err := os.ReadFile(l.Slot(a.Game))
	if err != nil {
		return err
	}
	if !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(data)), a.Slots[player].SHA256) {
		return fmt.Errorf("cached slot differs from the room")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	f, err := z.Open("seed.json")
	if err != nil {
		return err
	}
	defer f.Close()
	var want seedIdentity
	if err := json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&want); err != nil {
		return err
	}
	if want.Slot != player || want.Player < 1 {
		return fmt.Errorf("unexpected slot in seed.json")
	}
	if _, err := os.Stat(filepath.Join(l.SeedMod(), ".zootr-seed")); err != nil {
		return err
	}

	var history struct {
		Installed   int
		InstalledBy string `json:"installed_by"`
		Entries     []struct {
			ID     int
			Extras struct{ AP json.RawMessage }
		}
	}
	if err := readJSON(filepath.Join(l.Tools(), "history", "index.json"), &history); err != nil {
		return err
	}
	version := strings.TrimPrefix(a.Zootr, "v")
	if history.InstalledBy != version {
		return fmt.Errorf("slot was installed by a different zootr version")
	}
	for _, entry := range history.Entries {
		if entry.ID != history.Installed {
			continue
		}
		var ap struct {
			seedIdentity
			WorldVersion string `json:"world_version"`
		}
		if err := json.Unmarshal(entry.Extras.AP, &ap); err != nil {
			return err
		}
		if ap.seedIdentity != want || ap.WorldVersion != version {
			return fmt.Errorf("zootr has a different seed, slot or world version selected")
		}
		return nil
	}
	return fmt.Errorf("zootr has no installed slot")
}
