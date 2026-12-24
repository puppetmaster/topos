package model

import (
	"os"
	"strings"
	"testing"
)

// secJoin : la voie 6 (relais au point 3) ; 6b part à côté et la rejoint en son point 2 (pas
// un relais), son dernier point légèrement décalé ; 6c la rejoint au relais 1 (point 3) ; 6d
// rejoint son sommet.
const secJoin = `name: Rejoindre
photos:
  - { id: main, file: ../images/c.jpg }
routes:
  - num: "6"
    name: Reference
    grade: 6a
    line:
      photo: main
      points: [[0.30, 0.9], [0.30, 0.7], [0.31, 0.5], [0.30, 0.3], [0.30, 0.1]]
      belays: [3]
      top: chaine
  - num: "6b"
    name: Depart variant
    grade: 6b
    line:
      photo: main
      points: [[0.45, 0.9], [0.42, 0.7], [0.311, 0.501]]
      join: { route: "6", point: 2 }
  - num: "6c"
    name: Au relais
    grade: 6c
    line:
      photo: main
      points: [[0.15, 0.9], [0.30, 0.3]]
      join: { route: "6", belay: 1 }
  - num: "6d"
    name: Au sommet
    grade: 6c
    line:
      photo: main
      points: [[0.5, 0.5], [0.30, 0.1]]
      join: { route: "6", point: 4 }
`

func TestJoinEffectiveLine(t *testing.T) {
	topo, _ := gvTopo(t, secJoin)
	rs := topo.Sites[0].Sectors[0].Routes
	// dernier point recollé sur le point de jonction
	if got := rs[1].Line.Points[2]; got != [2]float64{0.31, 0.5} {
		t.Errorf("dernier point non recollé : %v", got)
	}
	l, err := EffectiveLine(rs, rs[1])
	if err != nil {
		t.Fatal(err)
	}
	// tracé propre, puis la suite de la voie 6 après son point 2 ; ses relais et son sommet
	if len(l.Points) != 5 || l.Points[0] != [2]float64{0.45, 0.9} || l.Points[3] != [2]float64{0.30, 0.3} || l.Points[4] != [2]float64{0.30, 0.1} {
		t.Errorf("points effectifs : %v", l.Points)
	}
	if ends := l.PitchEnds(); len(ends) != 2 || ends[0] != 3 || ends[1] != 4 || l.Top != "chaine" {
		t.Errorf("relais effectifs : %v, sommet %q", ends, l.Top)
	}
	if n := ExpectedPitches(rs, rs[1]); n != 2 {
		t.Errorf("longueurs attendues = %d", n)
	}
	// au relais : la jonction est un relais intermédiaire de la variante
	l, err = EffectiveLine(rs, rs[2])
	if err != nil {
		t.Fatal(err)
	}
	if ends := l.PitchEnds(); len(l.Points) != 3 || len(ends) != 2 || ends[0] != 1 {
		t.Errorf("au relais : %v, relais %v", l.Points, ends)
	}
	// au sommet : rien après, le sommet est celui de la voie 6
	l, err = EffectiveLine(rs, rs[3])
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Points) != 2 || len(l.PitchEnds()) != 1 || l.Top != "chaine" {
		t.Errorf("au sommet : %v %q", l.Points, l.Top)
	}
	if ref, idx, pos, ok := JoinAt(rs, rs[1]); !ok || ref != rs[0] || idx != 2 || pos != [2]float64{0.31, 0.5} {
		t.Errorf("JoinAt : %v %d %v %v", ref, idx, pos, ok)
	}
	// join demande le format 7 : check le signale, l'éditeur l'écrit à l'enregistrement
	if n := topo.Sites[0].Sectors[0].FormatNeeded(); n != FormatJoin {
		t.Errorf("format demandé : %d", n)
	}
	if out := issues(topo); out != formatJoinWarning {
		t.Errorf("contrôle :\n%s", out)
	}
}

const formatJoinWarning = "avertissement: topo.yaml: les arrivées communes (join) demandent « format: 7 » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)"

// Une arrivée commune et un départ commun dans la même voie ; la référence d'un départ
// commun qui rejoint elle-même une autre voie.
func TestJoinWithFrom(t *testing.T) {
	sec := secJoin + `  - num: "6e"
    name: Boucle
    grade: 7a
    line:
      photo: main
      from: { route: "6", point: 1 }
      points: [[0.30, 0.7], [0.2, 0.5], [0.30, 0.3]]
      join: { route: "6", point: 3 }
  - num: "6f"
    name: Depuis la variante
    grade: 7a
    line:
      photo: main
      from: { route: "6b", point: 1 }
      points: [[0.42, 0.7], [0.6, 0.2]]
`
	topo, _ := gvTopo(t, sec)
	rs := topo.Sites[0].Sectors[0].Routes
	l, err := EffectiveLine(rs, rs[4])
	if err != nil {
		t.Fatal(err)
	}
	// pied de 6, point 1, tracé propre, jonction au point 3 (relais 1), sommet de 6
	if len(l.Points) != 5 || l.Points[0] != [2]float64{0.30, 0.9} || l.Points[2] != [2]float64{0.2, 0.5} || l.Points[4] != [2]float64{0.30, 0.1} {
		t.Errorf("boucle : %v", l.Points)
	}
	if ends := l.PitchEnds(); len(ends) != 2 || ends[0] != 3 {
		t.Errorf("boucle, relais : %v", ends)
	}
	// 6f part du point 1 de 6b : son indice ne dépend pas de la suite ajoutée à 6b
	l, err = EffectiveLine(rs, rs[5])
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Points) != 3 || l.Points[1] != [2]float64{0.42, 0.7} {
		t.Errorf("depuis la variante : %v", l.Points)
	}
	if out := issues(topo); out != formatJoinWarning {
		t.Errorf("contrôle :\n%s", out)
	}
}

func TestJoinCheckErrors(t *testing.T) {
	for _, c := range []struct{ join, want string }{
		{`{ route: "9", point: 1 }`, `join : la voie "9" n'existe pas`},
		{`{ route: "6", point: 7 }`, `join : la voie "6" n'a pas de point 7`},
		{`{ route: "6b", point: 1 }`, `join : la voie "6b" se rejoint elle-même`},
		{`{ route: "6", belay: 3 }`, `join : la voie "6" n'a pas de relais 3`},
	} {
		sec := strings.Replace(secJoin, `join: { route: "6", point: 2 }`, "join: "+c.join, 1)
		topo, _ := gvTopo(t, sec)
		if out := issues(topo); !strings.Contains(out, c.want) {
			t.Errorf("%s : attendu %q :\n%s", c.join, c.want, out)
		}
	}
	// cycle : 6 rejoint 6b, qui rejoint 6
	sec := strings.Replace(secJoin, "      top: chaine\n", "      top: chaine\n      join: { route: \"6b\", point: 1 }\n", 1)
	topo, _ := gvTopo(t, sec)
	if out := issues(topo); !strings.Contains(out, "circulaire") {
		t.Errorf("cycle :\n%s", out)
	}
}

func TestJoinSave(t *testing.T) {
	topo, dir := gvTopo(t, secJoin)
	sec := topo.Sites[0].Sectors[0]
	var edit SectorEdit
	edit.Name = sec.Name
	for i, r := range sec.Routes {
		l := *r.Line
		edit.Routes = append(edit.Routes, RouteEdit{Orig: i, Route: Route{Num: r.Num, Name: r.Name, Grade: r.Grade, Line: &l}})
	}
	edit.Routes[1].Line.Join = &From{Route: "6", Point: 3}
	edit.Routes[2].Line.Join = nil
	if _, err := SaveSector(sec.Path, edit, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(sec.Path)
	if !strings.Contains(string(b), `join: {route: "6", point: 3}`) || strings.Count(string(b), "join:") != 2 {
		t.Errorf("join mal écrit :\n%s", b)
	}
	topo2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := topo2.Sites[0].Sectors[0].Routes[1]
	// rechargé, et le dernier point recollé sur le nouveau point de jonction (relais de 6)
	if f := r.Line.Join; f == nil || f.Point != 3 || r.Line.Points[2] != [2]float64{0.30, 0.3} {
		t.Errorf("rechargement : %+v %v", f, r.Line.Points)
	}
}
