package pdf_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// renderPoster : l'affiche du site a de dir ; renvoie ses données et le nombre de pages du PDF.
func renderPoster(t *testing.T, dir string) (pdf.PosterData, int) {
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
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	tp := topo.PosterTopo("a")
	if tp == nil {
		t.Fatal("pas d'affiche")
	}
	rc := &render.Context{Topo: tp, Theme: th, OutDir: t.TempDir(), Cache: cache, Logf: func(f string, a ...any) {
		if m := fmt.Sprintf(f, a...); strings.Contains(m, "warning") {
			t.Errorf("typst : %s", m)
		}
	}, PDFScope: pdf.ScopePoster}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	var d pdf.PosterData
	b, err := os.ReadFile(filepath.Join(rc.OutDir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(rc.OutDir, tp.FileBase()+".pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return d, len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(b, -1))
}

// Une seule page dans tous les cas : avec ou sans image, peu ou beaucoup de secteurs, dans les deux styles ; les données
// (chiffres, cotations extrêmes, interdictions, places) viennent du topo.
func TestPoster(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	sector := "name: %s\nwarning: %q\nroutes:\n  - { num: \"1\", name: A, grade: 5b }\n  - { num: \"2\", name: B, grade: 7a+ }\n  - { num: \"3\", name: P, grade: 9a, status: project }\n"
	files := map[string]string{"topo.yaml": "format: 14\ntitle: T\nurl: https://topo.example.org/\n", "sites/a/images/v.jpg": "",
		"sites/a/site.yaml":            "name: Alpha\napproach: 10 min\nposter:\n  image: images/v.jpg\n  credit: Marie\n  sectors: { mur: [0.5, 0.5], disparu: [0.1, 0.1] }\n",
		"sites/a/sectors/01-mur.yaml":  fmt.Sprintf(sector, "Mur", "Interdit en mai"),
		"sites/a/sectors/02-toit.yaml": fmt.Sprintf(sector, "Toit", "")}
	d, pages := renderPoster(t, writeSites(t, files))
	if pages != 1 || d.Lead != "6 voies, 2 secteurs, du 5b au 7a+" || d.Image == nil || len(d.QR) == 0 || d.Address != "topo.example.org" {
		t.Errorf("affiche : %d page(s), %+v", pages, d)
	}
	if len(d.Pins) != 1 || d.Pins[0].N != 1 || !d.Pins[0].Warn || len(d.Rows) != 2 || d.Rows[1].Warn || d.Rows[0].High != "7a+" {
		t.Errorf("secteurs : %+v %+v", d.Pins, d.Rows)
	}
	if len(d.Alerts) != 1 || !strings.Contains(d.Alerts[0], "Mur : Interdit") || !strings.Contains(strings.Join(d.Foot, "|"), "Image : Marie") {
		t.Errorf("interdictions %q, pied %q", d.Alerts, d.Foot)
	}

	// interdiction commune à tous les secteurs : dite une fois, sans les nommer
	files["sites/a/sectors/02-toit.yaml"] = fmt.Sprintf(sector, "Toit", "Interdit en mai")
	files["topo.yaml"] = "format: 14\ntitle: T\n"
	files["sites/a/site.yaml"] = "name: Alpha\nposter: { style: \"1955\" }\n"
	d, pages = renderPoster(t, writeSites(t, files))
	if pages != 1 || len(d.Alerts) != 1 || strings.Contains(d.Alerts[0], "Mur") || d.Rows[0].WarnText != "" || d.Image != nil || len(d.QR) != 0 {
		t.Errorf("sans image : %d page(s), %+v", pages, d)
	}

	// 40 secteurs et une image en hauteur : toujours une page
	for i := range 40 {
		files[fmt.Sprintf("sites/a/sectors/%02d-s%d.yaml", i+3, i)] = fmt.Sprintf(sector, fmt.Sprintf("Un secteur au nom plutôt long %d", i), "")
	}
	files["sites/a/site.yaml"] = "name: Un site au nom vraiment très long, plus que la page\nposter: { image: images/v.jpg }\n"
	if _, pages = renderPoster(t, writeSites(t, files)); pages != 1 {
		t.Errorf("40 secteurs : %d pages", pages)
	}
}
