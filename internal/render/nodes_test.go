package render_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

func nodesSector(nodes string) string {
	return `name: A
photos:
  - { id: p, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Un
    grade: 6a
    line: { points: [[0.1, 0.9], [0.3, 0.6], [0.5, 0.5], [0.4, 0.1]]` + nodes + ` }
`
}

const cornerNodes = `, nodes: [{at: 1, type: corner}, {at: 2, type: corner, in: [-0.05, 0.02], out: [0.1, -0.1]}]`

func TestLayoutUsesNodes(t *testing.T) {
	pts := [][2]float64{{0.1, 0.9}, {0.3, 0.6}, {0.5, 0.5}, {0.4, 0.1}}
	tests := []struct {
		name  string
		nodes []model.Node
		check func(t *testing.T, base, got []geom.Bezier)
	}{
		{"sans nœud : identique", nil, func(t *testing.T, base, got []geom.Bezier) {
			for i := range base {
				if base[i] != got[i] {
					t.Errorf("segment %d diffère", i)
				}
			}
		}},
		{"corner sans poignée", []model.Node{{At: 1, Type: "corner"}}, func(t *testing.T, base, got []geom.Bezier) {
			if got[0].C2 != got[0].P1 || got[1].C1 != got[1].P0 {
				t.Errorf("contrôles non confondus avec le nœud : %+v %+v", got[0], got[1])
			}
			if got[2] != base[2] {
				t.Error("segment non adjacent modifié")
			}
		}},
		{"poignées relatives", []model.Node{{At: 2, Type: "smooth", In: &[2]float64{-0.05, 0.02}, Out: &[2]float64{0.1, -0.1}}}, func(t *testing.T, base, got []geom.Bezier) {
			if got[2].C1 != (geom.Point{X: 0.6, Y: 0.4}) || got[1].C2 != (geom.Point{X: 0.45, Y: 0.52}) {
				t.Errorf("poignées : %+v %+v", got[1].C2, got[2].C1)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := render.Layout([]render.LineInput{{Points: pts}}, 1.5, render.Scales{})[0].Segs
			got := render.Layout([]render.LineInput{{Points: pts, Nodes: tt.nodes}}, 1.5, render.Scales{})[0].Segs
			tt.check(t, base, got)
		})
	}
}

func TestSiteRendersNodes(t *testing.T) {
	render1 := func(nodes string) string {
		rc, out := topoWith(t, nodesSector(nodes), "title: T\nlang: fr\n")
		if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	path := func(html string) []string {
		m := regexp.MustCompile(`d="(M[^"]+)"`).FindStringSubmatch(html)
		if m == nil {
			t.Fatal("tracé introuvable")
		}
		return strings.Fields(strings.NewReplacer("C", "", "M", "").Replace(m[1]))
	}
	base, withNodes := path(render1("")), path(render1(cornerNodes))
	// M x y puis par segment : c1 (2) c2 (2) p1 (2)
	if len(base) != 2+3*6 || len(withNodes) != len(base) {
		t.Fatalf("longueurs %d %d", len(base), len(withNodes))
	}
	seg := func(p []string, k int) []string { return p[2+6*k : 2+6*k+6] }
	// corner sans poignée en 1 : c2 du segment 0 == p1 ; c1 du segment 1 == p1 du segment 0
	if s := seg(withNodes, 0); s[2] != s[4] || s[3] != s[5] {
		t.Errorf("segment 0 : %v", s)
	}
	if s0, s1 := seg(withNodes, 0), seg(withNodes, 1); s1[0] != s0[4] || s1[1] != s0[5] {
		t.Errorf("segment 1 : c1 %v != p %v", s1[:2], s0[4:])
	}
	if strings.Join(seg(withNodes, 0), " ") == strings.Join(seg(base, 0), " ") {
		t.Error("le site ignore les nœuds")
	}
	// poignée out du nœud 2 : photo 80x60, viewBox : on vérifie seulement que c1 du segment 2 a changé
	if strings.Join(seg(withNodes, 2)[:2], " ") == strings.Join(seg(base, 2)[:2], " ") {
		t.Error("poignée out du nœud 2 ignorée")
	}
}

func TestPDFDataUsesNodes(t *testing.T) {
	get := func(nodes string) [][6]float64 {
		rc, _ := topoWith(t, nodesSector(nodes), "title: T\nlang: fr\n")
		d, err := pdf.BuildData(rc)
		if err != nil {
			t.Fatal(err)
		}
		return d.Sectors[0].Photos[0].Lines[0].Segs
	}
	base, got := get(""), get(cornerNodes)
	if len(got) != 3 || len(base) != 3 {
		t.Fatalf("segments %d %d", len(got), len(base))
	}
	// segs = c1 c2 p1 par segment (coordonnées normalisées)
	if got[0][2] != got[0][4] || got[0][3] != got[0][5] {
		t.Errorf("segment 0 : c2 %v != p1 %v", got[0][2:4], got[0][4:])
	}
	if got[1][0] != got[0][4] || got[1][1] != got[0][5] {
		t.Errorf("segment 1 : c1 %v", got[1][:2])
	}
	if got[2] == base[2] {
		t.Errorf("segment 2 inchangé : %v", got[2])
	}
	if base[0][4] != got[0][4] || base[2][4] != got[2][4] {
		t.Error("les points de passage ont changé")
	}
}
