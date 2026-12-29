package player

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/room"
)

func TestHarnessTarget(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	r := runner{Options: Options{Layout: l}}
	for _, version := range []string{"v0.33.0", "v0.36.0", "v0.38.0", "v0.39.0", "v0.45.0"} {
		for _, app := range []string{"", "final/game"} {
			r.game = app
			if err := r.zootrConfig(Config{}, version); err != nil {
				t.Fatal(err)
			}
			var cfg struct {
				Targets []struct {
					App, Bridge string
					Harness     bool
				}
			}
			if err := readJSON(l.ZootrConfig(), &cfg); err != nil {
				t.Fatal(err)
			}
			got := cfg.Targets[0]
			if version == "v0.39.0" || version == "v0.45.0" {
				if !checksHistory(version) {
					t.Fatal("missing history check")
				}
				if err := readJSON(l.DiagnosticsConfig(), &cfg); err != nil {
					t.Fatal(err)
				}
				d := cfg.Targets[0]
				if !d.Harness || d.App != got.App || d.Bridge != got.Bridge {
					t.Errorf("different diagnostic target %+v", d)
				}
			}
			if got.Harness != (version == "v0.36.0" || version == "v0.38.0") || got.Bridge != l.Bridge() || app != "" && got.App != app {
				t.Fatalf("target for %s: %+v", version, got)
			}
		}
	}
}

func TestInstalledIdentity(t *testing.T) {
	l := Layout{Root: t.TempDir()}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create("seed.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte(`{"player":1,"slot":"Test","seed":17446744073709551616}`)); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	a := room.Active{Game: "AP_1", Zootr: "v0.38.0", Slots: map[string]room.Slot{"Test": {SHA256: fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))}}}
	write(l.Slot(a.Game), buf.Bytes())
	write(filepath.Join(l.SeedMod(), ".zootr-seed"), []byte("version 0.38.0"))
	check := func() {
		t.Helper()
		if l.checkInstalled(a, "Test") == nil {
			t.Fatal("accepted a missing or stale install")
		}
	}
	check()
	const history = `{"installed":3,"installed_by":"0.38.0","entries":[{"id":2},{"id":3,"extras":{"ap":{"world_version":"0.38.0","player":1,"slot":"Test","seed":17446744073709551616}}}]}`
	index := filepath.Join(l.Tools(), "history", "index.json")
	for _, bad := range []string{"Test", "51616", "0.38.0", `"installed":3`, `"player":1`} {
		write(index, []byte(strings.Replace(history, bad, bad+"1", 1)))
		check()
	}
	write(index, []byte(history))
	if err := l.checkInstalled(a, "Test"); err != nil {
		t.Fatal(err)
	}
	write(l.Slot(a.Game), []byte("wrong slot"))
	check()
}

func TestRequireDiagnostics(t *testing.T) {
	r := runner{Options: Options{Layout: Layout{Root: t.TempDir()}}}
	v := manifest.Versions{Zootr: manifest.Tool{Version: "v0.45.0"}}
	if err := r.prepareDiagnostics(t.Context(), v); err == nil {
		t.Fatal("accepted missing helper")
	}
	v.Diagnostics = &manifest.Tool{Version: "v0.38.0"}
	if err := r.prepareDiagnostics(t.Context(), v); err == nil {
		t.Fatal("accepted stale helper")
	}
	v.Zootr.Version = "v0.38.0"
	if err := r.prepareDiagnostics(t.Context(), v); err != nil || r.splitCLI {
		t.Fatal("old single-CLI support failed", err)
	}
}
