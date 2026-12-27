package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticNamespaces(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "images"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"custom.js", "images/logo.svg", "index.html", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("mounted"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	h := staticFiles(dir)
	for path, want := range map[string]string{"/": "/www/custom.js", "/www/": "mounted", "/www/custom.js": "mounted", "/www/images/logo.svg": "mounted", "/index.js": "services", "/custom.js": "", "/images/logo.svg": "", "/www/index.js": "", "/www/.hidden": "", "/www/images/": ""} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if want == "" && w.Code != 404 || want != "" && (w.Code != 200 || !strings.Contains(w.Body.String(), want)) {
			t.Errorf("%s returned %d, expected %q", path, w.Code, want)
		}
	}
}
