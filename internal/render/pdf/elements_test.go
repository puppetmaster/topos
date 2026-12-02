package pdf_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

const elementsSector = `name: Mur
description: Un mur **sympa**.
pdf_layout: split
photos:
  - { id: main, file: ../images/p.jpg }
  - { id: gauche, file: ../images/p.jpg }
illustrations:
  - { file: ../images/p.jpg, caption: Schéma, place: after }
routes:
  - { num: "1", name: Un, grade: 6a, line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
  - { num: "2", name: Deux, grade: 6b }
`

// Les repères du gabarit : chaque bloc d'une page de secteur (titre, description, photos,
// liste, illustration) est retrouvé avec sa page et son cadre, en mm, dans la page.
func TestQueryElements(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-mur.yaml": elementsSector,
	})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sub := topo.ForSector("a", "mur")
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: sub, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache,
		Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PDFScope: "sector:a/mur"}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	els, err := pdf.QueryElements(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	pw, ph := pdf.PageSizeMM(sub)
	if pw != 297 || ph != 210 {
		t.Fatalf("page %v x %v mm", pw, ph)
	}
	type key struct{ kind, id string }
	got := map[key]pdf.Element{}
	for _, e := range els {
		if e.Sector != "mur" || e.Page < 1 || e.X < 0 || e.Y < 0 || e.W <= 0 || e.H <= 0 || e.X+e.W > pw+0.5 || e.Y+e.H > ph+0.5 {
			t.Errorf("élément hors page ou incomplet : %+v", e)
		}
		got[key{e.Kind, e.ID}] = e
	}
	for _, k := range []key{{"title", "mur"}, {"desc", "mur"}, {"photo", "main"}, {"photo", "gauche"}, {"list", "mur"}, {"illustration", "0"}, {"route", "1"}, {"route", "2"}} {
		if _, ok := got[k]; !ok {
			t.Errorf("élément absent : %v (obtenu %+v)", k, els)
		}
	}
	// « split » : photo seule sur sa page, titre et liste sur la suivante, autre photo après
	if m, l, g := got[key{"photo", "main"}], got[key{"list", "mur"}], got[key{"photo", "gauche"}]; m.Page >= l.Page || l.Page >= g.Page {
		t.Errorf("pages : photo %d, liste %d, seconde photo %d", m.Page, l.Page, g.Page)
	}
	// chaque voie a son repère, dans le cadre de la liste, la 2 sous la 1 ou dans la colonne d'à côté
	r1, r2, l := got[key{"route", "1"}], got[key{"route", "2"}], got[key{"list", "mur"}]
	if r1.Page != l.Page || r2.Page != l.Page || r1.Y < l.Y-0.5 || r2.Y+r2.H > l.Y+l.H+0.5 || (r2.X < r1.X+1 && r1.Y+r1.H > r2.Y+0.5) || r1.W <= 0 {
		t.Errorf("voies %+v %+v, liste %+v", r1, r2, l)
	}
	if ti, l := got[key{"title", "mur"}], got[key{"list", "mur"}]; ti.Page != l.Page || ti.Y >= l.Y || ti.X < 11 || ti.X > 13 {
		t.Errorf("titre %+v, liste %+v", ti, l)
	}
}

// Les illustrations du fil qui ne tiennent pas avec la liste ont leur repère « displaced » : ici douze
// pleine largeur, seules les premières y tiennent ; la dernière, ancrée à une voie, est voulue « route ».
// Une illustration « page » n'est jamais signalée.
func TestQueryElementsDisplaced(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	sector := "name: Mur\npdf_layout: split\nphotos:\n  - { id: main, file: ../images/p.jpg }\nillustrations:\n  - { file: ../images/p.jpg, place: page }\n"
	sector += strings.Repeat("  - { file: ../images/p.jpg, width: 100 }\n", 11)
	sector += "  - { file: ../images/p.jpg, width: 100, route: \"2\" }\n"
	sector += "routes:\n  - { num: \"1\", name: Un, grade: 6a }\n  - { num: \"2\", name: Deux, grade: 6b }\n"
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-mur.yaml": sector,
	})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sub := topo.ForSector("a", "mur")
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: sub, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache,
		Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PDFScope: "sector:a/mur"}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	els, err := pdf.QueryElements(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	var moved []pdf.Element
	for _, e := range els {
		if e.Kind == "displaced" {
			moved = append(moved, e)
		}
	}
	if len(moved) == 0 || len(moved) == 12 {
		t.Fatalf("déplacées : %+v", moved)
	}
	// les dernières du fil, dans l'ordre, jusqu'à la 12
	first := 13 - len(moved)
	for k, e := range moved {
		want := "list"
		if k == len(moved)-1 {
			want = "route"
		}
		if e.ID != strconv.Itoa(first+k) || e.Want != want || e.Got != "page" || e.Sector != "mur" || e.Page < 1 || e.W != 0 {
			t.Errorf("déplacée %d : %+v", k, e)
		}
	}
}
