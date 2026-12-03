package room

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAddGift(t *testing.T) {
	pub := t.TempDir()
	write := func(game string) {
		b, _ := json.Marshal(Active{Game: game, Slots: map[string]Slot{"a": {}, "b": {}}})
		os.WriteFile(filepath.Join(pub, "active.json"), b, 0o644)
	}
	read := func() Gifts {
		var g Gifts
		b, _ := os.ReadFile(filepath.Join(pub, "gifts.json"))
		json.Unmarshal(b, &g)
		return g
	}
	write("AP_1")
	if g, err := AddGift(pub, "a", "Item_Melody_TimeSong"); err != nil || g.ID != 1 {
		t.Fatal(g, err)
	}
	if g, err := AddGift(pub, "b", "Item_Bow"); err != nil || g.ID != 2 {
		t.Fatal(g, err)
	}
	for _, c := range [][2]string{{"c", "Item_Bow"}, {"a", "Bow"}, {"a", "Item_../x"}, {"a", "Item_A B"}} {
		if _, err := AddGift(pub, c[0], c[1]); err == nil {
			t.Errorf("%v accepted", c)
		}
	}
	if g := read(); g.Game != "AP_1" || len(g.Players["a"]) != 1 || len(g.Players["b"]) != 1 {
		t.Errorf("gifts.json %+v", g)
	}
	write("AP_2")
	if g, err := AddGift(pub, "a", "Item_Bow"); err != nil || g.ID != 1 {
		t.Errorf("a new game keeps the old gifts: %v %v", g, err)
	}
	if g := read(); g.Game != "AP_2" || len(g.Players["b"]) != 0 {
		t.Errorf("gifts.json %+v", g)
	}
}
