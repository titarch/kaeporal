package player

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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
	os.WriteFile(filepath.Join(dir, "exefs", "x.pchtxt"), []byte("zootr's patch"), 0o644)
	// (Longshot's from_content of a folder with no mod.toml, sites.toml or src/: the SHA-256 of nothing)
	if got, err := contentFrom(dir); err != nil || got != "content:sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("%q %v", got, err)
	}
	for _, n := range []string{"sites.toml", "mod.toml", "src"} {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, n), nil, 0o644)
		if _, err := contentFrom(d); err == nil {
			t.Errorf("a seed with %s trusted", n)
		}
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
	for _, d := range []string{"default", "feb1c2a059a26c61", "20188b16687cbb34", "mine"} {
		os.MkdirAll(filepath.Join(b, d, "data"), 0o755)
	}
	os.WriteFile(filepath.Join(b, "note.txt"), nil, 0o644)
	gone := cleanBuilds(b, filepath.Join(b, "20188b16687cbb34"))
	if len(gone) != 2 {
		t.Errorf("removed %v", gone)
	}
	for _, keep := range []string{"20188b16687cbb34", "note.txt", "mine"} {
		if _, err := os.Stat(filepath.Join(b, keep)); err != nil {
			t.Errorf("%s removed", keep)
		}
	}
	// another letter case (Windows' Stat ignores it): still kept
	if gone := cleanBuilds(b, filepath.Join(b, "20188B16687CBB34")); runtime.GOOS == "windows" && len(gone) != 0 {
		t.Errorf("removed %v", gone)
	}
	// a keep spelt so its name is no folder here: nothing goes
	os.MkdirAll(filepath.Join(b, "aaaaaaaaaaaaaaaa"), 0o755)
	if gone := cleanBuilds(b, `\\?\C:\X\builds\20188B16687CBB34`); gone != nil {
		t.Errorf("removed %v for a keep it cannot find", gone)
	}
	if cleanBuilds(filepath.Join(b, "none"), "x") != nil {
		t.Error("a missing builds folder")
	}
}
