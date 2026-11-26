package site

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

func renderInto(t *testing.T, dir, out, cacheDir string) {
	t.Helper()
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: cacheDir}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := (Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
}

// Un second build dans le même dossier produit exactement les mêmes fichiers, sans
// recopier les images inchangées ; une image qui n'est plus utilisée disparaît.
func TestRebuildKeepsImagesAndPrunesStale(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"topo.yaml":    "title: Mon Topo\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: Vue }\n",
		"images/p.jpg": "", "sectors/01-a.yaml": sectorFor("A")})
	out := filepath.Join(t.TempDir(), "site")
	cache := filepath.Join(t.TempDir(), "cache")
	renderInto(t, dir, out, cache)
	first := fileList(t, out)
	img := filepath.Join(out, "images", "panorama-60.jpg")
	st1, err := os.Stat(img)
	if err != nil {
		t.Fatalf("image attendue : %v ; fichiers %v", err, names(first))
	}
	// une image périmée (photo supprimée du topo) traîne dans images/
	stale := filepath.Join(out, "images", "ancienne-60.jpg")
	if err := os.WriteFile(stale, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	renderInto(t, dir, out, cache)
	second := fileList(t, out)
	if strings.Join(names(first), ",") != strings.Join(names(second), ",") {
		t.Fatalf("fichiers différents :\n%v\n%v", names(first), names(second))
	}
	for n, b := range first {
		if !bytes.Equal(b, second[n]) {
			t.Errorf("%s : contenu différent au second build", n)
		}
	}
	st2, _ := os.Stat(img)
	if !os.SameFile(st1, st2) {
		t.Error("image inchangée recopiée")
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("image périmée conservée")
	}
}
