package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"strings"
)

//go:embed assets
var bundled embed.FS

func staticFiles(dir string) http.Handler {
	base, _ := fs.Sub(bundled, "assets")
	root, err := os.OpenRoot(dir)
	if err != nil {
		panic(err)
	}
	extra := root.FS()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		source := base
		if relative, ok := strings.CutPrefix(name, "www/"); ok {
			source, name = extra, relative
		}
		if name == "" {
			name = "index.html"
		}
		for _, part := range strings.Split(name, "/") {
			if strings.HasPrefix(part, ".") {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		if info, err := fs.Stat(source, name); err == nil && info.Mode().IsRegular() {
			http.ServeFileFS(w, r, source, name)
			return
		}
		http.NotFound(w, r)
	})
}
