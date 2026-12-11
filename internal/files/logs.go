package files

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// MaxLog caps one uploaded log; KeepLogs is how many each player keeps; MaxStatus caps a live status.
const (
	MaxLog    = 20 << 20
	KeepLogs  = 20
	MaxStatus = 256 << 10
)

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// safeName turns a player name into a folder name: no separators, no dots in front, at most 40 characters.
func safeName(player string) string {
	n := strings.TrimLeft(unsafeName.ReplaceAllString(player, "_"), ".")
	if len(n) > 40 {
		n = n[:40]
	}
	return n
}

// players are the slot names in root's active.json: only they may upload, so leaked credentials cannot fill the disk.
func players(root fs.FS) map[string]bool {
	var a struct {
		Slots map[string]json.RawMessage `json:"slots"`
	}
	b, err := fs.ReadFile(root, "active.json")
	if err != nil || json.Unmarshal(b, &a) != nil {
		return nil
	}
	out := map[string]bool{}
	for n := range a.Slots {
		out[n] = true
	}
	return out
}

// Uploads takes POST /logs/<player> from a player of the current game: the body goes to dir/<player>/<time>.log,
// older logs beyond KeepLogs removed.
func Uploads(dir string, root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		raw := strings.TrimPrefix(r.URL.Path, "/logs/")
		player := safeName(raw)
		if player == "" || strings.Contains(raw, "/") || !players(root)[raw] {
			http.NotFound(w, r)
			return
		}
		pdir := filepath.Join(dir, player)
		if err := os.MkdirAll(pdir, 0o755); err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		tmp, err := os.CreateTemp(pdir, ".upload-*")
		if err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		defer os.Remove(tmp.Name())
		_, err = io.Copy(tmp, http.MaxBytesReader(w, r.Body, MaxLog))
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			http.Error(w, "log too large or cut short", http.StatusRequestEntityTooLarge)
			return
		}
		name := filepath.Join(pdir, time.Now().UTC().Format("20060102-150405.000")+".log")
		if err := os.Rename(tmp.Name(), name); err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		prune(pdir, KeepLogs)
		w.WriteHeader(http.StatusNoContent)
	})
}

// Status takes POST /status/<player> from a player of the current game: a JSON status (docs/host-fixes.md) that
// replaces dir/<player>/status.json.
func Status(dir string, root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		raw := strings.TrimPrefix(r.URL.Path, "/status/")
		player := safeName(raw)
		if player == "" || strings.Contains(raw, "/") || !players(root)[raw] {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxStatus))
		if err != nil || !json.Valid(body) {
			http.Error(w, "not a status", http.StatusBadRequest)
			return
		}
		pdir := filepath.Join(dir, player)
		if err := os.MkdirAll(pdir, 0o755); err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		tmp, err := os.CreateTemp(pdir, ".status-*")
		if err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(body)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), filepath.Join(pdir, "status.json"))
		}
		if err != nil {
			http.Error(w, "cannot store", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func prune(dir string, keep int) {
	logs, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	sort.Strings(logs)
	for len(logs) > keep {
		os.Remove(logs[0])
		logs = logs[1:]
	}
}

// Mux serves root read-only and, when logs is not "", takes the current players' logs under /logs/ and live statuses
// under /status/.
func Mux(root fs.FS, logs string) http.Handler {
	files := Handler(root)
	if logs == "" {
		return files
	}
	m := http.NewServeMux()
	m.Handle("/logs/", Uploads(logs, root))
	m.Handle("/status/", Status(logs, root))
	m.Handle("/", files)
	return m
}
