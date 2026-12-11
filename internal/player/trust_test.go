package player

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedCode(t *testing.T) {
	out := []byte(`{"ok":true,"result":{"mods":[{"id":"system/audio","folder":null,"code_hash":null},
		{"id":"local/zootr","folder":"/p/mods/zootr","code_hash":"sha256:ab","trust":{"accepted":false}}]}}`)
	id, hash, ok, err := seedCode(out, "/p/mods/zootr/")
	if err != nil || id != "local/zootr" || hash != "sha256:ab" || ok {
		t.Errorf("%q %q %v %v", id, hash, ok, err)
	}
	if _, _, _, err := seedCode(out, "/p/mods/other"); err == nil {
		t.Error("a missing mod passed")
	}
}

func TestContentFrom(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "exefs"), 0o755)
	os.WriteFile(filepath.Join(dir, "exefs", "x.pchtxt"), []byte("not counted"), 0o644)
	got, err := contentFrom(dir)
	// (Longshot's from_content of a folder with no mod.toml, sites.toml or src/: the SHA-256 of nothing)
	if want := "content:sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"; err != nil || got != want {
		t.Errorf("%q %v", got, err)
	}
	os.WriteFile(filepath.Join(dir, "sites.toml"), []byte("a"), 0o644)
	if again, _ := contentFrom(dir); again == got {
		t.Error("sites.toml not counted")
	}
	os.WriteFile(filepath.Join(dir, "mod.toml"), []byte("id = \"x\""), 0o644)
	if _, err := contentFrom(dir); err == nil {
		t.Error("a manifest mod passed")
	}
}

func TestAddTrust(t *testing.T) {
	p := filepath.Join(t.TempDir(), "trust.json")
	os.WriteFile(p, []byte(`{"v":1,"mods":[{"id":"other/mod","accepted":"sha256:1"},{"id":"local/zootr","accepted":"sha256:old"}]}`), 0o644)
	if err := addTrust(p, "local/zootr", "content:sha256:f", "sha256:new"); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		V    int                 `json:"v"`
		Mods []map[string]string `json:"mods"`
	}
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &doc)
	if doc.V != 1 || len(doc.Mods) != 2 || doc.Mods[0]["id"] != "other/mod" || doc.Mods[1]["accepted"] != "sha256:new" || doc.Mods[1]["from"] != "content:sha256:f" {
		t.Errorf("%s", b)
	}
}

func TestGameFromInfo(t *testing.T) {
	out := []byte(`{"v":1,"type":"info","build":{"folder":"/v/builds/feb1","present":true,"up_to_date":true}}`)
	if g, ok := gameFromInfo(out); !ok || g != filepath.Join("/v/builds/feb1", exe("longshot-game")) {
		t.Errorf("%q %v", g, ok)
	}
	if _, ok := gameFromInfo([]byte(`{"build":{"folder":"/v/builds/feb1","present":true,"up_to_date":false}}`)); ok {
		t.Error("a stale build counts as built")
	}
	if _, ok := gameFromInfo([]byte("usage: longshot-builder")); ok {
		t.Error("an old builder's answer counts as built")
	}
}

func TestCleanBuilds(t *testing.T) {
	b := t.TempDir()
	for _, d := range []string{"default", "feb1", "2018"} {
		os.MkdirAll(filepath.Join(b, d, "data"), 0o755)
	}
	os.WriteFile(filepath.Join(b, "note.txt"), nil, 0o644)
	gone := cleanBuilds(b, filepath.Join(b, "2018"))
	if len(gone) != 2 {
		t.Errorf("removed %v", gone)
	}
	for _, keep := range []string{"2018", "note.txt"} {
		if _, err := os.Stat(filepath.Join(b, keep)); err != nil {
			t.Errorf("%s removed", keep)
		}
	}
	if cleanBuilds(filepath.Join(b, "none"), "") != nil {
		t.Error("a missing builds folder")
	}
}
