// Package webui embeds the built SPA and serves it from the Go binary —
// one process, one origin, no CORS (spec §8, decision 26). The committed
// dist/index.html is a placeholder; the Docker build overwrites dist/ with
// the real Vite build before compiling.
package webui

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"embed"
)

//go:embed all:dist
var distFS embed.FS

// Handler serves the embedded SPA. Existing files (hashed assets, favicon)
// are served as-is; every other GET path falls back to index.html so
// client-side routes deep-link correctly. API paths never reach this handler
// — the mux routes them to more specific patterns first.
func Handler() http.Handler {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		// The dist directory is embedded at compile time; its absence is a
		// build defect, not a runtime condition.
		panic("webui: embedded dist directory missing: " + err.Error())
	}
	fileServer := http.FileServerFS(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "." {
			if info, statErr := fs.Stat(dist, name); statErr == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}

		// SPA fallback: unknown paths get index.html with a 200 so the
		// client router takes over.
		http.ServeFileFS(w, r, dist, "index.html")
	})
}
