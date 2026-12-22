package pdf_test

import (
	"context"
	"fmt"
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

// photosSector : deux photos ; la voie 1 est tracée sur les deux, 2 sur g, 3 sans tracé (suit 2), 4 et 5 sur d.
const photosSector = `name: Mur
%s
photos:
  - { id: g, file: ../images/p.jpg%s }
  - { id: d, file: ../images/p.jpg%s }
routes:
  - num: "1"
    name: Bord
    grade: 6a
    line: { photo: g, points: [[0.9, 0.9], [0.9, 0.1]] }
    lines:
      - { photo: d, points: [[0.1, 0.9], [0.1, 0.1]] }
  - { num: "2", name: Deux, grade: 6b, line: { photo: g, points: [[0.5, 0.9], [0.5, 0.1]] } }
  - { num: "3", name: Trois, grade: 6c }
  - { num: "4", name: Quatre, grade: 7a, line: { photo: d, points: [[0.4, 0.9], [0.4, 0.1]] } }
  - { num: "5", name: Cinq, grade: 7b, line: { photo: d, points: [[0.6, 0.9], [0.6, 0.1]] } }
`

// photosElements rend le secteur seul et renvoie ses repères, par nature puis identifiant (tous, dans l'ordre).
func photosElements(t *testing.T, head, sideG, sideD string) map[string][]pdf.Element {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	sec := strings.Replace(photosSector, "%s", head, 1)
	sec = strings.Replace(sec, "%s", sideG, 1)
	sec = strings.Replace(sec, "%s", sideD, 1)
	return sectorElements(t, sec)
}

// sectorElements rend le secteur « mur » seul et renvoie ses repères, par nature puis identifiant.
func sectorElements(t *testing.T, sec string) map[string][]pdf.Element {
	t.Helper()
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	dir := writeSites(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-mur.yaml": sec,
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
	out := map[string][]pdf.Element{}
	for _, e := range els {
		out[e.Kind+":"+e.ID] = append(out[e.Kind+":"+e.ID], e)
	}
	return out
}

func pages(es []pdf.Element) []int {
	var out []int
	for _, e := range es {
		out = append(out, e.Page)
	}
	return out
}

// each : une partie par photo, avec ses voies ; la voie 1 (deux photos) dans les deux listes, la 3 (sans tracé) avec la 2.
func TestPhotosEach(t *testing.T) {
	els := photosElements(t, "pdf_photos: each", "", "")
	g, d := els["photo:g"], els["photo:d"]
	if len(g) != 1 || len(d) != 1 || g[0].Page == d[0].Page {
		t.Fatalf("photos : g %v, d %v", pages(g), pages(d))
	}
	pg, pd := g[0].Page, d[0].Page
	want := map[string][]int{"1": {pg, pd}, "2": {pg}, "3": {pg}, "4": {pd}, "5": {pd}}
	for num, ps := range want {
		got := pages(els["route:"+num])
		if len(got) != len(ps) {
			t.Errorf("voie %s : pages %v, attendu %v", num, got, ps)
			continue
		}
		for i := range ps {
			if got[i] != ps[i] {
				t.Errorf("voie %s : pages %v, attendu %v", num, got, ps)
			}
		}
	}
}

// together : les deux photos côte à côte, à la même hauteur, sur la page de toute la liste.
func TestPhotosTogether(t *testing.T) {
	els := photosElements(t, "pdf_photos: together", "", "")
	g, d := els["photo:g"], els["photo:d"]
	if len(g) != 1 || len(d) != 1 {
		t.Fatalf("photos : g %v, d %v", pages(g), pages(d))
	}
	if g[0].Page != d[0].Page || d[0].X <= g[0].X+g[0].W-0.5 || abs(g[0].Y-d[0].Y) > 0.5 || abs(g[0].H-d[0].H) > 0.5 {
		t.Errorf("rangée : g %+v, d %+v", g[0], d[0])
	}
	for _, num := range []string{"1", "2", "3", "4", "5"} {
		if r := els["route:"+num]; len(r) != 1 || r[0].Page != g[0].Page {
			t.Errorf("voie %s : %v (page des photos %d)", num, pages(r), g[0].Page)
		}
	}
}

// pdf_side : photo à droite (ou à gauche) de sa liste, sur la même page.
func TestPhotoSide(t *testing.T) {
	for _, side := range []string{"right", "left"} {
		els := photosElements(t, "pdf_photos: each", ", pdf_side: "+side, ", pdf_side: "+side)
		for _, id := range []string{"g", "d"} {
			p := els["photo:"+id]
			var l *pdf.Element
			for i, e := range els["list:mur"] {
				if len(p) == 1 && e.Page == p[0].Page {
					l = &els["list:mur"][i]
				}
			}
			if len(p) != 1 || l == nil {
				t.Fatalf("%s, photo %s : photo %v, liste absente de sa page", side, id, pages(p))
			}
			if right := p[0].X > l.X; right != (side == "right") {
				t.Errorf("%s, photo %s : photo x=%v, liste x=%v", side, id, p[0].X, l.X)
			}
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// pdf_layout: above : photo au-dessus de sa liste, sur la même page, même avec un côté voulu.
func TestPhotoAbove(t *testing.T) {
	els := photosElements(t, "pdf_layout: above", ", pdf_side: right", "")
	p, l := els["photo:g"], els["list:mur"]
	if len(p) != 1 || len(l) == 0 || l[0].Page != p[0].Page || p[0].Y+p[0].H > l[0].Y+0.5 {
		t.Errorf("photo %+v, liste %+v", p, l)
	}
}

// manyRoutes : une photo et n voies (liste trop longue pour tenir à côté de la photo ou sous elle).
func manyRoutes(n int, head, side string) string {
	var b strings.Builder
	b.WriteString("name: Mur\n" + head + "\nphotos:\n  - { id: g, file: ../images/p.jpg" + side + " }\nroutes:\n")
	for i := 1; i <= n; i++ {
		x := 0.05 + 0.9*float64(i)/float64(n+1)
		fmt.Fprintf(&b, "  - { num: \"%d\", name: Voie numéro %d, grade: 6a, description: Une description assez longue pour prendre deux lignes dans la liste des voies du secteur., line: { photo: g, points: [[%.3f, 0.9], [%.3f, 0.1]] } }\n", i, i, x, x)
	}
	return b.String()
}

// Liste trop longue : un choix explicite (photo à gauche, à droite, dessus) est respecté, la liste continuant sur
// la page suivante ; « Auto » garde « Deux pages » (photo seule, liste sur la page suivante).
func TestLongListExplicitLayout(t *testing.T) {
	routePages := func(els map[string][]pdf.Element, n int) (first, last int) {
		first, last = 99, 0
		for i := 1; i <= n; i++ {
			for _, e := range els["route:"+strconv.Itoa(i)] {
				first, last = min(first, e.Page), max(last, e.Page)
			}
		}
		return first, last
	}
	const n = 30
	for _, tc := range []struct{ name, head, side string }{
		{"gauche", "", ", pdf_side: left"}, {"droite", "", ", pdf_side: right"}, {"dessus", "pdf_layout: above", ""},
	} {
		els := sectorElements(t, manyRoutes(n, tc.head, tc.side))
		p := els["photo:g"]
		first, last := routePages(els, n)
		if len(p) != 1 || first != p[0].Page || last <= first || len(els["layout:above"])+len(els["layout:left"])+len(els["layout:right"]) != 0 {
			t.Fatalf("%s : photo %v, voies pages %d à %d, repères %v", tc.name, pages(p), first, last, els)
		}
		var l *pdf.Element
		for i, e := range els["list:mur"] {
			if e.Page == p[0].Page {
				l = &els["list:mur"][i]
			}
		}
		if l == nil {
			t.Fatalf("%s : pas de liste sur la page de la photo", tc.name)
		}
		switch tc.name {
		case "gauche":
			if p[0].X >= l.X {
				t.Errorf("gauche : photo x=%v, liste x=%v", p[0].X, l.X)
			}
		case "droite":
			if p[0].X <= l.X {
				t.Errorf("droite : photo x=%v, liste x=%v", p[0].X, l.X)
			}
		case "dessus":
			if p[0].Y+p[0].H > l.Y+0.5 {
				t.Errorf("dessus : photo %+v, liste %+v", p[0], *l)
			}
		}
	}
	els := sectorElements(t, manyRoutes(n, "", ""))
	if first, _ := routePages(els, n); len(els["photo:g"]) != 1 || first <= els["photo:g"][0].Page {
		t.Errorf("auto : photo %v, première voie page %d", pages(els["photo:g"]), first)
	}
}

// Largeur d'une illustration dans la liste : sans width, celle d'une colonne ; une largeur proche (45 %) est
// aimantée à la colonne ; une petite (30 %) est gardée. A4 paysage : colonne de (297 - 2×12 - 8) / 2 mm.
func TestIllustrationColumnWidth(t *testing.T) {
	const colw = (297.0 - 24 - 8) / 2
	for _, c := range []struct {
		width string
		want  float64
	}{{"", colw}, {", width: 45", colw}, {", width: 30", 0.3 * (297 - 24)}} {
		sec := "name: Mur\npdf_layout: split\nphotos:\n  - { id: g, file: ../images/p.jpg }\nillustrations:\n  - { file: ../images/p.jpg, route: \"2\"" + c.width + " }\nroutes:\n" +
			"  - { num: \"1\", name: Un, grade: 6a }\n  - { num: \"2\", name: Deux, grade: 6b }\n  - { num: \"3\", name: Trois, grade: 6c }\n"
		il := sectorElements(t, sec)["illustration:0"]
		if len(il) != 1 || abs(il[0].W-c.want) > 0.6 {
			t.Errorf("width%q : %+v, largeur voulue %.1f mm", c.width, il, c.want)
		}
	}
}

// Illustration qui termine une colonne : centrée en hauteur dans la place qui reste jusqu'au bas de la zone de la
// liste (ici une page à elle : « Deux pages », trois voies courtes).
func TestIllustrationCenteredInColumn(t *testing.T) {
	sec := "name: Mur\npdf_layout: split\nphotos:\n  - { id: g, file: ../images/p.jpg }\nillustrations:\n  - { file: ../images/p.jpg, route: \"3\", width: 20 }\nroutes:\n" +
		"  - { num: \"1\", name: Un, grade: 6a }\n  - { num: \"2\", name: Deux, grade: 6b }\n  - { num: \"3\", name: Trois, grade: 6c }\n"
	els := sectorElements(t, sec)
	il, r3 := els["illustration:0"], els["route:3"]
	if len(il) != 1 || len(r3) != 1 {
		t.Fatalf("illustration %v, voie 3 %v", il, r3)
	}
	// page A4 paysage, marges 12 mm (bas 15) : le bas de la zone de la liste est vers 195 mm ; centrée, l'image
	// laisse à peu près autant de place au-dessus qu'au-dessous
	above, below := il[0].Y-(r3[0].Y+r3[0].H), 195-(il[0].Y+il[0].H)
	if above < 20 || abs(above-below) > 25 {
		t.Errorf("illustration %+v, voie 3 %+v : %0.f mm au-dessus, %0.f mm au-dessous", il[0], r3[0], above, below)
	}
}

// Sous-secteurs (photos nommées) : la vue d'ensemble d'abord, seule, puis une partie par zone avec ses voies (la 1, tracée
// dans les deux zones, dans les deux listes ; la 3, sans tracé, avec la 2), quel que soit pdf_photos.
func TestPhotoParts(t *testing.T) {
	sec := strings.Replace(photosSector, "%s", "pdf_photos: together", 1)
	sec = strings.Replace(sec, "%s", ", part: Gauche, zoom: { of: v, rect: [0, 0, 0.5, 1] }", 1) // cadre et nom sur la vue d'ensemble
	sec = strings.Replace(sec, "%s", ", part: Droite", 1)
	sec = strings.Replace(sec, "photos:\n", "photos:\n  - { id: v, file: ../images/p.jpg }\n", 1)
	els := sectorElements(t, sec)
	v, g, d := els["photo:v"], els["photo:g"], els["photo:d"]
	if len(v) != 1 || len(g) != 1 || len(d) != 1 || v[0].Page >= g[0].Page || g[0].Page >= d[0].Page {
		t.Fatalf("photos : v %v, g %v, d %v", pages(v), pages(g), pages(d))
	}
	pg, pd := g[0].Page, d[0].Page
	want := map[string][]int{"1": {pg, pd}, "2": {pg}, "3": {pg}, "4": {pd}, "5": {pd}}
	for num, ps := range want {
		if got := pages(els["route:"+num]); fmt.Sprint(got) != fmt.Sprint(ps) {
			t.Errorf("voie %s : pages %v, attendu %v", num, got, ps)
		}
	}
	for _, r := range els["route:1"] {
		if r.Page == v[0].Page {
			t.Error("liste sur la page de la vue d'ensemble")
		}
	}
}
