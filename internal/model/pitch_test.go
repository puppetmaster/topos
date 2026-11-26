package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secGV : une grande voie cohérente (3 relais : deux intermédiaires et le sommet,
// 3 longueurs), une incohérente (2 relais, 3 longueurs), une voie simple.
const secGV = `name: Grandes
photos:
  - { id: main, file: ../images/c.jpg }
routes:
  - num: "1"
    name: Grande
    pitches:
      - { grade: 5c, length: 30, bolts: 9 }
      - grade: 6b
        length: 35
        name: Le pilier
        description: Beau **pilier**.
      - { grade: 6a+, length: 25 }
    line:
      photo: main
      points: [[0.1, 0.9], [0.1, 0.7], [0.1, 0.5], [0.1, 0.3], [0.1, 0.1]]
      belays: [{ at: 3, type: rappel }, 1]
      top: sommet
  - num: "2"
    name: Incohérente
    grade: 6a
    pitches:
      - { grade: 6a }
      - { grade: 6a }
      - { grade: 6a }
    line:
      photo: main
      points: [[0.3, 0.9], [0.3, 0.5], [0.3, 0.1]]
      belays: [1]
  - num: "3"
    name: Simple
    grade: 5a
    length: 20
    line: { photo: main, points: [[0.5, 0.9], [0.5, 0.1]] }
`

func gvTopo(t *testing.T, sector string) (*Topo, string) {
	t.Helper()
	dir := tree(t, map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/a/site.yaml":         "name: Alpha\n",
		"sites/a/sectors/01-x.yaml": sector,
		"sites/a/images/c.jpg":      "",
	})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return topo, dir
}

func TestPitchEndsAndRanges(t *testing.T) {
	topo, _ := gvTopo(t, secGV)
	r := topo.Sites[0].Sectors[0].Routes[0]
	// relais écrits dans le désordre (3 puis 1) : triés par position, sommet en dernier
	if got := r.Line.PitchEnds(); len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("PitchEnds = %v", got)
	}
	if got := r.Line.PitchRanges(); len(got) != 3 || got[0] != [2]int{0, 1} || got[1] != [2]int{1, 3} || got[2] != [2]int{3, 4} {
		t.Fatalf("PitchRanges = %v", got)
	}
	if r.NumBelays() != 3 || !r.MultiPitch() {
		t.Errorf("NumBelays = %d, MultiPitch = %v", r.NumBelays(), r.MultiPitch())
	}
	if s := topo.Sites[0].Sectors[0].Routes[2]; s.MultiPitch() || s.NumBelays() != 1 {
		t.Errorf("voie simple : %d relais", s.NumBelays())
	}
	// point de départ, dernier point et doublons ne comptent pas comme relais intermédiaires
	l := &Line{Points: make([][2]float64, 4), Belays: []Belay{{At: 0}, {At: 3}, {At: 2}, {At: 2}, {At: 9}}}
	if got := l.PitchEnds(); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Errorf("PitchEnds dégénéré = %v", got)
	}
	var none *Line
	if none.PitchEnds() != nil {
		t.Error("tracé nil : aucun relais")
	}
}

func TestPitchFieldsAndComputedValues(t *testing.T) {
	topo, _ := gvTopo(t, secGV)
	rs := topo.Sites[0].Sectors[0].Routes
	p := rs[0].Pitches
	if p[0].Bolts != 9 || p[1].Name != "Le pilier" || p[1].Description != "Beau **pilier**." {
		t.Fatalf("champs mal lus : %+v", p)
	}
	// Grade et Length vides : la valeur calculée sert à l'affichage, sans être stockée
	if rs[0].Grade != "" || rs[0].Length != 0 {
		t.Fatalf("valeurs stockées modifiées : %q %d", rs[0].Grade, rs[0].Length)
	}
	if rs[0].EffGrade() != "6b" || rs[0].EffLength() != 90 || rs[0].Parsed.Band != "6" {
		t.Errorf("calculé : %q %d %q", rs[0].EffGrade(), rs[0].EffLength(), rs[0].Parsed.Band)
	}
	// 6a+ > 6a mais < 6b ; le maximum est bien celui du rang, pas de l'ordre
	if rs[0].AutoGrade(topo.System) != "6b" {
		t.Errorf("AutoGrade = %q", rs[0].AutoGrade(topo.System))
	}
	// la valeur stockée prime
	if rs[1].EffGrade() != "6a" || rs[2].EffLength() != 20 || rs[2].EffGrade() != "5a" {
		t.Errorf("valeurs stockées : %q %d", rs[1].EffGrade(), rs[2].EffLength())
	}
}

func TestCheckPitchCountMismatch(t *testing.T) {
	topo, _ := gvTopo(t, secGV)
	out := issues(topo)
	if !strings.Contains(out, `voie "2"`) || !strings.Contains(out, "3 longueur(s) pour 2 relais") {
		t.Errorf("incohérence non signalée :\n%s", out)
	}
	if strings.Contains(out, `voie "1"`) || strings.Contains(out, `voie "3"`) {
		t.Errorf("avertissement à tort :\n%s", out)
	}
	for _, is := range topo.Check() {
		if strings.Contains(is.Msg, "longueur(s)") && !is.Warning {
			t.Error("l'incohérence doit être un avertissement, pas une erreur")
		}
	}
	// cotation illisible dans une longueur : erreur
	bad := strings.Replace(secGV, "{ grade: 5c, length: 30, bolts: 9 }", "{ grade: zz, length: 30 }", 1)
	topo, _ = gvTopo(t, bad)
	if out := issues(topo); !strings.Contains(out, `cotation de longueur illisible "zz"`) {
		t.Errorf("cotation de longueur illisible non signalée :\n%s", out)
	}
	// aucune longueur : jamais d'avertissement, même avec des relais
	none := strings.Replace(strings.Replace(secGV, "    pitches:\n      - { grade: 6a }\n      - { grade: 6a }\n      - { grade: 6a }\n", "", 1), "      - { grade: 6a+, length: 25 }\n", "      - { grade: 6a+, length: 25 }\n", 1)
	topo, _ = gvTopo(t, none)
	if out := issues(topo); strings.Contains(out, `voie "2"`) {
		t.Errorf("voie sans longueur signalée :\n%s", out)
	}
}

func TestSavePitchFields(t *testing.T) {
	topo, dir := gvTopo(t, secGV)
	file := filepath.Join(dir, "sites", "a", "sectors", "01-x.yaml")
	_ = topo
	e := edit(t, file)
	e.Routes[0].PitchList = &[]PitchEdit{
		{Orig: 1, Grade: "6b", Length: 35, Bolts: 12, Name: "Le pilier", Description: "Beau pilier\nraide"},
		{Orig: -1, Grade: "7a", Length: 20, Bolts: 8, Description: "Toit"},
	}
	if _, err := SaveSector(file, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	s := string(b)
	for _, want := range []string{"bolts: 12", "name: Le pilier", "Beau pilier raide", "{grade: 7a, length: 20, bolts: 8", "description: Toit"} {
		if !strings.Contains(s, want) {
			t.Errorf("YAML sans %q :\n%s", want, s)
		}
	}
	topo2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := topo2.Sites[0].Sectors[0].Routes[0].Pitches
	if len(p) != 2 || p[0].Bolts != 12 || p[0].Description != "Beau pilier raide" || p[1].Grade != "7a" || p[1].Bolts != 8 {
		t.Fatalf("relu : %+v", p)
	}
	// 0 dégaine, nom et description vides : clés retirées
	e = edit(t, file)
	e.Routes[0].PitchList = &[]PitchEdit{{Orig: 0, Grade: "6b", Length: 35}, {Orig: 1, Grade: "7a", Length: 20}}
	if _, err := SaveSector(file, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(file)
	if strings.Contains(string(b), "bolts") || strings.Contains(string(b), "name: Le pilier") || strings.Contains(string(b), "Toit") {
		t.Errorf("clés non retirées :\n%s", b)
	}
	// dégaines hors bornes : refusé
	e.Routes[0].PitchList = &[]PitchEdit{{Orig: -1, Grade: "6a", Bolts: MaxPitchBolts + 1}}
	if _, err := SaveSector(file, e, 0); err == nil {
		t.Error("dégaines hors bornes acceptées")
	}
}
