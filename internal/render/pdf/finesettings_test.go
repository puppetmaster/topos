package pdf_test

import (
	"context"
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

// Les réglages fins arrivent dans data.json : échelle 1 et décalage nul par défaut,
// sauts de page toujours en liste.
func TestPDFFineSettingsData(t *testing.T) {
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": strings.Replace(pdfSectorFor("X", "Aigle"), "routes:",
			"page_breaks: [\"1\"]\nillustrations:\n  - { file: ../images/p.jpg }\n  - { file: ../images/p.jpg, scale: 0.5, offset: { x: 3.5, y: -2 } }\nroutes:", 1),
		"sites/a/sectors/02-y.yaml": pdfSectorFor("Y", "Bison"),
	})
	d, _, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	s := d.Sectors[0]
	if len(s.PageBreaks) != 1 || s.PageBreaks[0] != "1" || len(s.Illustrations) != 2 {
		t.Fatalf("secteur : %+v", s)
	}
	if a := s.Illustrations[0]; a.Scale != 1 || a.Offset != (model.IllOffset{}) {
		t.Errorf("défauts : %+v", a)
	}
	if b := s.Illustrations[1]; b.Scale != 0.5 || b.Offset != (model.IllOffset{X: 3.5, Y: -2}) {
		t.Errorf("réglages : %+v", b)
	}
	if d.Sectors[1].PageBreaks == nil || len(d.Sectors[1].PageBreaks) != 0 {
		t.Errorf("sans saut : %#v", d.Sectors[1].PageBreaks)
	}
}

// Un décalage déplace le cadre de l'illustration (sans toucher à sa taille), une échelle
// la redimensionne ; un décalage énorme reste dans la zone de contenu.
func TestQueryElementsIllustrationOffsetScale(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	// size: m laisse de la marge dans la page de la liste
	for _, place := range []string{", place: after", ", route: \"1\"", ", place: full"} {
		base, ok := findEl(renderSector(t, fineSector("", place+", size: m")), "illustration", "0")
		if !ok {
			t.Fatalf("%s : illustration absente", place)
		}
		moved, ok := findEl(renderSector(t, fineSector("", place+", size: m, offset: { x: 10, y: 6 }")), "illustration", "0")
		if !ok {
			t.Fatalf("%s : illustration décalée absente", place)
		}
		if moved.Page != base.Page || math.Abs(moved.W-base.W) > 0.01 || math.Abs(moved.H-base.H) > 0.01 {
			t.Errorf("%s : taille ou page changée : %+v -> %+v", place, base, moved)
		}
		// borné au bord de la page utile : le décalage demandé n'est pas toujours atteint
		if dx, dy := moved.X-base.X, moved.Y-base.Y; dx < -0.01 || dx > 10.01 || dy < -0.01 || dy > 6.01 || (dx < 0.5 && dy < 0.5) {
			t.Errorf("%s : décalage (%.2f, %.2f), attendu jusqu'à (10, 6)", place, dx, dy)
		}
	}
	// échelle : la largeur suit (liste « after », rangée sous les voies)
	one, _ := findEl(renderSector(t, fineSector("", ", place: after, size: s")), "illustration", "0")
	half, ok := findEl(renderSector(t, fineSector("", ", place: after, size: s, scale: 0.5")), "illustration", "0")
	if !ok || one.W <= 0 || half.W >= one.W*0.9 {
		t.Errorf("échelle 0,5 : %+v contre %+v", half, one)
	}
	// décalage borné au rendu : jamais hors de la page utile (marge de 12 mm)
	pw, ph := 297.0, 210.0
	far, ok := findEl(renderSector(t, fineSector("", ", place: full, offset: { x: 40, y: -40 }")), "illustration", "0")
	if !ok || far.X < 11.9 || far.Y < 11.9 || far.X+far.W > pw-11.9 || far.Y+far.H > ph-11.9 {
		t.Errorf("hors zone de contenu : %+v", far)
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
