package render_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

// linesSector : la voie 1 est tracée sur les deux photos (nom écrit sur les deux), la
// voie 2 part de son relais sur la photo de droite, la voie 3 n'est qu'à droite.
const linesSector = `name: A
photos:
  - { id: g, file: ../images/p.jpg }
  - { id: d, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Bord
    pitches: [{ grade: 6a }, { grade: 6b }]
    line: { photo: g, points: [[0.9, 0.9], [0.9, 0.5], [0.9, 0.1]], belays: [1], name: true }
    lines:
      - { photo: d, points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]], belays: [1], name: true }
  - num: "2"
    name: Variante
    pitches: [{ grade: 6a }, { grade: 7a }]
    line: { photo: d, from: { route: "1", belay: 1 }, points: [[0.1, 0.5], [0.3, 0.1]] }
  - num: "3"
    name: Droite
    grade: 6c
    line: { photo: d, points: [[0.5, 0.9], [0.5, 0.1]] }
`

// Chaque photo dessine le tracé que chaque voie y a : la voie 1 sur les deux, son départ
// commun à droite ; les tracés désignent les voies du secteur.
func TestLinesOnSeveralPhotos(t *testing.T) {
	rc, _ := topoWith(t, linesSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	left, right := render.Lines(rc, s, &s.Photos[0]), render.Lines(rc, s, &s.Photos[1])
	if len(left) != 1 || left[0].Route != s.Routes[0] || math.Abs(left[0].Segs[0].P0.X-0.9) > 1e-9 {
		t.Fatalf("photo de gauche : %+v", left)
	}
	if len(right) != 3 || right[0].Route != s.Routes[0] || math.Abs(right[0].Segs[0].P0.X-0.1) > 1e-9 || right[2].Route != s.Routes[2] {
		t.Fatalf("photo de droite : %d tracés", len(right))
	}
	der := right[1]
	if der.Route != s.Routes[1] || der.Ref != s.Routes[0] || der.Common == nil || der.Common.Segs[0].P0 != right[0].Segs[0].P0 {
		t.Errorf("départ commun à droite : route %p ref %p common %+v", der.Route, der.Ref, der.Common)
	}
}

func TestPDFDataLinesOnSeveralPhotos(t *testing.T) {
	rc, _ := topoWith(t, linesSector, "title: T\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	nums := func(i int) string {
		var out []string
		for _, l := range d.Sectors[0].Photos[i].Lines {
			out = append(out, l.Num)
		}
		return strings.Join(out, ",")
	}
	if g, dr := nums(0), nums(1); g != "1" || dr != "1,2,3" {
		t.Errorf("tracés : gauche %q, droite %q", g, dr)
	}
}

func TestSiteLinesOnSeveralPhotos(t *testing.T) {
	rc, out := topoWith(t, linesSector, "title: T\n")
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if n := strings.Count(html, `<a class="badge" href="#voie-1"`); n != 2 {
		t.Errorf("%d pastilles de la voie 1 (une par photo attendue)", n)
	}
	// nom le long du tracé sur chaque photo : identifiants distincts
	for _, id := range []string{`id="name-g-voie-1"`, `id="name-d-voie-1"`} {
		if strings.Count(html, id) != 1 {
			t.Errorf("chemin du nom %s : %d", id, strings.Count(html, id))
		}
	}
	if !strings.Contains(html, `class="route has-line" id="voie-3"`) {
		t.Error("voie 3 (tracée à droite seulement) sans has-line")
	}
}
