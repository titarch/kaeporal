// Package sig signs and checks versions.json with the host's Ed25519 key.
package sig

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// signed bytes = prefix + data: a signature over anything else never passes as one over versions.json
const prefix = "kaeporal-versions-v1\n"

// GenerateKey writes a new private key to path (refusing to overwrite) and returns the public key, base64.
func GenerateKey(path string) (string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"); err != nil {
		f.Close()
		return "", err
	}
	return base64.StdEncoding.EncodeToString(pub), f.Close()
}

// Sign returns the base64 signature of data with the private key in keyPath.
func Sign(keyPath string, data []byte) (string, error) {
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return "", err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", fmt.Errorf("%s: not a kaeporal signing key", keyPath)
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), []byte(prefix+string(data)))), nil
}

// Verify checks signature (base64, surrounding space ignored) over data against the base64 public key.
func Verify(publicKey string, data []byte, signature string) error {
	pub, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("bad public key")
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil || len(s) != ed25519.SignatureSize {
		return errors.New("bad signature encoding")
	}
	if !ed25519.Verify(pub, []byte(prefix+string(data)), s) {
		return errors.New("signature does not match")
	}
	return nil
}
