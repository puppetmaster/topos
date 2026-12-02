package model

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// secLines : deux photos ; la voie 1 est tracée sur les deux (jonction), la voie 2 part
// de son relais sur la photo de droite (premier point légèrement décalé), la voie 3
// n'est tracée que sur celle de droite.
const secLines = `name: Jonction
photos:
  - { id: gauche, file: ../images/c.jpg }
  - { id: droite, file: ../images/c.jpg }
routes:
  - num: "1"
    name: Bord
    pitches: [{ grade: 6a }, { grade: 6b }]
    line:
      photo: gauche
      points: [[0.9, 0.9], [0.9, 0.5], [0.9, 0.1]]
      belays: [1]
    lines:
      # même voie, vue de droite
      - photo: droite
        points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]]
        belays: [1]
  - num: "2"
    name: Variante
    pitches: [{ grade: 6a }, { grade: 7a }]
    line:
      photo: droite
      from: { route: "1", belay: 1 }
      points: [[0.101, 0.501], [0.3, 0.1]]
  - num: "3"
    name: Droite
    grade: 6c
    line: { photo: droite, points: [[0.5, 0.9], [0.5, 0.1]] }
`

func TestLinesLoadAndView(t *testing.T) {
	topo, _ := gvTopo(t, secLines)
	rs := topo.Sites[0].Sectors[0].Routes
	r1 := rs[0]
	if len(r1.Lines) != 1 || r1.Lines[0].Photo != "droite" || len(r1.AllLines()) != 2 {
		t.Fatalf("tracés de la voie 1 : %+v", r1.Lines)
	}
	if got := r1.LinePhotos(); !slices.Equal(got, []string{"gauche", "droite"}) {
		t.Errorf("photos : %v", got)
	}
	if r1.LineOn("droite") != r1.Lines[0] || r1.LineOn("gauche") != r1.Line || r1.LineOn("x") != nil {
		t.Error("LineOn")
	}
	if !r1.Drawn() || !rs[2].Drawn() || (&Route{}).Drawn() {
		t.Error("Drawn")
	}
	// vue de la photo de droite : la voie 1 y a son second tracé, partagé (pas copié)
	view := RoutesOnPhoto(rs, "droite")
	if len(view) != 3 || view[0].Line != r1.Lines[0] || view[0].Lines != nil || view[0] == r1 || view[2].Line != rs[2].Line {
		t.Fatalf("vue : %+v", view[0])
	}
	if v := RoutesOnPhoto(rs, "gauche"); v[1].Line != nil || v[2].Line != nil || v[0].Line != r1.Line {
		t.Error("vue de gauche")
	}
	// départ commun sur la photo de droite : recollé sur le relais du tracé de droite de la voie 1
	if got := rs[1].Line.Points[0]; got != [2]float64{0.1, 0.5} {
		t.Errorf("premier point non recollé : %v", got)
	}
	if out := issues(topo); strings.Contains(out, "erreur") {
		t.Errorf("secteur valide signalé :\n%s", out)
	}
}

func TestLinesCheck(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"photo inconnue", "      - photo: droite\n", "      - photo: nulle\n", `lines[nulle].photo "nulle" inconnue`},
		{"même photo que line", "      - photo: droite\n", "      - photo: gauche\n", "lines[gauche] : deux tracés sur la même photo"},
		{"sans photo", "      - photo: droite\n", "      - photo: \"\"\n", "lines : tracé sans photo"},
		{"un seul point", "        points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]]\n        belays: [1]\n", "        points: [[0.1, 0.9]]\n", "lines[droite].points doit contenir au moins 2 points"},
		// la voie 1 n'est plus tracée à droite : la voie 2 n'a plus de relais de départ sur cette photo
		{"référence sur une autre photo", "    lines:\n      # même voie, vue de droite\n      - photo: droite\n        points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]]\n        belays: [1]\n", "", `line.from : la voie "1" est sur une autre photo`},
	}
	for _, tc := range cases {
		if !strings.Contains(secLines, tc.from) {
			t.Fatalf("%s : motif absent", tc.name)
		}
		topo, _ := gvTopo(t, strings.Replace(secLines, tc.from, tc.to, 1))
		if out := issues(topo); !strings.Contains(out, tc.want) {
			t.Errorf("%s : attendu %q :\n%s", tc.name, tc.want, out)
		}
	}
}

func TestLinesSave(t *testing.T) {
	_, dir := gvTopo(t, secLines)
	p := filepath.Join(dir, "sites", "a", "sectors", "01-x.yaml")
	// sans LinesSet : les tracés des autres photos restent tels quels (commentaire compris)
	e := edit(t, p)
	e.Routes[0].Lines = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "# même voie, vue de droite") || !strings.Contains(string(b), "lines:") {
		t.Fatalf("lines touché sans LinesSet :\n%s", b)
	}
	// modifié : le nœud de la photo est réutilisé (commentaire gardé), départ commun recollé
	e = edit(t, p)
	e.Routes[0].Lines[0].Points[1] = [2]float64{0.12, 0.45}
	e.Routes[0].LinesSet = true
	e.Routes[2].Lines = []*Line{{Photo: "gauche", Points: [][2]float64{{0.95, 0.9}, {0.95, 0.2}}}}
	e.Routes[2].LinesSet = true
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "# même voie, vue de droite") {
		t.Errorf("commentaire perdu :\n%s", b)
	}
	if l := s.Routes[0].LineOn("droite"); l == nil || l.Points[1] != [2]float64{0.12, 0.45} {
		t.Errorf("tracé de droite de la voie 1 : %+v", l)
	}
	if got := s.Routes[1].Line.Points[0]; got != [2]float64{0.12, 0.45} {
		t.Errorf("départ commun non recollé sur le relais déplacé : %v", got)
	}
	if l := s.Routes[2].LineOn("gauche"); l == nil || len(l.Points) != 2 {
		t.Errorf("tracé ajouté de la voie 3 : %+v", s.Routes[2].Lines)
	}
	// liste vide : clé retirée ; deux tracés sur une photo : refusé
	e = edit(t, p)
	e.Routes[2].Lines, e.Routes[2].LinesSet = nil, true
	e.Routes[0].Lines = append(e.Routes[0].Lines, &Line{Photo: "droite", Points: [][2]float64{{0.2, 0.9}, {0.2, 0.1}}})
	e.Routes[0].LinesSet = true
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), "deux tracés") {
		t.Fatalf("doublon accepté : %v", err)
	}
	e.Routes[0].LinesSet = false
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if s, _ = LoadSector(p, nil); len(s.Routes[2].Lines) != 0 {
		t.Errorf("lines non retiré : %+v", s.Routes[2].Lines)
	}
	// photo retirée alors qu'un tracé « lines » s'y trouve : refusé
	e = edit(t, p)
	e.PhotoOrder = []string{"gauche"}
	e.Routes[1].Line, e.Routes[2].Line = nil, nil
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), `"droite"`) {
		t.Errorf("photo retirée sous un tracé lines : %v", err)
	}
}

func TestLinesDiff(t *testing.T) {
	a := &Route{Num: "1", Line: &Line{Photo: "g", Points: [][2]float64{{0, 0}, {1, 1}}}}
	b := *a
	b.Lines = []*Line{{Photo: "d", Points: [][2]float64{{0, 0}, {1, 1}}}}
	if got := routeChanges(a, &b); !slices.Contains(got, "tracé ajouté (photo d)") || len(got) != 1 {
		t.Errorf("ajout : %v", got)
	}
	c := b
	c.Lines = []*Line{{Photo: "d", Points: [][2]float64{{0, 0}, {0.5, 1}}}}
	if got := routeChanges(&b, &c); !slices.Equal(got, []string{"tracé (photo d)"}) {
		t.Errorf("modification : %v", got)
	}
	if got := routeChanges(&c, a); !slices.Equal(got, []string{"tracé retiré (photo d)"}) {
		t.Errorf("retrait : %v", got)
	}
}

func TestPhotoLayoutCheck(t *testing.T) {
	sec := strings.Replace(secLines, "name: Jonction\n", "name: Jonction\npdf_photos: mosaic\n", 1)
	sec = strings.Replace(sec, "  - { id: droite, file: ../images/c.jpg }", "  - { id: droite, file: ../images/c.jpg, pdf_side: top }", 1)
	topo, _ := gvTopo(t, sec)
	out := issues(topo)
	for _, want := range []string{`pdf_photos "mosaic" inconnu`, `photo "droite" : pdf_side "top" inconnu`} {
		if !strings.Contains(out, want) {
			t.Errorf("attendu %q :\n%s", want, out)
		}
	}
	ok, _ := gvTopo(t, strings.Replace(secLines, "name: Jonction\n", "name: Jonction\npdf_photos: each\n", 1))
	if out := issues(ok); strings.Contains(out, "pdf_photos") {
		t.Errorf("each signalé :\n%s", out)
	}
}
