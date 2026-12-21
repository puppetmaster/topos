package model

import (
	"os"
	"strings"
	"testing"
)

// secFrom : la voie 2 part du relais 1 de la voie 1 (grande voie à 3 longueurs) et
// a ses propres longueurs ; son premier point est légèrement décalé du relais.
const secFrom = `name: Communes
photos:
  - { id: main, file: ../images/c.jpg }
routes:
  - num: "1"
    name: Reference
    pitches: [{ grade: 6a }, { grade: 6b }, { grade: 6c }]
    line:
      photo: main
      points: [[0.30, 0.9], [0.30, 0.6], [0.30, 0.4], [0.30, 0.1]]
      belays: [1, 2]
  - num: "2"
    name: Derivee
    pitches: [{ grade: 6a }, { grade: 7a }, { grade: 7b }]
    line:
      photo: main
      from: { route: "1", belay: 1 }
      points: [[0.301, 0.601], [0.45, 0.3], [0.5, 0.1]]
      belays: [1]
  - num: "3"
    name: Seconde profondeur
    pitches: [{ grade: 6a }, { grade: 7a }, { grade: 7b }, { grade: 7c }]
    line:
      photo: main
      from: { route: 2, belay: 2 }
      points: [[0.45, 0.3], [0.6, 0.2], [0.7, 0.1]]
      belays: [1]
`

func TestFromEffectiveLine(t *testing.T) {
	topo, _ := gvTopo(t, secFrom)
	rs := topo.Sites[0].Sectors[0].Routes
	// 2 (point 0 recollé sur le relais 1 de la voie 1) : pied de 1 jusqu'au relais, puis tracé propre
	if got := rs[1].Line.Points[0]; got != [2]float64{0.30, 0.6} {
		t.Errorf("premier point non recollé sur le relais : %v", got)
	}
	l, err := EffectiveLine(rs, rs[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Points) != 4 || l.Points[0] != [2]float64{0.30, 0.9} || l.Points[1] != [2]float64{0.30, 0.6} || l.Points[3] != [2]float64{0.5, 0.1} {
		t.Errorf("points effectifs : %v", l.Points)
	}
	if ends := l.PitchEnds(); len(ends) != 3 || ends[0] != 1 || ends[1] != 2 || ends[2] != 3 {
		t.Errorf("relais effectifs : %v", ends)
	}
	if n := ExpectedPitches(rs, rs[1]); n != 3 {
		t.Errorf("longueurs attendues = %d", n)
	}
	// une référence qui a elle-même un départ commun (num écrit sans guillemets : accepté)
	if rs[2].Line.From.Route != "2" {
		t.Errorf("route de from : %q", rs[2].Line.From.Route)
	}
	l3, err := EffectiveLine(rs, rs[2])
	if err != nil {
		t.Fatal(err)
	}
	if len(l3.Points) != 5 || l3.Points[0] != [2]float64{0.30, 0.9} || l3.Points[2] != [2]float64{0.45, 0.3} || l3.Points[4] != [2]float64{0.7, 0.1} {
		t.Errorf("points effectifs de la voie 3 : %v", l3.Points)
	}
	if n := ExpectedPitches(rs, rs[2]); n != 4 {
		t.Errorf("longueurs attendues voie 3 = %d", n)
	}
	// sans départ commun : le tracé lui-même
	if l1, _ := EffectiveLine(rs, rs[0]); l1 != rs[0].Line {
		t.Error("voie sans départ commun : tracé propre attendu")
	}
	if out := issues(topo); strings.Contains(out, "line.from") || strings.Contains(out, "longueur(s)") {
		t.Errorf("rien à signaler :\n%s", out)
	}
}

func TestCheckFromErrors(t *testing.T) {
	for name, tc := range map[string]struct{ from, want string }{
		"inexistante": {`{ route: "9", belay: 1 }`, `la voie "9" n'existe pas`},
		"relais":      {`{ route: "1", belay: 3 }`, `n'a pas de relais 3`},
		"relais zéro": {`{ route: "1", belay: 0 }`, `n'a pas de relais 0`},
		"soi-même":    {`{ route: "2", belay: 1 }`, `part d'elle-même`},
		"cycle":       {`{ route: "3", belay: 1 }`, `circulaire`},
	} {
		sec := strings.Replace(secFrom, `{ route: "1", belay: 1 }`, tc.from, 1)
		topo, _ := gvTopo(t, sec)
		out := issues(topo)
		if !strings.Contains(out, "line.from") || !strings.Contains(out, tc.want) {
			t.Errorf("%s : attendu %q :\n%s", name, tc.want, out)
		}
		for _, is := range topo.Check() {
			if strings.Contains(is.Msg, "line.from") && is.Warning {
				t.Errorf("%s : doit être une erreur", name)
			}
		}
	}
	// autre photo
	sec := strings.Replace(secFrom, "photos:\n  - { id: main, file: ../images/c.jpg }", "photos:\n  - { id: main, file: ../images/c.jpg }\n  - { id: autre, file: ../images/c.jpg }", 1)
	sec = strings.Replace(sec, "    line:\n      photo: main\n      from: { route: \"1\"", "    line:\n      photo: autre\n      from: { route: \"1\"", 1)
	topo, _ := gvTopo(t, sec)
	if out := issues(topo); !strings.Contains(out, "autre photo") {
		t.Errorf("autre photo non signalée :\n%s", out)
	}
}

func TestCheckFromCommonGradesAndCount(t *testing.T) {
	// cotation de L1 différente de celle de la référence : avertissement
	sec := strings.Replace(secFrom, "pitches: [{ grade: 6a }, { grade: 7a }, { grade: 7b }]\n    line:\n      photo: main\n      from: { route: \"1\"", "pitches: [{ grade: 6b+ }, { grade: 7a }, { grade: 7b }]\n    line:\n      photo: main\n      from: { route: \"1\"", 1)
	topo, _ := gvTopo(t, sec)
	out := issues(topo)
	if !strings.Contains(out, "longueur L1 commune avec la voie 1") {
		t.Errorf("cotation commune différente non signalée :\n%s", out)
	}
	for _, is := range topo.Check() {
		if strings.Contains(is.Msg, "commune") && !is.Warning {
			t.Error("avertissement attendu, pas une erreur")
		}
	}
	// une longueur de trop : « 3 longueurs pour 2 relais »
	sec = strings.Replace(secFrom, "pitches: [{ grade: 6a }, { grade: 7a }, { grade: 7b }]\n    line:\n      photo: main\n      from: { route: \"1\"", "pitches: [{ grade: 6a }, { grade: 7a }, { grade: 7b }, { grade: 7a }]\n    line:\n      photo: main\n      from: { route: \"1\"", 1)
	topo, _ = gvTopo(t, sec)
	if out := issues(topo); !strings.Contains(out, "4 longueur(s) pour 3 relais") {
		t.Errorf("nombre de longueurs non contrôlé :\n%s", out)
	}
}

func TestFromSaveRoundTrip(t *testing.T) {
	topo, dir := gvTopo(t, secFrom)
	sec := topo.Sites[0].Sectors[0]
	var edit SectorEdit
	edit.Name = sec.Name
	for i, r := range sec.Routes {
		l := *r.Line
		l.Points = append([][2]float64{}, l.Points...)
		edit.Routes = append(edit.Routes, RouteEdit{Orig: i, Route: Route{Num: r.Num, Name: r.Name, Line: &l}})
	}
	// la voie 2 : premier point décalé, retiré puis remis : recollé à l'enregistrement
	edit.Routes[1].Line.Points[0] = [2]float64{0.31, 0.62}
	if _, err := SaveSector(sec.Path, edit, 0); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(sec.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `from: {route: "1", belay: 1}`) && !strings.Contains(string(b), `from: { route: "1", belay: 1 }`) {
		t.Errorf("from non conservé :\n%s", b)
	}
	topo2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	r2 := topo2.Sites[0].Sectors[0].Routes[1]
	if r2.Line.From == nil || r2.Line.From.Route != "1" || r2.Line.From.Belay != 1 || r2.Line.Points[0] != [2]float64{0.30, 0.6} {
		t.Errorf("rechargement : %+v %v", r2.Line.From, r2.Line.Points[0])
	}
	// détacher : la clé disparaît, le tracé propre reste
	edit.Routes[1].Line.From = nil
	if _, err := SaveSector(sec.Path, edit, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(sec.Path)
	if strings.Count(string(b), "from:") != 1 { // reste celle de la voie 3
		t.Errorf("from de la voie 2 non retiré :\n%s", b)
	}
	// voie neuve : écrite avec ses guillemets
	edit.Routes = append(edit.Routes, RouteEdit{Orig: -1, Route: Route{Num: "4", Name: "N", Line: &Line{Photo: "main", From: &From{Route: "1", Belay: 2}, Points: [][2]float64{{0.3, 0.4}, {0.4, 0.1}}}}})
	if _, err := SaveSector(sec.Path, edit, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(sec.Path)
	if !strings.Contains(string(b), `route: "1", belay: 2`) {
		t.Errorf("from d'une voie neuve :\n%s", b)
	}
}

func TestCheckPitchPos(t *testing.T) {
	// voie 1 : trois longueurs ; L2 placée à la main, L5 inexistante (avertissement), L3 hors de la photo (erreur)
	sec := secFrom
	i := strings.Index(sec, "      points:")
	sec = sec[:i] + "      pitch_pos: {2: [0.4, 0.3], 5: [0.1, 0.1], 3: [1.5, 0.2]}\n" + sec[i:]
	topo, _ := gvTopo(t, sec)
	out := issues(topo)
	if !strings.Contains(out, "pas de longueur L5") || !strings.Contains(out, "position de L3 hors [0,1]") || strings.Contains(out, "L2") {
		t.Errorf("contrôle de pitch_pos :\n%s", out)
	}
	if got := topo.Sites[0].Sectors[0].Routes[0].Line.PitchPos[2]; got != [2]float64{0.4, 0.3} {
		t.Errorf("lecture : %v", got)
	}
}

// secFromPoint : la variante 1b part du point 2 de la voie 1, qui n'est pas un relais (relais 1 au point 3).
const secFromPoint = `name: Variante
photos:
  - { id: main, file: ../images/c.jpg }
routes:
  - num: "1"
    name: Reference
    pitches: [{ grade: 6a }, { grade: 6b }]
    line:
      photo: main
      points: [[0.30, 0.9], [0.30, 0.7], [0.30, 0.5], [0.30, 0.3], [0.30, 0.1]]
      belays: [3]
  - num: "1b"
    name: Variante
    grade: 6c
    line:
      photo: main
      from: { route: "1", point: 2 }
      points: [[0.31, 0.49], [0.45, 0.3], [0.5, 0.1]]
`

func TestFromPoint(t *testing.T) {
	topo, _ := gvTopo(t, secFromPoint)
	rs := topo.Sites[0].Sectors[0].Routes
	if got := rs[1].Line.Points[0]; got != [2]float64{0.30, 0.5} {
		t.Errorf("premier point non recollé sur le point 2 : %v", got)
	}
	l, err := EffectiveLine(rs, rs[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Points) != 5 || l.Points[1] != [2]float64{0.30, 0.7} || l.Points[2] != [2]float64{0.30, 0.5} || l.Points[3] != [2]float64{0.45, 0.3} {
		t.Errorf("points effectifs : %v", l.Points)
	}
	if len(l.Belays) != 0 {
		t.Errorf("aucun relais de la référence avant le point 2 : %v", l.Belays)
	}
	ref, idx, k, pos, ok := Junction(rs, rs[1])
	if !ok || ref != rs[0] || idx != 2 || k != 0 || pos != [2]float64{0.30, 0.5} {
		t.Errorf("Junction : %v %d %d %v %v", ref, idx, k, pos, ok)
	}
	if out := issues(topo); strings.Contains(out, "line.from") {
		t.Errorf("rien à signaler :\n%s", out)
	}
	// après le relais 1 (point 3) : la longueur L1 est commune
	topo, _ = gvTopo(t, strings.Replace(secFromPoint, "point: 2", "point: 4", 1))
	rs = topo.Sites[0].Sectors[0].Routes
	if _, _, k, _, ok := Junction(rs, rs[1]); !ok || k != 1 {
		t.Errorf("longueurs communes = %d (%v)", k, ok)
	}
	for name, tc := range map[string]struct{ from, want string }{
		"point inexistant": {`{ route: "1", point: 5 }`, `n'a pas de point 5 (points 1 à 4)`},
		"les deux":         {`{ route: "1", point: 2, belay: 1 }`, `belay ou point, pas les deux`},
	} {
		topo, _ := gvTopo(t, strings.Replace(secFromPoint, `{ route: "1", point: 2 }`, tc.from, 1))
		if out := issues(topo); !strings.Contains(out, tc.want) {
			t.Errorf("%s : attendu %q :\n%s", name, tc.want, out)
		}
	}
}

func TestFromPointSave(t *testing.T) {
	topo, dir := gvTopo(t, secFromPoint)
	sec := topo.Sites[0].Sectors[0]
	var edit SectorEdit
	edit.Name = sec.Name
	for i, r := range sec.Routes {
		l := *r.Line
		edit.Routes = append(edit.Routes, RouteEdit{Orig: i, Route: Route{Num: r.Num, Name: r.Name, Grade: r.Grade, Line: &l}})
	}
	edit.Routes[1].Line.From = &From{Route: "1", Point: 3}
	if _, err := SaveSector(sec.Path, edit, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(sec.Path)
	if !strings.Contains(string(b), `from: {route: "1", point: 3}`) {
		t.Errorf("from point non écrit :\n%s", b)
	}
	topo2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f := topo2.Sites[0].Sectors[0].Routes[1].Line.From; f == nil || f.Point != 3 || f.Belay != 0 {
		t.Errorf("rechargement : %+v", f)
	}
}

// Une voie qui part d'elle-même : le message le dit (pas « la voie n'existe pas »).
func TestFromSelfMessage(t *testing.T) {
	r := &Route{Num: "1", Line: &Line{Points: [][2]float64{{0.3, 0.9}, {0.3, 0.1}}, From: &From{Route: "1", Point: 1}}}
	_, err := EffectiveLine([]*Route{r}, r)
	if err == nil || !strings.Contains(err.Error(), "part d'elle-même") {
		t.Fatalf("erreur %v ; attendu « part d'elle-même »", err)
	}
	_, err = EffectiveLine([]*Route{r}, &Route{Num: "2", Line: &Line{Points: r.Line.Points, From: &From{Route: "9", Point: 1}}})
	if err == nil || !strings.Contains(err.Error(), "n'existe pas") {
		t.Fatalf("erreur %v ; attendu « n'existe pas »", err)
	}
}
