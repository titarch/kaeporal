package fetch

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestFile(t *testing.T) {
	body := []byte("builder bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	dst := filepath.Join(dir, "sub", "tool")
	ctx := context.Background()
	if err := File(ctx, srv.URL+"/tool", sum(body), dst, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, body) {
		t.Errorf("content %q", b)
	}
	bad := filepath.Join(dir, "bad")
	if File(ctx, srv.URL+"/tool", sum([]byte("other")), bad, nil) == nil {
		t.Error("wrong SHA-256 accepted")
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Error("file left after a SHA-256 mismatch")
	}
	if File(ctx, srv.URL+"/missing", sum(body), bad, nil) == nil {
		t.Error("404 accepted")
	}
	if File(ctx, "http://example.com/x", sum(body), bad, nil) == nil {
		t.Error("plain http accepted")
	}
	if File(ctx, srv.URL+"/tool", "", bad, nil) == nil {
		t.Error("download without a SHA-256 accepted")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".download-*"))
	if len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestUnpack(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "a.zip")
	zf, _ := os.Create(zp)
	zw := zip.NewWriter(zf)
	e, _ := zw.Create("zootr.exe")
	e.Write([]byte("exe"))
	zw.Close()
	zf.Close()

	tp := filepath.Join(dir, "a.tar.gz")
	tf, _ := os.Create(tp)
	gw := gzip.NewWriter(tf)
	tw := tar.NewWriter(gw)
	tw.WriteHeader(&tar.Header{Name: "./zootr", Mode: 0o755, Size: 3, Typeflag: tar.TypeReg})
	tw.Write([]byte("elf"))
	tw.Close()
	gw.Close()
	tf.Close()

	for _, c := range []struct{ archive, member, want string }{{zp, "zootr.exe", "exe"}, {tp, "zootr", "elf"}} {
		dst := filepath.Join(dir, "out-"+c.member)
		if err := Unpack(c.archive, c.member, dst); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(dst)
		st, _ := os.Stat(dst)
		if string(b) != c.want || st.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s: %q, mode %v", c.member, b, st.Mode())
		}
	}
	for _, bad := range []string{"../x", "/abs", "a/../../x", ""} {
		if Unpack(zp, bad, filepath.Join(dir, "x")) == nil {
			t.Errorf("member %q accepted", bad)
		}
	}
	if Unpack(zp, "missing", filepath.Join(dir, "x")) == nil {
		t.Error("missing member accepted")
	}
}
