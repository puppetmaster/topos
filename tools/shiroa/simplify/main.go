// Commande simplify : outil de l'import shiroa (tools/shiroa/svg2topo.py).
//
// Lit sur l'entrée standard un JSON {w, h, tol, routes: [{id, points, nodes, must}]}
// (points normalisés 0..1 ; nœuds {at, in, out} à poignées explicites, coordonnées
// relatives normalisées) et écrit sur la sortie standard, pour chaque tracé, le même
// résultat que « Simplifier… » de l'éditeur (geom.Simplify) : moins de points, nœuds
// à poignées, écart maximal mesuré en pixels de la photo (w x h).
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/puppetmaster/topos/internal/geom"
)

type inNode struct {
	At  int         `json:"at"`
	In  *[2]float64 `json:"in,omitempty"`
	Out *[2]float64 `json:"out,omitempty"`
}

type inRoute struct {
	ID     string       `json:"id"`
	Points [][2]float64 `json:"points"`
	Nodes  []inNode     `json:"nodes"`
	Must   []int        `json:"must"`
}

type input struct {
	W      float64   `json:"w"`
	H      float64   `json:"h"`
	Tol    float64   `json:"tol"`
	Routes []inRoute `json:"routes"`
}

type outNode struct {
	At   int         `json:"at"`
	Type string      `json:"type"`
	In   *[2]float64 `json:"in,omitempty"`
	Out  *[2]float64 `json:"out,omitempty"`
}

type outRoute struct {
	ID     string       `json:"id"`
	Points [][2]float64 `json:"points"`
	Nodes  []outNode    `json:"nodes"`
	Index  map[int]int  `json:"index"`
	MaxErr float64      `json:"max_err"`
}

// aligned : les deux poignées (décalages normalisés, mesurés en pixels) sont opposées à ~2° près.
func aligned(a, b geom.Point, w, h float64) bool {
	ax, ay, bx, by := a.X*w, a.Y*h, b.X*w, b.Y*h
	la, lb := math.Hypot(ax, ay), math.Hypot(bx, by)
	if la < 1e-9 || lb < 1e-9 {
		return false
	}
	cross := ax*by - ay*bx
	dot := ax*bx + ay*by
	return dot < 0 && math.Abs(cross)/(la*lb) < 0.035
}

func run(in input) []outRoute {
	var res []outRoute
	for _, r := range in.Routes {
		pts := make([]geom.Point, len(r.Points))
		for i, p := range r.Points {
			pts[i] = geom.Point{X: p[0], Y: p[1]}
		}
		var nodes []geom.Node
		for _, n := range r.Nodes {
			g := geom.Node{At: n.At, Kind: geom.KindCorner}
			if n.In != nil {
				g.In, g.HasIn = geom.Point{X: n.In[0], Y: n.In[1]}, true
			}
			if n.Out != nil {
				g.Out, g.HasOut = geom.Point{X: n.Out[0], Y: n.Out[1]}, true
			}
			if g.HasIn && g.HasOut && aligned(g.In, g.Out, in.W, in.H) {
				g.Kind = geom.KindSmooth // sinon la simplification garderait tous les nœuds « angle »
			}
			nodes = append(nodes, g)
		}
		s := geom.Simplify(pts, nodes, r.Must, in.W, in.H, in.Tol)
		o := outRoute{ID: r.ID, Index: s.Index, MaxErr: s.MaxErr, Points: make([][2]float64, len(s.Points)), Nodes: []outNode{}}
		for i, p := range s.Points {
			o.Points[i] = [2]float64{p.X, p.Y}
		}
		for _, n := range s.Nodes {
			m := outNode{At: n.At, Type: "corner"}
			switch n.Kind {
			case geom.KindSmooth:
				m.Type = "smooth"
			case geom.KindSymmetric:
				m.Type = "symmetric"
			case geom.KindCorner:
			}
			if n.HasIn {
				m.In = &[2]float64{n.In.X, n.In.Y}
			}
			if n.HasOut {
				m.Out = &[2]float64{n.Out.X, n.Out.Y}
			}
			o.Nodes = append(o.Nodes, m)
		}
		res = append(res, o)
	}
	return res
}

func main() {
	var in input
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		fmt.Fprintln(os.Stderr, "simplify :", err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(run(in)); err != nil {
		fmt.Fprintln(os.Stderr, "simplify :", err)
		os.Exit(1)
	}
}
