package manifest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/titarch/kaeporal/internal/sig"
)

const sample = `{"version":1,"serial":3,"zootr":{"version":"v0.17.0","assets":{
"windows":{"url":"https://x/z.zip","sha256":"f8cd5ae76aef74e02253554c058bf6ddd83bbcdd66aa8ccdb057a95fbe587f52","exe":"zootr.exe"}}}}`

func TestFetch(t *testing.T) {
	key := filepath.Join(t.TempDir(), "k")
	pub, _ := sig.GenerateKey(key)
	s, _ := sig.Sign(key, []byte(sample))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/versions.json":
			w.Write(Signed(s, []byte(sample)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	v, err := Fetch(context.Background(), srv.URL+"/versions.json", pub)
	if err != nil {
		t.Fatal(err)
	}
	if v.Serial != 3 {
		t.Errorf("serial %d", v.Serial)
	}
	a, err := v.Zootr.For("windows")
	if err != nil || a.Exe != "zootr.exe" {
		t.Errorf("windows asset %+v (%v)", a, err)
	}
	if _, err := v.Zootr.For("linux"); err == nil {
		t.Error("missing linux asset accepted")
	}
	if _, err := Parse(Signed(s, []byte(sample+" ")), pub); err == nil {
		t.Error("changed versions.json accepted")
	}
	if _, err := Parse(Signed(s, []byte(sample)), ""); err == nil {
		t.Error("accepted without a public key")
	}
	if _, err := Parse([]byte(sample), pub); err == nil {
		t.Error("accepted without a signature line")
	}
}

func TestFetchLocalFile(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "k")
	pub, _ := sig.GenerateKey(key)
	s, _ := sig.Sign(key, []byte(sample))
	f := filepath.Join(dir, "versions.json")
	os.WriteFile(f, Signed(s, []byte(sample)), 0o644)
	if _, err := Fetch(context.Background(), f, pub); err != nil {
		t.Errorf("local file: %v", err)
	}
	os.WriteFile(f, Signed(s, []byte(sample+" ")), 0o644)
	if _, err := Fetch(context.Background(), f, pub); err == nil {
		t.Error("changed local file accepted")
	}
}

func TestCompose(t *testing.T) {
	a := func(u string) Asset { return Asset{URL: u, SHA256: strings.Repeat("a", 64)} }
	pins := Versions{
		Longshot: Tool{Version: "n1", Assets: map[string]Asset{"windows": a("https://l/w"), "linux": a("https://l/l")}},
		Zootr:    Tool{Version: "z1", Assets: map[string]Asset{"windows": a("https://z/w"), "linux": a("https://z/l")}},
	}
	sums := ParseSums(strings.Repeat("b", 64) + "  kaeporal-windows-x64.exe\n" + strings.Repeat("c", 64) + " *kaeporal-linux-x64\n")
	v, err := Compose(pins, "v0.1.0", "https://github.com/o/r/releases/download/", sums, 4)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := v.Kaeporal.For("windows")
	if v.Serial != 4 || v.Kaeporal.Version != "v0.1.0" || w.URL != "https://github.com/o/r/releases/download/v0.1.0/kaeporal-windows-x64.exe" || w.SHA256[0] != 'b' {
		t.Errorf("got %+v", v.Kaeporal)
	}
	if _, err := Compose(pins, "v0.1.0", "https://x", map[string]string{}, 1); err == nil {
		t.Error("composed without kaeporal's sums")
	}
	delete(pins.Zootr.Assets, "linux")
	if _, err := Compose(pins, "v0.1.0", "https://x", sums, 1); err == nil {
		t.Error("composed with incomplete pins")
	}
}

func TestComposeDiagnostics(t *testing.T) {
	sum := strings.Repeat("a", 64)
	asset := Asset{URL: "https://example.org/program", SHA256: sum}
	tool := Tool{Version: "v0.45.0", Assets: map[string]Asset{"linux": asset, "windows": asset}}
	pins := Versions{Longshot: tool, Zootr: tool, Diagnostics: &Tool{Version: tool.Version}}
	sums := map[string]string{"kaeporal-linux-x64": sum, "kaeporal-windows-x64.exe": sum, "zootr-diagnostics-linux-x64": sum}
	compose := func() (Versions, error) { return Compose(pins, "v0.4.0", "https://example.org/download/", sums, 8) }
	if _, err := compose(); err == nil {
		t.Fatal("missing windows helper accepted")
	}
	sums["zootr-diagnostics-windows-x64.exe"] = sum
	v, err := compose()
	if err != nil {
		t.Fatal(err)
	}
	if v.Diagnostics.Assets["windows"].URL != "https://example.org/download/v0.4.0/zootr-diagnostics-windows-x64.exe" || v.Diagnostics.Assets["linux"].SHA256 != sum {
		t.Fatal(v.Diagnostics)
	}
	pins.Diagnostics.Version = "v0.38.0"
	if _, err := compose(); err == nil {
		t.Fatal("mismatched helper accepted")
	}
}
