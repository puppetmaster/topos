package editor

import (
	"encoding/json"
	"math"
	"os/exec"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// TestPtsJS exécute testdata/pts_test.js avec node : la réindexation d'un tracé prolongé par le pied
// (web/pts.js : belays, nodes, name_at) et le choix du bout prolongé par un clic.
func TestPtsJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : prolongement par le pied non vérifié")
	}
	cmd := exec.Command(node, "testdata/pts_test.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestPtsCurveParity : la courbe refaite dans web/pts.js (recalage du nom après un ajout au pied) est celle de
// geom.SmoothNodes, qui dessine le PDF, le site et l'éditeur.
func TestPtsCurveParity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : courbe de pts.js non comparée")
	}
	const w, h = 3000.0, 2000.0
	pts := [][2]float64{{0.5, 0.9}, {0.3, 0.6}, {0.3, 0.6}, {0.6, 0.45}, {0.58, 0.4}, {0.4, 0.1}}
	pair := func(x, y float64) *[2]float64 { return &[2]float64{x, y} }
	type line struct {
		Points [][2]float64 `json:"points"`
		Nodes  []model.Node `json:"nodes"`
	}
	lines := []line{
		{Points: pts},
		{Points: pts[:2]},
		{Points: [][2]float64{{0.5, 0.5}, {0.5, 0.5}}},
		{Points: pts, Nodes: []model.Node{
			{At: 0, Type: model.NodeSmooth, Out: pair(0.05, -0.02)},
			{At: 2, Type: model.NodeCorner, In: pair(-0.03, 0.06)}, // groupe fusionné, poignée out absente
			{At: 3, Type: model.NodeSymmetric, In: pair(0, 0.05), Out: pair(0, -0.05)},
			{At: 4, Type: model.NodeSmooth},
		}},
	}
	in, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", `const P = require('./web/pts.js');
console.log(JSON.stringify(JSON.parse(require('fs').readFileSync(0, 'utf8')).map(l => P.curve(l, { W: 3000, H: 2000 }))));`)
	cmd.Stdin = strings.NewReader(string(in))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var got [][][4][2]float64
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for i, l := range lines {
		p := make([]geom.Point, len(l.Points))
		for j, q := range l.Points {
			p[j] = geom.Point{X: q[0], Y: q[1]}
		}
		want := geom.SmoothNodes(p, render.GeomNodes(l.Nodes), w/h)
		if len(got[i]) != len(want) {
			t.Fatalf("tracé %d : %d segments, attendu %d", i, len(got[i]), len(want))
		}
		for k, s := range want {
			for c, q := range []geom.Point{s.P0, s.C1, s.C2, s.P1} {
				if g := got[i][k][c]; math.Hypot(g[0]-q.X*w, g[1]-q.Y*h) > 1e-6 {
					t.Errorf("tracé %d, segment %d, point %d : %v, attendu (%v, %v)", i, k, c, g, q.X*w, q.Y*h)
				}
			}
		}
	}
}
