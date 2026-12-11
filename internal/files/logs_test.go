package files

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func post(h http.Handler, path, body string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return rec.Code
}

func TestUploads(t *testing.T) {
	dir := t.TempDir()
	h := Mux(fstest.MapFS{"active.json": {Data: []byte(`{"slots":{"Player 2":{},"big":{}}}`)}}, dir)
	if c := post(h, "/logs/Player%202", "a log"); c != http.StatusNoContent {
		t.Fatalf("upload: %d", c)
	}
	got, _ := filepath.Glob(filepath.Join(dir, "Player_2", "*.log"))
	if len(got) != 1 {
		t.Fatalf("stored %v", got)
	}
	if b, _ := os.ReadFile(got[0]); string(b) != "a log" {
		t.Errorf("content %q", b)
	}
	for _, bad := range []string{"/logs/", "/logs/a/b", "/logs/..", "/logs/..."} {
		if c := post(h, bad, "x"); c < 300 {
			t.Errorf("%s accepted: %d", bad, c)
		}
	}
	if c := post(h, "/logs/big", strings.Repeat("x", MaxLog+1)); c != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized log: %d", c)
	}
	if c := post(h, "/logs/Stranger", "x"); c != http.StatusNotFound {
		t.Errorf("upload for a name with no slot: %d", c)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", ".upload-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
	if c := post(h, "/active.json", "x"); c != http.StatusMethodNotAllowed {
		t.Errorf("POST outside /logs: %d", c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/logs/Player_2", nil))
	if rec.Code < 400 {
		t.Errorf("GET of logs allowed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/active.json", nil))
	if rec.Code != 200 {
		t.Errorf("GET active.json: %d", rec.Code)
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"20260101-000000.000", "20260102-000000.000", "20260103-000000.000"} {
		os.WriteFile(filepath.Join(dir, n+".log"), nil, 0o644)
	}
	prune(dir, 2)
	left, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	if len(left) != 2 || !strings.Contains(left[0], "20260102") {
		t.Errorf("left %v", left)
	}
}

func TestNoUploadsWithoutDir(t *testing.T) {
	h := Mux(fstest.MapFS{}, "")
	if c := post(h, "/logs/a", "x"); c != http.StatusMethodNotAllowed {
		t.Errorf("upload without a logs dir: %d", c)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{"Player 2": "Player_2", "../etc": "_etc", "a/b\\c": "a_b_c", ".hidden": "hidden"} {
		if got := safeName(in); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatus(t *testing.T) {
	dir := t.TempDir()
	h := Mux(fstest.MapFS{"active.json": {Data: []byte(`{"slots":{"Player 2":{}}}`)}}, dir)
	for i, body := range []string{`{"state":"a"}`, `{"state":"b"}`} {
		if c := post(h, "/status/Player%202", body); c != http.StatusNoContent {
			t.Fatalf("status %d: %d", i, c)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "Player_2", "status.json")); string(b) != `{"state":"b"}` {
		t.Errorf("the newest status replaces the last: %q", b)
	}
	for path, body := range map[string]string{
		"/status/Player%202": "not json",
		"/status/Stranger":   `{}`,
		"/status/a/b":        `{}`,
	} {
		if c := post(h, path, body); c < 300 {
			t.Errorf("%s %q accepted: %d", path, body, c)
		}
	}
	if c := post(h, "/status/Player%202", `{"x":"`+strings.Repeat("x", MaxStatus)+`"}`); c < 300 {
		t.Errorf("oversized status accepted: %d", c)
	}
}
