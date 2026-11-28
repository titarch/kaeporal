package sig

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSignVerify(t *testing.T) {
	key := filepath.Join(t.TempDir(), "k")
	pub, err := GenerateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(key); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v", st.Mode().Perm())
	}
	if _, err := GenerateKey(key); err == nil {
		t.Error("overwrote an existing key")
	}
	data := []byte(`{"version":1}`)
	s, err := Sign(key, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(pub, data, s+"\n"); err != nil {
		t.Errorf("valid signature refused: %v", err)
	}
	if Verify(pub, []byte(`{"version":2}`), s) == nil {
		t.Error("signature passed for other data")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if Verify(base64.StdEncoding.EncodeToString(other), data, s) == nil {
		t.Error("signature passed for another key")
	}
	raw, _ := os.ReadFile(key)
	seed, _ := base64.StdEncoding.DecodeString(string(raw[:len(raw)-1]))
	bare := base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), data))
	if Verify(pub, data, bare) == nil {
		t.Error("same key, no prefix: passed")
	}
	for _, bad := range []string{"", "!!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if Verify(pub, data, bad) == nil {
			t.Errorf("malformed signature %q passed", bad)
		}
	}
}
