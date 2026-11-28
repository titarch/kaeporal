package room

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func makeZip(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(dir, "game.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func TestPublish(t *testing.T) {
	dir := t.TempDir()
	public := filepath.Join(dir, "public")
	os.MkdirAll(filepath.Join(public, "games", "AP_9"), 0o755)
	game := makeZip(t, dir, map[string]string{
		"AP_42.archipelago":      "multidata",
		"AP_42_Spoiler.txt":      "spoiler",
		"AP_42_P1_Host.apznx":    "host slot",
		"AP_42_P2_Other.apznx":   "other slot",
		"../AP_42_P3_Evil.apznx": "escape",
	})
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	a, err := Publish(game, public, Options{Room: "wss://room", Password: "pw", Zootr: "v0.17.0", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if a.Game != "AP_42" || len(a.Slots) != 2 {
		t.Fatalf("got game %q, %d slots", a.Game, len(a.Slots))
	}
	if b, _ := os.ReadFile(filepath.Join(public, a.Slots["Other"].File)); string(b) != "other slot" {
		t.Errorf("slot content %q", b)
	}
	if _, err := os.Stat(filepath.Join(public, "games", "AP_9")); !os.IsNotExist(err) {
		t.Error("old game AP_9 not removed")
	}
	for _, leaked := range []string{"AP_42_Spoiler.txt", "AP_42.archipelago"} {
		if _, err := os.Stat(filepath.Join(public, "games", "AP_42", leaked)); !os.IsNotExist(err) {
			t.Errorf("%s published", leaked)
		}
	}
	var back Active
	b, _ := os.ReadFile(filepath.Join(public, "active.json"))
	if err := json.Unmarshal(b, &back); err != nil || back.Room != "wss://room" || back.Slots["Host"].SHA256 == "" {
		t.Errorf("active.json: %s (%v)", b, err)
	}
}

func TestPublishRefusesMixedGames(t *testing.T) {
	dir := t.TempDir()
	game := makeZip(t, dir, map[string]string{"AP_1_P1_A.apznx": "a", "AP_2_P2_B.apznx": "b"})
	if _, err := Publish(game, filepath.Join(dir, "public"), Options{}); err == nil {
		t.Error("mixed games published")
	}
}

func TestPublishRefusesNoSlots(t *testing.T) {
	dir := t.TempDir()
	game := makeZip(t, dir, map[string]string{"AP_1.archipelago": "x"})
	if _, err := Publish(game, filepath.Join(dir, "public"), Options{}); err == nil {
		t.Error("published a game with no slots")
	}
}
