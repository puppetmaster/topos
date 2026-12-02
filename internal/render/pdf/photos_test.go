package pdf_test

import (
	"context"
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
