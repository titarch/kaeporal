// Package files serves the host's public folder: active.json and the players' slot files.
package files

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Handler serves root read-only: GET and HEAD of regular files, no directory listing.
func Handler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		st, err := fs.Stat(root, name)
		if name == "" || err != nil || !st.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		// active.json changes with each game: never let a proxy keep an old one
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
}
