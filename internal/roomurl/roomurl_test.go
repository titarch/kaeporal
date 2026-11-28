package roomurl

import "testing"

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"wss://archipelago.example.com":       "wss://archipelago.example.com:443",
		"wss://archipelago.example.com:38281": "wss://archipelago.example.com:38281",
		"wss://archipelago.example.com/":      "wss://archipelago.example.com:443/",
	} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("%s: got %q (%v), want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ws://a.example.com", "https://a.example.com", "wss://", "wss://u:p@a.example.com", "a.example.com"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
