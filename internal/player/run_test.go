package player

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/titarch/kaeporal/internal/invite"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.9", true},
		{"v0.10.0", "v0.9.0", true},
		{"v1.0.0", "v1.0.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"0.2.0", "v0.1.0", true},
		{"", "v0.1.0", false},
		{"v0.2", "v0.1.0", false},
		{"v0.2.0", "dev", true},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestRedact(t *testing.T) {
	got := strings.Join(redact([]string{"ap", "connect", "wss://x", "--password", "secret"}), " ")
	if strings.Contains(got, "secret") {
		t.Errorf("password in %q", got)
	}
}

func TestGameName(t *testing.T) {
	for _, ok := range []string{"AP_1", "AP_12767446331268593779"} {
		if !gameName.MatchString(ok) {
			t.Errorf("refused %q", ok)
		}
	}
	for _, bad := range []string{"", "AP_", "AP_1/../x", `..\..\x`, "AP_1 ", "ap_1"} {
		if gameName.MatchString(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	unlock, err := lock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock(p); err == nil {
		t.Error("second lock taken")
	}
	unlock()
	again, err := lock(p)
	if err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	again()
}

func TestFilterEnv(t *testing.T) {
	got := filterEnv([]string{"PATH=/bin", "CLAUDECODE=1", "CLAUDECODE_X=keep"})
	if strings.Join(got, ",") != "PATH=/bin,CLAUDECODE_X=keep" {
		t.Errorf("got %v", got)
	}
}

func TestRedactHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	in := "dump " + home + "/Downloads/game.nup and " + filepath.ToSlash(home) + "/x"
	if out := string(Redact([]byte(in))); strings.Contains(out, home) || !strings.Contains(out, "~/Downloads/game.nup") {
		t.Errorf("got %q", out)
	}
}

func TestUpload(t *testing.T) {
	home, _ := os.UserHomeDir()
	var got, path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, path, auth = string(b), r.URL.EscapedPath(), r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	log := filepath.Join(t.TempDir(), "run.log")
	os.WriteFile(log, []byte("opened "+home+"/game.nup\n"), 0o600)
	var out bytes.Buffer
	r := &runner{Options: Options{Out: &out}}
	r.upload(invite.Invite{Files: srv.URL, User: "u", Pass: "p", Player: "Player 2"}, log)
	if strings.Contains(got, home) || !strings.Contains(got, "~/game.nup") {
		t.Errorf("body %q", got)
	}
	if path != "/logs/Player%202" || !strings.HasPrefix(auth, "Basic ") {
		t.Errorf("path %q auth %q", path, auth)
	}
	if !strings.Contains(out.String(), "log sent") {
		t.Errorf("output %q", out.String())
	}
}

func TestRedactVariants(t *testing.T) {
	home, _ := os.UserHomeDir()
	back := strings.ReplaceAll(home, "/", "\\")
	in := strings.Join([]string{
		home + "/a",
		strings.ToUpper(home) + "/b",
		back + "\\c",
		strings.ReplaceAll(back, "\\", "\\\\") + "\\\\d",
	}, " | ")
	if out := string(Redact([]byte(in))); strings.Contains(strings.ToLower(out), strings.ToLower(filepath.Base(home))) {
		t.Errorf("user name left in %q", out)
	}
}

func TestReplaceFold(t *testing.T) {
	if got := replaceFold(`C:\Users\Ab\x c:\users\ab\y`, `C:\Users\Ab`, "~"); got != `~\x ~\y` {
		t.Errorf("got %q", got)
	}
}

func TestShaderCache(t *testing.T) {
	dir := t.TempDir()
	if shaderCache(dir) != "" {
		t.Error("found a shader cache in an empty cache")
	}
	d := filepath.Join(dir, "shaders", "translator", "driver")
	os.MkdirAll(d, 0o755)
	if got := shaderCache(dir); got != d {
		t.Errorf("got %q", got)
	}
}
