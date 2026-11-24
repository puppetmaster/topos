package render_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

// Les images de référence ne servent qu'à l'éditeur : ni le site ni les données
// du PDF ne doivent les mentionner, et le build ne doit pas les traiter
// (pas de copie ni de redimensionnement).
func TestReferencesIgnoredByRenderers(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	for x := range 200 {
		for y := range 120 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, img, nil); err != nil {
		t.Fatal(err)
	}
	write("images/photo.jpg", jb.Bytes())
	write("images/refs/zz-secret-ouvreur.jpg", jb.Bytes())
	write("topo.yaml", []byte("title: T\ncover: images/photo.jpg\n"))
	write("sectors/01-a.yaml", []byte(`name: A
photos:
  - id: main
    file: ../images/photo.jpg
    references:
      - file: ../images/refs/zz-secret-ouvreur.jpg
        label: Libellé-secret-ouvreur
        opacity: 0.6
        transform: [0.1, 0.1, 1.2, 4]
routes:
  - num: "1"
    name: V
    grade: 6a
    line:
      photo: main
      points: [[0.2, 0.9], [0.3, 0.2]]
`))
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if errs := topo.Check(); len(errs) > 0 {
		for _, is := range errs {
			if !is.Warning {
				t.Fatal(is)
			}
		}
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(t.TempDir(), "cache")
	rc := func(out string) *render.Context {
		return &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: &imgproc.Cache{Dir: cacheDir}, Logf: func(string, ...any) {}}
	}

	siteOut := filepath.Join(t.TempDir(), "site")
	if err := (site.Renderer{}).Render(context.Background(), rc(siteOut)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(siteOut, "index.html")); err != nil {
		t.Fatal("le site n'a pas été produit : ", err)
	}
	data, err := pdf.BuildData(rc(filepath.Join(t.TempDir(), "pdf")))
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(js, []byte("secret-ouvreur")) || bytes.Contains(js, []byte("refs/")) {
		t.Errorf("les données du PDF mentionnent une référence : %s", js)
	}
	for _, root := range []string{siteOut, cacheDir} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.Contains(p, "secret-ouvreur") {
				t.Errorf("fichier de référence produit : %s", p)
			}
			if b, _ := os.ReadFile(p); strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".json") || strings.HasSuffix(p, ".js") {
				if bytes.Contains(b, []byte("secret-ouvreur")) {
					t.Errorf("%s mentionne une référence", p)
				}
			}
			return nil
		})
	}
}
