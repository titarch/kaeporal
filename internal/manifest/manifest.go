// Package manifest reads versions.json: the tool versions both players use, signed by the host.
package manifest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/sig"
)

// URL is where versions.json lives: its first line is the signature of the rest.
const URL = "https://raw.githubusercontent.com/titarch/kaeporal/main/versions.json"

// PublicKey checks versions.json. Set by `kaeporal keygen`; the private key never leaves the host's PC.
const PublicKey = "2WbDLQEfjFQOE+0nrjs7795vQAkqJwCS7gUi0TEfkxc="

// Asset is one platform's download. Exe is the program's path inside an archive ("" when the file is the program).
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Exe    string `json:"exe,omitempty"`
}

// Tool is one program's version and its downloads by GOOS ("windows", "linux").
type Tool struct {
	Version string           `json:"version"`
	Assets  map[string]Asset `json:"assets"`
}

// Versions is versions.json.
type Versions struct {
	Version     int   `json:"version"`
	Serial      int   `json:"serial"`
	Kaeporal    Tool  `json:"kaeporal"`
	Longshot    Tool  `json:"longshot"`
	Zootr       Tool  `json:"zootr"`
	Diagnostics *Tool `json:"diagnostics,omitempty"`
}

// For returns the tool's asset for goos.
func (t Tool) For(goos string) (Asset, error) {
	a, ok := t.Assets[goos]
	if !ok || a.URL == "" || len(a.SHA256) != 64 {
		return a, fmt.Errorf("version %s has no download for %s", t.Version, goos)
	}
	return a, nil
}

// Signed returns versions.json as served: the signature line, then the body.
func Signed(signature string, body []byte) []byte {
	return append([]byte(strings.TrimSpace(signature)+"\n"), body...)
}

// Parse checks a served versions.json with key, then decodes it.
func Parse(data []byte, key string) (Versions, error) {
	var v Versions
	signature, body, ok := strings.Cut(string(data), "\n")
	if !ok {
		return v, fmt.Errorf("versions.json: no signature line")
	}
	if key == "" {
		return v, fmt.Errorf("this kaeporal has no public key to check versions.json")
	}
	if err := sig.Verify(key, []byte(body), signature); err != nil {
		return v, fmt.Errorf("versions.json: %w", err)
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return v, fmt.Errorf("versions.json: %w", err)
	}
	if v.Version != 1 {
		return v, fmt.Errorf("versions.json version %d: update kaeporal", v.Version)
	}
	return v, nil
}

// Fetch reads versions.json from url (https, or a local file path for tests) and checks it with key.
func Fetch(ctx context.Context, url, key string) (Versions, error) {
	var data []byte
	var err error
	if strings.Contains(url, "://") {
		data, err = fetch.Get(ctx, url, nil, 1<<20)
	} else {
		data, err = os.ReadFile(url)
	}
	if err != nil {
		return Versions{}, err
	}
	return Parse(data, key)
}

// Compose returns pins with kaeporal's release tag added: its assets at base/<tag>/<name>, checked by sums (file name to
// SHA-256, as in SHA256SUMS), and serial set.
func Compose(pins Versions, tag, base string, sums map[string]string, serial int) (Versions, error) {
	v := pins
	v.Version, v.Serial = 1, serial
	v.Kaeporal = Tool{Version: tag, Assets: map[string]Asset{}}
	for goos, name := range map[string]string{"windows": "kaeporal-windows-x64.exe", "linux": "kaeporal-linux-x64"} {
		sum, ok := sums[name]
		if !ok || len(sum) != 64 {
			return v, fmt.Errorf("SHA256SUMS has no %s", name)
		}
		v.Kaeporal.Assets[goos] = Asset{URL: strings.TrimRight(base, "/") + "/" + tag + "/" + name, SHA256: sum}
	}
	if pins.Diagnostics != nil {
		if pins.Diagnostics.Version != pins.Zootr.Version {
			return v, fmt.Errorf("diagnostics version must match zootr")
		}
		v.Diagnostics = &Tool{Version: pins.Zootr.Version, Assets: map[string]Asset{}}
		for os, name := range map[string]string{"windows": "zootr-diagnostics-windows-x64.exe", "linux": "zootr-diagnostics-linux-x64"} {
			if len(sums[name]) != 64 {
				return v, fmt.Errorf("SHA256SUMS has no %s", name)
			}
			v.Diagnostics.Assets[os] = Asset{URL: strings.TrimRight(base, "/") + "/" + tag + "/" + name, SHA256: sums[name]}
		}
	}
	for name, t := range map[string]Tool{"longshot": v.Longshot, "zootr": v.Zootr} {
		for _, goos := range []string{"windows", "linux"} {
			if _, err := t.For(goos); err != nil {
				return v, fmt.Errorf("pins: %s: %w", name, err)
			}
		}
	}
	return v, nil
}

// ParseSums reads SHA256SUMS lines ("<sha256>  <name>").
func ParseSums(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 {
			out[strings.TrimPrefix(f[1], "*")] = f[0]
		}
	}
	return out
}
