package room

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFixCheck(t *testing.T) {
	set := func(n, v string) Step { return Step{Op: "set", Name: n, Value: v} }
	good := []Fix{
		{ID: 1, Once: true, Do: []Step{set("HavePlayedEvent.Dm_InsideGanonCastle_0090", "true")}},
		{ID: 2, When: []Cond{{"Step_Defeat_Ganon", "Step03"}}, Do: []Step{set("#008d7f0c", "Armor_Adult_Goron")}},
		{ID: 3, Once: true, Do: []Step{{Op: "give", Item: "Item_Wallet_Medium"}, {Op: "give", Item: "Armor_Adult_Goron", Count: 1}}},
		{ID: 4, Once: true, Do: []Step{{Op: "give", Item: "Rando_Progressive_Hookshot"}, {Op: "teleport", Value: "GanonCastle/Entrance"}}},
		{ID: 5, When: []Cond{{"A", "true"}}, Do: []Step{{Op: "time", Value: "23"}}},
	}
	for _, f := range good {
		if err := f.Check(); err != nil {
			t.Errorf("%+v: %v", f, err)
		}
	}
	bad := []Fix{
		{ID: 0, Do: []Step{set("A", "1")}},
		{ID: 1},
		{ID: 1, Do: []Step{set("A;rm -rf", "1")}},
		{ID: 1, Do: []Step{set("A", "1 2")}},
		{ID: 1, Do: []Step{set("../x", "1")}},
		{ID: 1, Do: []Step{{Op: "run", Name: "sh"}}},
		{ID: 1, Do: []Step{{Op: "give", Item: "Bow"}}},
		{ID: 1, Do: []Step{{Op: "set", Name: "A", Value: "1", Item: "Item_Bow"}}},
		{ID: 1, When: []Cond{{"A", "x y"}}, Do: []Step{set("A", "1")}},
		{ID: 1, When: []Cond{{"A", "true"}}, Do: []Step{{Op: "give", Item: "Item_Bow"}}},
		{ID: 1, When: []Cond{{"A", "true"}}, Do: []Step{{Op: "teleport", Value: "A/B"}}},
		{ID: 1, Once: true, Do: []Step{{Op: "time", Value: "24"}}},
		{ID: 1, Once: true, Do: []Step{{Op: "teleport", Value: "../x"}}},
		{ID: 1, Once: true, Do: []Step{{Op: "teleport", Value: "A/B/C"}}},
		{ID: 1, Once: true, Do: []Step{{Op: "teleport", Value: "A/B"}, {Op: "give", Item: "Item_Bow"}}},
	}
	for _, f := range bad {
		if f.Check() == nil {
			t.Errorf("%+v passed", f)
		}
	}
}

func TestFixesStore(t *testing.T) {
	pub := t.TempDir()
	store := filepath.Join(t.TempDir(), "fixes.json")
	active := func(game string) {
		b, _ := json.Marshal(Active{Game: game, Slots: map[string]Slot{"a": {}, "b": {}}})
		os.WriteFile(filepath.Join(pub, "active.json"), b, 0o644)
	}
	active("AP_1")
	x, err := LoadFixes(store, pub, "a")
	if err != nil || x.Game != "AP_1" || x.V != 1 {
		t.Fatal(x, err)
	}
	if _, err := LoadFixes(store, pub, "c"); err == nil {
		t.Error("a player of no slot")
	}
	f, err := x.AddFix("a", Fix{Once: true, Do: []Step{{Op: "set", Name: "A", Value: "true"}}})
	if err != nil || f.ID != 1 {
		t.Fatal(f, err)
	}
	if f, _ := x.AddFix("b", Fix{Once: true, Do: []Step{{Op: "give", Item: "Item_Bow"}}}); f.ID != 2 {
		t.Errorf("ids are per game, not per player: %d", f.ID)
	}
	if err := x.AddReads("a", []string{"B", "B", "C"}); err != nil || len(x.Players["a"].Reads) != 2 {
		t.Errorf("%v %v", x.Players["a"].Reads, err)
	}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	x.Stamp(now)
	if x.Serial != 1 || !x.Expires.Equal(now.Add(FixesLife)) || x.Check() != nil {
		t.Errorf("%d %v %v", x.Serial, x.Expires, x.Check())
	}
	if err := x.Off("a", 1); err != nil || len(x.Players["a"].Fixes) != 0 || x.Off("a", 1) == nil {
		t.Errorf("off: %v %+v", err, x.Players["a"])
	}
	WriteFixes(store, x)
	// the store lost: the published copy brings the fixes and the serial back
	pubDoc := x
	pubDoc.Serial = 9
	b, _ := json.Marshal(pubDoc)
	os.WriteFile(filepath.Join(pub, "fixes.json"), append([]byte("sig\n"), b...), 0o644)
	os.Remove(store)
	z, _ := LoadFixes(store, pub, "a")
	if z.Serial != 9 || len(z.Players["b"].Fixes) != 1 {
		t.Errorf("from the published copy: %+v", z)
	}
	active("AP_2")
	WriteFixes(store, x)
	y, _ := LoadFixes(store, pub, "a")
	if y.Game != "AP_2" || len(y.Players) != 0 || y.Serial != 9 {
		t.Errorf("a new game starts empty, its serial kept: %+v", y)
	}
}
