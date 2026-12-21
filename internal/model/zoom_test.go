package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secZoom : une vue d'ensemble et un zoom sur sa moitié droite. La voie 1 n'est tracée que sur le
// zoom, la 2 sur les deux (le tracé fait à la main l'emporte), la 3 sur la vue d'ensemble seule.
const secZoom = `name: Large
photos:
  - { id: tout, file: ../images/c.jpg }
  - { id: droite, file: ../images/c.jpg, part: Droite, zoom: { of: tout, rect: [0.5, 0, 0.5, 1] } }
routes:
  - num: "1"
    name: Un
    grade: 6a
    line:
      photo: droite
      points: [[0.2, 0.9], [0.4, 0.1]]
      label: [0.2, 0.95]
      nodes: [{at: 0, type: smooth, out: [0.1, -0.2]}]
  - num: "2"
    name: Deux
    grade: 6b
    line: { photo: tout, points: [[0.9, 0.9], [0.9, 0.2]] }
    lines: [{ photo: droite, points: [[0.8, 0.9], [0.8, 0.1]] }]
  - { num: "3", name: Trois, grade: 6c, line: { photo: tout, points: [[0.1, 0.9], [0.1, 0.1]] } }
`

func TestZoomDerived(t *testing.T) {
	topo, _ := gvTopo(t, secZoom)
	s := topo.Sites[0].Sectors[0]
	if out := issues(topo); strings.Contains(out, "erreur") {
		t.Fatalf("secteur valide signalé :\n%s", out)
	}
	view, derived := s.RoutesOn("tout")
	l := view[0].Line
	if !derived[0] || derived[1] || derived[2] || l == nil || l.Photo != "tout" {
		t.Fatalf("déduits %v, tracé %+v", derived, l)
	}
	if l.Points[0] != [2]float64{0.6, 0.9} || l.Points[1] != [2]float64{0.7, 0.1} || *l.Label != [2]float64{0.6, 0.95} {
		t.Errorf("report : %v %v", l.Points, *l.Label)
	}
	if out := *l.Nodes[0].Out; out != [2]float64{0.05, -0.2} {
		t.Errorf("poignée : %v", out)
	}
	if view[1].Line != s.Routes[1].Line {
		t.Error("le tracé fait à la main doit l'emporter")
	}
	if s.Routes[0].Line.Photo != "droite" || s.Routes[0].Line.Points[0] != [2]float64{0.2, 0.9} {
		t.Error("le tracé d'origine ne doit pas changer")
	}
	if v, d := s.RoutesOn("droite"); d != nil || v[2].Line != nil {
		t.Error("rien à déduire sur un zoom")
	}
	if s.FormatNeeded() != FormatZoom {
		t.Errorf("format : %d", s.FormatNeeded())
	}
}

func TestZoomCheck(t *testing.T) {
	cases := []struct{ from, to, want string }{
		{"of: tout,", "of: nulle,", `zoom.of "nulle" inconnue`},
		{"of: tout,", "of: droite,", "zoom.of désigne la photo elle-même"},
		{"rect: [0.5, 0, 0.5, 1]", "rect: [0.6, 0, 0.5, 1]", "zoom.rect"},
	}
	for _, tc := range cases {
		topo, _ := gvTopo(t, strings.Replace(secZoom, tc.from, tc.to, 1))
		if out := issues(topo); !strings.Contains(out, tc.want) {
			t.Errorf("attendu %q :\n%s", tc.want, out)
		}
	}
}

func TestCreateZoom(t *testing.T) {
	// vue d'ensemble seule : 1 et 2 à gauche (2 part du relais de 1), 3 à cheval sur le cadre, 4 à droite
	sec := `name: Large
photos:
  - { id: tout, file: ../images/c.jpg }
routes:
  - { num: "1", name: Un, line: { photo: tout, points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]], belays: [1] } }
  - { num: "2", name: Deux, line: { photo: tout, from: { route: "1", belay: 1 }, points: [[0.1, 0.5], [0.3, 0.1]] } }
  - { num: "3", name: Trois, line: { photo: tout, points: [[0.45, 0.9], [0.6, 0.1]] } }
  - { num: "4", name: Quatre, line: { photo: tout, points: [[0.8, 0.9], [0.8, 0.1]] }, lines: [] }
`
	topo, dir := gvTopo(t, sec)
	s := topo.Sites[0].Sectors[0]
	p := Photo{ID: "gauche", File: "../images/c.jpg", Part: "Gauche", Zoom: &Zoom{Of: "tout", Rect: [4]float64{0, 0, 0.5, 1}}}
	_, nums, err := CreateZoom(s, p, s.MTime)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(nums, ",") != "1,2" {
		t.Errorf("voies déplacées : %v", nums)
	}
	path := filepath.Join(dir, "sites", "a", "sectors", "01-x.yaml")
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "zoom: {of: tout, rect: [0, 0, 0.5, 1]}") || !strings.Contains(string(b), "part: Gauche") {
		t.Errorf("photo écrite :\n%s", b)
	}
	topo2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s2 := topo2.Sites[0].Sectors[0]
	if out := issues(topo2); strings.Contains(out, "erreur") {
		t.Fatalf("secteur invalide après création :\n%s", out)
	}
	r1 := s2.Routes[0]
	if r1.Line.Photo != "gauche" || r1.Line.Points[0] != [2]float64{0.2, 0.9} || r1.LineOn("tout") != nil {
		t.Errorf("voie 1 : %+v", r1.Line)
	}
	if l := s2.Routes[1].Line; l.Photo != "gauche" || l.From == nil || l.Points[1] != [2]float64{0.6, 0.1} {
		t.Errorf("voie 2 : %+v", l)
	}
	if s2.Routes[2].Line.Photo != "tout" || s2.Routes[3].Line.Photo != "tout" {
		t.Error("voies hors du cadre déplacées")
	}
	// la vue d'ensemble les retrouve, à la même place
	view, derived := s2.RoutesOn("tout")
	if !derived[0] || view[0].Line.Points[0] != [2]float64{0.1, 0.9} {
		t.Errorf("tracé déduit : %v %+v", derived, view[0].Line)
	}
	if _, parts := s2.Parts(); len(parts) != 1 || len(parts[0].Routes) != 4 {
		t.Errorf("sous-secteur : %+v", parts)
	}
	// une photo déjà zoom ne peut pas en recevoir un
	bad := Photo{ID: "z2", File: "../images/c.jpg", Zoom: &Zoom{Of: "gauche", Rect: [4]float64{0, 0, 0.5, 1}}}
	if _, _, err := CreateZoom(s2, bad, s2.MTime); err == nil {
		t.Error("zoom d'un zoom accepté")
	}
}

// TestZoomOrphan : retirer la vue d'ensemble enlève le zoom de ses vues zoomées, qui restent valides.
func TestZoomOrphan(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	src := "name: S\nphotos:\n  - id: g\n    file: g.jpg\n  - id: z\n    file: z.jpg\n    part: Droite\n    zoom: {of: g, rect: [0.5, 0, 0.5, 1]}\nroutes: []\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	if _, err := SaveSector(path, SectorEdit{Name: "S", PhotoOrder: []string{"z"}}, fi.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "zoom") || !strings.Contains(string(got), "part: Droite") {
		t.Errorf("après retrait :\n%s", got)
	}
}

// TestZoomRefIn : un calque de la vue d'ensemble garde sa place sur la falaise une fois recalé sur le zoom.
func TestZoomRefIn(t *testing.T) {
	of := &Photo{ID: "g", Width: 400, Height: 100}
	r := Reference{File: "ref.jpg", Width: 200, Height: 100, Transform: []float64{0.25, 0.1, 0.5, 12}}
	z := &Zoom{Of: "g", Rect: [4]float64{0.5, 0, 0.5, 1}}
	got, ok := z.RefIn(r, of)
	if !ok || got.File != "ref.jpg" || len(got.Transform) != 4 {
		t.Fatalf("RefIn : %v %+v", ok, got)
	}
	if want := []float64{-0.5, 0.1, 1, 12}; got.Transform[0] != want[0] || got.Transform[1] != want[1] || got.Transform[2] != want[2] || got.Transform[3] != want[3] {
		t.Errorf("calage %v, attendu %v", got.Transform, want)
	}
	if r.Transform[0] != 0.25 {
		t.Error("calque d'origine modifié")
	}
	if _, ok := (&Zoom{Of: "g", Rect: [4]float64{0.8, 0, 0.2, 1}}).RefIn(Reference{File: "x", Width: 200, Height: 100, Transform: []float64{0.25, 0.1, 0.5, 0}}, of); ok {
		t.Error("calque hors du cadre gardé")
	}
}

// TestAddPhotoImplicit : la photo d'un tracé, implicite quand le secteur n'en a qu'une, est écrite quand
// on en ajoute une deuxième.
func TestAddPhotoImplicit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	src := "name: S\nphotos:\n  - id: g\n    file: g.jpg\nroutes:\n  - num: \"1\"\n    name: Un\n    line:\n      points: [[0.1, 0.9], [0.1, 0.1]]\n  - num: \"2\"\n    name: Deux\n    line: {photo: g, points: [[0.2, 0.9], [0.2, 0.1]]}\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	if _, err := AddPhoto(path, Photo{ID: "z", File: "z.jpg"}, fi.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if n := strings.Count(string(got), "photo: g"); n != 2 {
		t.Errorf("%d tracés sur g, attendu 2 :\n%s", n, got)
	}
}
