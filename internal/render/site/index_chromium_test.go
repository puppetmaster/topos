package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Recherche du site publié dans Chromium headless : voir testdata/index_chromium.mjs. Ignoré sans
// node ni Chromium (CHROMIUM : chemin du navigateur) et avec -short.
func TestRouteIndexChromium(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : parcours Chromium ignoré")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : parcours Chromium ignoré")
	}
	chromium := os.Getenv("CHROMIUM")
	if chromium == "" {
		for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
			if p, err := exec.LookPath(name); err == nil {
				chromium = p
				break
			}
		}
	}
	if chromium == "" {
		t.Skip("Chromium absent : parcours ignoré")
	}
	dir := writeTree(t, map[string]string{"topo.yaml": "title: T\nlang: fr\n", "sectors/01-a.yaml": searchSector})
	out, _ := renderDir(t, dir)
	srv := httptest.NewServer(http.FileServer(http.Dir(out)))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join("testdata", "index_chromium.mjs"))
	cmd.Env = append(os.Environ(), "BASE="+srv.URL+"/", "CHROMIUM="+chromium, "WORK="+filepath.Join(t.TempDir(), "chromium"))
	b, err := cmd.CombinedOutput()
	t.Logf("%s", b)
	if err != nil {
		t.Fatalf("parcours Chromium : %v", err)
	}
}
