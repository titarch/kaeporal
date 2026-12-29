package player

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	h, err := parseFixes(signed(good), pub, "AP_1", "a", 5, now)
	if err != nil || h.serial != 5 || !h.expires.Equal(good.Expires) || len(h.Fixes) != 1 || h.Reads[0] != "B" {
		t.Fatalf("%+v %v", h, err)
	}
	if pf, err := parseFixes(signed(good), pub, "AP_1", "b", 0, now); err != nil || len(pf.Fixes) != 0 {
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
		if _, err := parseFixes(data, pub, a.game, "a", a.seen, a.now); err == nil {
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
	save, backups := filepath.Join(t.TempDir(), "save"), t.TempDir()
	os.MkdirAll(filepath.Join(save, "acct", "slot_00"), 0o755)
	os.WriteFile(filepath.Join(save, "acct", "slot_00", "progress.sav"), []byte("s"), 0o644)
	os.WriteFile(filepath.Join(save, "acct", "x.lock"), nil, 0o644)
	os.MkdirAll(filepath.Join(backups, "20261211-115900.tmp"), 0o755) // (a copy cut short)
	t0 := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for i := range keepBackups + 2 {
		if err := backup(save, backups, t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	entries, _ := os.ReadDir(backups)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tmp") {
			got = append(got, e.Name())
		}
	}
	if len(got) != keepBackups || got[0] != "20261211-120200" {
		t.Errorf("%d copies, oldest %s", len(got), got[0])
	}
	last := filepath.Join(backups, got[len(got)-1])
	if b, _ := os.ReadFile(filepath.Join(last, "acct", "slot_00", "progress.sav")); string(b) != "s" {
		t.Error("save not copied")
	}
	if _, err := os.Stat(filepath.Join(last, "acct", "x.lock")); err == nil {
		t.Error("lock copied")
	}
	if err := backup(filepath.Join(save, "none"), backups, t0.Add(time.Hour)); err == nil {
		t.Error("a missing save copied")
	}
	if _, err := os.Stat(filepath.Join(backups, "20261211-130000.tmp")); err == nil {
		t.Error("a failed copy left its folder")
	}
}

func TestSaveCopiesWaitForProgress(t *testing.T) {
	r := &runner{Options: Options{Out: io.Discard}, log: mustTemp(t)}
	var c saveCopies
	t0 := time.Now()
	missing := filepath.Join(t.TempDir(), "none")
	if c.ready(r, missing, t.TempDir(), t0) || c.ready(r, missing, t.TempDir(), t0.Add(time.Minute)) {
		t.Error("fixes ran without a copy, or retried before copyWait")
	}
	c.ready(r, missing, t.TempDir(), t0.Add(copyWait))
	if c.ready(r, missing, t.TempDir(), t0.Add(2*copyWait)) {
		t.Fatal("host changes without a backup")
	}
	if err := os.MkdirAll(missing, 0700); err != nil {
		t.Fatal(err)
	}
	if c.ready(r, missing, t.TempDir(), t0.Add(3*copyWait)) {
		t.Fatal("accepted empty save")
	}
	if err := os.WriteFile(filepath.Join(missing, "progress.sav"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if c.ready(r, missing, t.TempDir(), t0.Add(4*copyWait)) {
		t.Fatal("accepted zero-byte progress")
	}
	if err := os.WriteFile(filepath.Join(missing, "progress.sav"), []byte("save"), 0600); err != nil {
		t.Fatal(err)
	}
	if !c.ready(r, missing, t.TempDir(), t0.Add(5*copyWait)) {
		t.Fatal("did not resume after successful copy")
	}
}

func mustTemp(t *testing.T) *os.File {
	f, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log")
	os.WriteFile(p, []byte("a\nb\nc\n"), 0o644)
	if got := tail(p, 2); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("%q", got)
	}
	if tail(p, 0) != nil || tail(filepath.Join(p, "x"), 3) != nil {
		t.Error("no lines asked, or no file")
	}
}

func TestAtMostOnce(t *testing.T) {
	if atMostOnce(room.Fix{Do: []room.Step{{Op: "set"}}}) || !atMostOnce(room.Fix{Do: []room.Step{{Op: "set"}, {Op: "give"}}}) {
		t.Error("give and teleport only")
	}
}

func TestQuestWarnings(t *testing.T) {
	values := map[string]string{"HavePlayedEvent.Dm_Goron_0025": "true", "HavePlayedEvent.Dm_Goron_0030": "false", "Step_Get_StoneOfFire": "Complete",
		"HavePlayedEvent.Dm_Zora_0000": "true", "HavePlayedEvent.Dm_Zora_0010": "true", "MiniGame_Diving_Cleared": "true", "Step_Get_StoneOfWater": "Step05"}
	if len(questWarnings(values)) != 2 {
		t.Fatal("missed game-three symptoms")
	}
	delete(values, "HavePlayedEvent.Dm_Goron_0030")
	values["Step_Get_StoneOfWater"] = "Step07"
	if len(questWarnings(values)) != 0 {
		t.Fatal("warned on incomplete evidence or recovered quest")
	}
	values["HavePlayedEvent.Dm_Goron_0030"] = "true"
	if len(questWarnings(values)) != 0 {
		t.Fatal("warned on completed reward")
	}
}
