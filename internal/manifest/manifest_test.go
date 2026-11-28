package manifest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
