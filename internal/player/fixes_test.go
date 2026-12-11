package player

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/sig"
)

func TestParseFixes(t *testing.T) {
	key := filepath.Join(t.TempDir(), "k")
	pub, _ := sig.GenerateKey(key)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	fix := room.Fix{ID: 1, Once: true, Do: []room.Step{{Op: "set", Name: "A", Value: "true"}}}
	signed := func(x room.Fixes) []byte {
		b, _ := json.Marshal(x)
		s, _ := sig.Sign(key, b)
		return manifest.Signed(s, b)
	}
	good := room.Fixes{V: 1, Game: "AP_1", Serial: 5, Expires: now.Add(time.Hour),
		Players: map[string]room.PlayerFixes{"a": {Fixes: []room.Fix{fix}, Reads: []string{"B"}}}}
	pf, serial, err := parseFixes(signed(good), pub, "AP_1", "a", 5, now)
	if err != nil || serial != 5 || len(pf.Fixes) != 1 || pf.Reads[0] != "B" {
		t.Fatalf("%+v %d %v", pf, serial, err)
	}
	if pf, _, err := parseFixes(signed(good), pub, "AP_1", "b", 0, now); err != nil || len(pf.Fixes) != 0 {
		t.Errorf("another player's fixes: %+v %v", pf, err)
	}
	bad := map[string][]byte{
		"old serial":   signed(good),
		"another game": signed(good),
		"expired":      signed(good),
		"no signature": []byte(`{"v":1}`),
	}
	tampered := signed(good)
	tampered[len(tampered)-3] ^= 1
	bad["tampered"] = tampered
	unsafe := good
	unsafe.Players = map[string]room.PlayerFixes{"a": {Fixes: []room.Fix{{ID: 2, Do: []room.Step{{Op: "run", Name: "sh"}}}}}}
	bad["unsafe step"] = signed(unsafe)
	args := map[string]struct {
		game string
		seen int
		now  time.Time
	}{
		"old serial":   {"AP_1", 6, now},
		"another game": {"AP_2", 0, now},
		"expired":      {"AP_1", 0, now.Add(2 * time.Hour)},
	}
	for name, data := range bad {
		a, ok := args[name]
		if !ok {
			a.game, a.now = "AP_1", now
		}
		if _, _, err := parseFixes(data, pub, a.game, "a", a.seen, a.now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDueAndNames(t *testing.T) {
	f1 := room.Fix{ID: 1, Once: true, Do: []room.Step{{Op: "give", Item: "Item_Bow"}}}
	f2 := room.Fix{ID: 2, When: []room.Cond{{Name: "Q", Is: "Step03"}}, Do: []room.Step{{Op: "set", Name: "A", Value: "true"}}}
	v := map[string]string{"Q": "Step03"}
	if got := due([]room.Fix{f1, f2}, v, []int{1}); len(got) != 1 || got[0].ID != 2 {
		t.Errorf("%+v", got)
	}
	if got := due([]room.Fix{f2}, map[string]string{"Q": "Step02"}, nil); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := names([]room.Fix{f1, f2, f2}, []string{"R", "Q"}); !slices.Equal(got, []string{"Q", "R"}) {
		t.Errorf("%v", got)
	}
}

func TestLiveValues(t *testing.T) {
	v, errs, err := liveValues([]byte(`{"values":[{"id":"state:A","value":"true"},{"id":"state:B","value":"\"Armor_Adult_Normal\""},{"id":"state:C","error":"0x1 isn't a value"}]}`))
	if err != nil || v["A"] != "true" || v["B"] != "Armor_Adult_Normal" || len(errs) != 1 {
		t.Errorf("%v %v %v", v, errs, err)
	}
	if _, has := v["C"]; has {
		t.Error("an unread value counts")
	}
}

func TestBackup(t *testing.T) {
	saves, backups := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(saves, "save", "slot_00"), 0o755)
	os.WriteFile(filepath.Join(saves, "save", "slot_00", "progress.sav"), []byte("s"), 0o644)
	os.WriteFile(filepath.Join(saves, "save", "x.lock"), nil, 0o644)
	t0 := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for i := range keepBackups + 2 {
		if err := backup(saves, backups, t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadDir(backups)
	if len(got) != keepBackups || got[0].Name() != "20261211-120200" {
		t.Errorf("%d copies, oldest %s", len(got), got[0].Name())
	}
	last := filepath.Join(backups, got[len(got)-1].Name(), "save")
	if b, _ := os.ReadFile(filepath.Join(last, "slot_00", "progress.sav")); string(b) != "s" {
		t.Error("save not copied")
	}
	if _, err := os.Stat(filepath.Join(last, "x.lock")); err == nil {
		t.Error("lock copied")
	}
}
