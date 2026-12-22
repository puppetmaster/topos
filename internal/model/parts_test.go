package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secParts : une vue d'ensemble et deux sous-secteurs (« Est » a deux photos). La voie 1 est
// tracée sur la vue d'ensemble seulement, la 2 à l'ouest, la 3 sans tracé, la 4 dans les deux
// zones, la 5 sans tracé, la 6 sur la seconde photo de l'est.
const secParts = `name: Large
photos:
  - { id: tout, file: ../images/c.jpg }
  - { id: o, file: ../images/c.jpg, part: Ouest }
  - { id: e1, file: ../images/c.jpg, part: Est }
  - { id: e2, file: ../images/c.jpg, part: Est }
routes:
  - { num: "1", name: Un, grade: 5a, line: { photo: tout, points: [[0.1, 0.9], [0.1, 0.1]] } }
  - { num: "2", name: Deux, grade: 5b, line: { photo: o, points: [[0.2, 0.9], [0.2, 0.1]] } }
  - { num: "3", name: Trois, grade: 5c }
  - num: "4"
    name: Quatre
    grade: 6a
    line: { photo: e1, points: [[0.1, 0.9], [0.1, 0.1]] }
    lines: [{ photo: o, points: [[0.9, 0.9], [0.9, 0.1]] }]
  - { num: "5", name: Cinq, grade: 6b }
  - { num: "6", name: Six, grade: 6c, line: { photo: e2, points: [[0.5, 0.9], [0.5, 0.1]] } }
`

func partNums(p Part) string {
	var out []string
	for _, r := range p.Routes {
		out = append(out, r.Num)
	}
	return strings.Join(out, ",")
}

func TestParts(t *testing.T) {
	topo, _ := gvTopo(t, secParts)
	s := topo.Sites[0].Sectors[0]
	if !s.HasParts() {
		t.Fatal("HasParts")
	}
	ov, parts := s.Parts()
	if len(ov) != 1 || ov[0].ID != "tout" || len(parts) != 2 {
		t.Fatalf("vue d'ensemble %v, %d sous-secteurs", ov, len(parts))
	}
	if parts[0].Name != "Ouest" || len(parts[0].Photos) != 1 || parts[1].Name != "Est" || len(parts[1].Photos) != 2 {
		t.Errorf("sous-secteurs : %+v", parts)
	}
	// 1 (vue d'ensemble seule) en tête : premier sous-secteur ; 3 suit 2 ; 4 dans les deux ; 5 suit 4 (le dernier)
	if got := partNums(parts[0]); got != "1,2,3,4" {
		t.Errorf("Ouest : %s", got)
	}
	if got := partNums(parts[1]); got != "4,5,6" {
		t.Errorf("Est : %s", got)
	}
	if out := issues(topo); strings.Contains(out, "erreur") {
		t.Errorf("secteur valide signalé :\n%s", out)
	}
	if s.FormatNeeded() != FormatBorders {
		t.Errorf("format demandé : %d", s.FormatNeeded())
	}
	// renumérotation : l'appartenance suit les tracés, pas les numéros
	s.Routes[1].Num = "20"
	if _, p := s.Parts(); partNums(p[0]) != "1,20,3,4" {
		t.Errorf("après renumérotation : %s", partNums(p[0]))
	}
}

func TestPartsNone(t *testing.T) {
	topo, _ := gvTopo(t, secLines)
	s := topo.Sites[0].Sectors[0]
	if ov, parts := s.Parts(); s.HasParts() || parts != nil || len(ov) != 2 {
		t.Errorf("secteur sans sous-secteur : %v %v", ov, parts)
	}
}

func TestPartCheck(t *testing.T) {
	bad := strings.Replace(secParts, "part: Ouest", "part: \" Ouest\"", 1)
	topo, _ := gvTopo(t, bad)
	if out := issues(topo); !strings.Contains(out, `photo "o" : part : espaces en trop`) {
		t.Errorf("nom mal formé non signalé :\n%s", out)
	}
	long := strings.Replace(secParts, "part: Ouest", "part: "+strings.Repeat("x", MaxPartLen+1), 1)
	topo, _ = gvTopo(t, long)
	if out := issues(topo); !strings.Contains(out, "60 caractères au plus") {
		t.Errorf("nom trop long non signalé :\n%s", out)
	}
}

func TestPartSave(t *testing.T) {
	_, dir := gvTopo(t, secParts)
	p := filepath.Join(dir, "sites", "a", "sectors", "01-x.yaml")
	e := edit(t, p)
	name, none := "  Centre ", ""
	e.Photos = []PhotoEdit{{ID: "tout", Part: &name}, {ID: "o", Part: &none}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Photos[0].Part != "Centre" || s.Photos[1].Part != "" || s.Photos[2].Part != "Est" {
		t.Errorf("parts : %q %q %q", s.Photos[0].Part, s.Photos[1].Part, s.Photos[2].Part)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "Ouest") {
		t.Errorf("clé part non retirée :\n%s", b)
	}
	bad := "a\nb"
	e = edit(t, p)
	e.Photos = []PhotoEdit{{ID: "tout", Part: &bad}}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("nom sur deux lignes accepté")
	}
}

// Les cadres des sous-secteurs sur la vue d'ensemble : les zooms d'une zone fondus en un cadre,
// deux cadres voisins qui se recouvrent un peu recoupés au milieu de la bande commune.
func TestPartZones(t *testing.T) {
	s := &Sector{Photos: []Photo{
		{ID: "tout"},
		{ID: "o", Part: "Ouest", Zoom: &Zoom{Of: "tout", Rect: [4]float64{0, 0, 0.4, 1}}},
		{ID: "e1", Part: "Est", Zoom: &Zoom{Of: "tout", Rect: [4]float64{0.36, 0, 0.3, 1}}},
		{ID: "e2", Part: "Est", Zoom: &Zoom{Of: "tout", Rect: [4]float64{0.6, 0.2, 0.4, 0.5}}},
		{ID: "x", Part: "Ailleurs", Zoom: &Zoom{Of: "autre", Rect: [4]float64{0, 0, 1, 1}}},
		{ID: "n", Part: "Sans zoom"},
	}}
	got := s.PartZones("tout")
	want := []PartZone{{"Ouest", [4]float64{0, 0, 0.38, 1}}, {"Est", [4]float64{0.38, 0, 0.62, 1}}}
	if len(got) != len(want) {
		t.Fatalf("zones %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i].Part != want[i].Part {
			t.Errorf("zone %d : %q, attendu %q", i, got[i].Part, want[i].Part)
		}
		for k := range 4 {
			if d := got[i].Rect[k] - want[i].Rect[k]; d > 1e-9 || d < -1e-9 {
				t.Errorf("zone %s : cadre %v, attendu %v", want[i].Part, got[i].Rect, want[i].Rect)
				break
			}
		}
	}
	if z := s.PartZones("o"); z != nil {
		t.Errorf("zones d'une photo sans zoom : %v", z)
	}
	// recouvrement large : chaque cadre garde sa place
	s.Photos[2].Zoom.Rect = [4]float64{0.1, 0, 0.5, 1}
	s.Photos[3].Zoom = nil
	if z := s.PartZones("tout"); z[0].Rect[2] != 0.4 || z[1].Rect[0] != 0.1 {
		t.Errorf("recouvrement large recoupé : %v", z)
	}
}

func TestEffOverlayOverview(t *testing.T) {
	s := &Sector{Photos: []Photo{
		{ID: "all"},
		{ID: "z1", Part: "Gauche", Zoom: &Zoom{Of: "all", Rect: [4]float64{0, 0, 0.5, 1}}},
		{ID: "seule"},
	}}
	for _, c := range []struct {
		i    int
		set  string
		want string
	}{
		{0, "", OverlayLines},    // vue d'ensemble avec cadres : tracés seuls
		{0, "full", OverlayFull}, // choisi : gardé
		{1, "", OverlayFull},     // vue zoomée
		{2, "", OverlayFull},     // photo sans cadre
		{2, "none", OverlayNone},
	} {
		s.Photos[c.i].Overlay = c.set
		if got := s.EffOverlay(&s.Photos[c.i]); got != c.want {
			t.Errorf("photo %s, overlay %q : %q, attendu %q", s.Photos[c.i].ID, c.set, got, c.want)
		}
		s.Photos[c.i].Overlay = ""
	}
}
