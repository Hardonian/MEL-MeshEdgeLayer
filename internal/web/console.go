package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed assets
var consoleAssets embed.FS

func (s *Server) registerConsole(mux *http.ServeMux) {
	files, err := fs.Sub(consoleAssets, "assets")
	if err != nil {
		return
	}
	index, err := fs.ReadFile(files, "index.html")
	if err != nil || !bytes.Contains(index, []byte("/console/assets/")) {
		// Go-only builds can use a checkout that still contains the legacy bundle.
		return
	}

	mux.HandleFunc("/console/", s.requireMethod(func(w http.ResponseWriter, r *http.Request) {
		asset := strings.TrimPrefix(r.URL.Path, "/console/")
		if asset != "" && !fs.ValidPath(asset) {
			http.NotFound(w, r)
			return
		}
		if asset == "" || path.Ext(asset) == "" {
			w.Header().Set("Cache-Control", "no-cache")
			// Serve the index bytes at both the entry point and client-side routes.
			http.ServeContent(w, r, "index.html", s.processStartedAt, bytes.NewReader(index))
			return
		}
		http.ServeFileFS(w, r, files, asset)
	}, http.MethodGet, http.MethodHead))
}
