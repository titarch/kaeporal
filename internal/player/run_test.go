package player

import (
	"path/filepath"
	"strings"
	"testing"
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
