package pdf_test

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// fineSector : un secteur sans photo, deux voies, une illustration (ill est le YAML de ses
// réglages, après « file ») et des réglages de secteur en tête (head).
func fineSector(head, ill string) string {
	return "name: Mur\n" + head + "illustrations:\n  - { file: ../images/p.jpg" + ill + " }\n" +
		"routes:\n  - { num: \"1\", name: Un, grade: 6a }\n  - { num: \"2\", name: Deux, grade: 6b }\n  - { num: \"3\", name: Trois, grade: 6c }\n"
}

// renderSector rend le seul secteur de yaml et renvoie ses repères.
func renderSector(t *testing.T, yaml string) []pdf.Element {
	t.Helper()
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-mur.yaml": yaml,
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
	return els
}

func findEl(els []pdf.Element, kind, id string) (pdf.Element, bool) {
	for _, e := range els {
		if e.Kind == kind && e.ID == id {
			return e, true
		}
	}
	return pdf.Element{}, false
}

func lastPage(els []pdf.Element) int {
	n := 0
	for _, e := range els {
		n = max(n, e.Page)
	}
	return n
}

// Les réglages arrivent dans data.json : emplacement et largeur effectifs (anciennes clés
// converties), sauts de page toujours en liste.
func TestPDFFineSettingsData(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": strings.Replace(pdfSectorFor("X", "Aigle"), "routes:",
			"page_breaks: [\"1\"]\nillustrations:\n  - { file: ../images/p.jpg }\n  - { file: ../images/p.jpg, width: 25 }\n  - { file: ../images/p.jpg, scale: 0.5, offset: { x: 3.5, y: -2 } }\nroutes:", 1),
		"sites/a/sectors/02-y.yaml": pdfSectorFor("Y", "Bison"),
	})
	d, _, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	s := d.Sectors[0]
	if len(s.PageBreaks) != 1 || s.PageBreaks[0] != "1" || len(s.Illustrations) != 3 {
		t.Fatalf("secteur : %+v", s)
	}
	for i, want := range []float64{0, 0.25, 0.2} { // 0 : largeur d'une colonne (défaut)
		if a := s.Illustrations[i]; a.Place != "auto" || math.Abs(a.Frac-want) > 1e-9 {
			t.Errorf("illustration %d : %+v, largeur voulue %v", i, a, want)
		}
	}
	if d.Sectors[1].PageBreaks == nil || len(d.Sectors[1].PageBreaks) != 0 {
		t.Errorf("sans saut : %#v", d.Sectors[1].PageBreaks)
	}
}

// longSector : un secteur sans photo dont la liste remplit presque la page, avec une
// illustration de largeur w (%) ancrée à la voie 20.
func longSector(w int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "name: Long\nillustrations:\n  - { file: ../images/p.jpg, route: \"20\", width: %d }\nroutes:\n", w)
	for i := 1; i <= longRoutes; i++ {
		fmt.Fprintf(&b, "  - { num: \"%d\", name: Voie numéro %d, grade: 6a, description: \"Une description assez longue pour occuper la ligne entière de la colonne, ou presque.\" }\n", i, i)
	}
	return b.String()
}

const longRoutes = 30

// La largeur commande l'emplacement : trop large, l'illustration ne tient pas avec la liste et
// passe sur une page à part ; réduite, elle revient sur la page de la liste (dans les colonnes,
// à côté ou dessous) et la page en trop disparaît. Plus petite, elle est plus étroite.
func TestIllustrationWidthBringsItBack(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	big := renderSector(t, longSector(100))
	ib, ok := findEl(big, "illustration", "0")
	if !ok || lastPage(big) != 2 || ib.Page != 2 {
		t.Fatalf("largeur 100 : page %d sur %d, attendu page à part (%v)", ib.Page, lastPage(big), ok)
	}
	small := renderSector(t, longSector(20))
	is, ok := findEl(small, "illustration", "0")
	if !ok || lastPage(small) != 1 || is.Page != 1 {
		t.Fatalf("largeur 20 : page %d sur %d, attendu avec la liste (%v)", is.Page, lastPage(small), ok)
	}
	smaller := renderSector(t, longSector(12))
	if i2, ok := findEl(smaller, "illustration", "0"); !ok || i2.Page != 1 || i2.W >= is.W {
		t.Errorf("largeur 12 : %+v, plus étroite que %+v attendu", i2, is)
	}
}

// Un saut de page force la voie N en haut d'une nouvelle page ; le numéro inconnu, le saut
// avant la première voie et les doublons ne changent rien.
func TestPageBreaksAddPage(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	plain := renderSector(t, fineSector("", ""))
	if n := lastPage(plain); n != 1 {
		t.Fatalf("sans saut : %d pages", n)
	}
	for _, head := range []string{"page_breaks: [\"9\"]\n", "page_breaks: [\"1\"]\n"} {
		if n := lastPage(renderSector(t, fineSector(head, ""))); n != 1 {
			t.Errorf("%q : %d pages, attendu 1", head, n)
		}
	}
	brk := renderSector(t, fineSector("page_breaks: [\"3\", \"3\"]\n", ""))
	if n := lastPage(brk); n != 2 {
		t.Fatalf("saut avant 3 : %d pages, attendu 2 (%+v)", n, brk)
	}
	var lists []pdf.Element
	for _, e := range brk {
		if e.Kind == "list" {
			lists = append(lists, e)
		}
	}
	if len(lists) != 2 || lists[0].Page != 1 || lists[1].Page != 2 {
		t.Errorf("listes : %+v", lists)
	}
	two := renderSector(t, fineSector("page_breaks: [\"2\", \"3\"]\n", ""))
	if n := lastPage(two); n != 3 {
		t.Errorf("sauts avant 2 et 3 : %d pages, attendu 3", n)
	}
	// l'illustration ancrée à la voie 3 la suit sur sa page
	anch := renderSector(t, fineSector("page_breaks: [\"3\"]\n", ", route: \"3\""))
	if il, ok := findEl(anch, "illustration", "0"); !ok || il.Page != 2 {
		t.Errorf("illustration ancrée : %+v (%v)", il, ok)
	}
}

// Habillage : une illustration plus large qu'une colonne, avec une liste plus haute qu'elle,
// se pose en haut, du côté voulu ; les premières voies la longent, les suivantes reprennent
// toute la largeur dessous, sur deux colonnes.
func TestIllustrationWrappedByList(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	const colw = (297.0 - 24 - 8) / 2
	for _, side := range []string{"", "left"} {
		var b strings.Builder
		fmt.Fprintf(&b, "name: Long\nillustrations:\n  - { file: ../images/p.jpg, width: 55, side: %q }\nroutes:\n", side)
		for i := 1; i <= 24; i++ {
			fmt.Fprintf(&b, "  - { num: \"%d\", name: Voie %d, grade: 6a, description: \"Une description assez longue pour occuper une ligne.\" }\n", i, i)
		}
		els := renderSector(t, b.String())
		il, ok := findEl(els, "illustration", "0")
		first, ok1 := findEl(els, "route", "1")
		last, ok2 := findEl(els, "route", "24")
		if !ok || !ok1 || !ok2 || lastPage(els) != 1 {
			t.Fatalf("side %q : %d pages, illustration %+v", side, lastPage(els), il)
		}
		// la première voie longe l'image, du bon côté
		beside := first.Y < il.Y+il.H && (side == "left") == (first.X > il.X+il.W-1)
		if !beside || first.W >= colw {
			t.Errorf("side %q : voie 1 %+v, illustration %+v : attendue à côté", side, first, il)
		}
		// la dernière est dessous, à la largeur d'une colonne
		if last.Y < il.Y+il.H || abs(last.W-colw) > 0.6 {
			t.Errorf("side %q : voie 24 %+v, illustration %+v : attendue dessous, colonne de %.1f mm", side, last, il, colw)
		}
	}
}

// Petite illustration sans voie : en tête de la deuxième colonne, ou de la première avec side: left.
func TestIllustrationSideInColumns(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	const colw = (297.0 - 24 - 8) / 2
	for _, c := range []struct {
		side string
		left bool
	}{{"", false}, {"left", true}} {
		sec := "name: Mur\npdf_layout: split\nphotos:\n  - { id: g, file: ../images/p.jpg }\nillustrations:\n  - { file: ../images/p.jpg, width: 20, side: \"" + c.side + "\" }\nroutes:\n" +
			"  - { num: \"1\", name: Un, grade: 6a }\n  - { num: \"2\", name: Deux, grade: 6b }\n  - { num: \"3\", name: Trois, grade: 6c }\n"
		il := sectorElements(t, sec)["illustration:0"]
		if len(il) != 1 || (il[0].X < 12+colw) != c.left {
			t.Errorf("side %q : %+v, attendu dans la colonne %s", c.side, il, map[bool]string{true: "de gauche", false: "de droite"}[c.left])
		}
	}
}
