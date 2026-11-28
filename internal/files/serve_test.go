package files

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	root := fstest.MapFS{
		"active.json":        {Data: []byte(`{"version":1}`)},
		"games/AP_1/x.apznx": {Data: []byte("slot")},
	}
	h := Handler(root)
	cases := []struct {
		method, path string
		want         int
	}{
		{"GET", "/active.json", 200},
		{"HEAD", "/active.json", 200},
		{"GET", "/games/AP_1/x.apznx", 200},
		{"GET", "/", 404},
		{"GET", "/games/", 404},
		{"GET", "/games", 404},
		{"GET", "/missing", 404},
		{"GET", "/../etc/passwd", 404},
		{"POST", "/active.json", 405},
		{"PUT", "/active.json", 405},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/active.json", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control: got %q", got)
	}
}
