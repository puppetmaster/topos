package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleSector = `# En-tête du fichier
name: Les enfants rois   # nom
description: |
  Petit secteur.
photos:
  - id: main
    file: ../images/a.jpg
routes:
  # première voie
  - num: "1"
    name: Projet
    grade: "?"
    status: project
    line:
      photo: main
      points:
        - [0.1, 0.9]
        - [0.2, 0.5]
      label: [0.08, 0.92]
  - num: "2"
    name: Vroum   # commentaire de ligne
    grade: 5a
    pitches:
      - { grade: 5a, length: 20 }
  - num: "3"
    name: Troisième
    grade: 6a
`

func writeSample(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "01-test.yaml")
	if err := os.WriteFile(p, []byte(sampleSector), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func edit(t *testing.T, p string) SectorEdit {
	t.Helper()
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := SectorEdit{Name: s.Name, Description: s.Description}
	for i, r := range s.Routes {
		e.Routes = append(e.Routes, RouteEdit{Orig: i, Route: *r})
	}
	return e
}

func TestSaveNoChangeIsStable(t *testing.T) {
	p := writeSample(t)
	if _, err := SaveSector(p, edit(t, p), 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# En-tête du fichier", "# nom", "# première voie", "# commentaire de ligne", "pitches:", `num: "1"`, "- [0.1, 0.9]"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q dans :\n%s", want, out)
		}
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Error("pas de .bak")
	}
}

func TestSaveEditPointsAddRemoveReorder(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	// points de la voie 1 : modifiés, avec relais et arrondis
	e.Routes[0].Line.Points = [][2]float64{{0.123456, 0.95}, {0.2, 0.5}, {0.3, 0.1}}
	e.Routes[0].Line.Points = append(e.Routes[0].Line.Points, [2]float64{1, 0})
	e.Routes[0].Line.Belays = []int{1}
	e.Routes[0].Line.Label = nil
	// voie 3 : nouveau tracé sans photo explicite (secteur à une photo)
	e.Routes[2].Line = &Line{Photo: "main", Points: [][2]float64{{0.5, 0.9}, {0.5, 0.2}}}
	e.Routes[2].Openers = []string{"A B", "C"}
	e.Routes[2].Length = 25
	// ordre : 3, 1, nouvelle, (2 supprimée)
	e.Routes = []RouteEdit{e.Routes[2], e.Routes[0], {Orig: -1, Route: Route{Num: "10", Name: "Nouvelle", Grade: "7a", Description: "a\nb\n"}}}
	e.Description = "Nouvelle description\nsur deux lignes\n"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	t.Log("\n" + out)
	for _, want := range []string{
		"# En-tête du fichier", "# première voie", "points: [[0.1235, 0.95], [0.2, 0.5], [0.3, 0.1], [1.0, 0.0]]",
		"belays: [1]", `num: "10"`, "openers: [A B, C]", "length: 25",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q", want)
		}
	}
	if strings.Contains(out, "label:") || strings.Contains(out, "Vroum") || strings.Contains(out, "pitches") {
		t.Error("voie supprimée ou label encore présent")
	}
	if strings.Count(out, "photo: main") != 1 {
		t.Error("photo implicite écrite pour la voie 3")
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Routes) != 3 || s.Routes[0].Num != "3" || s.Routes[1].Num != "1" || s.Routes[2].Num != "10" {
		t.Fatalf("ordre : %+v", s.Routes)
	}
	if s.Routes[2].Description != "a\nb\n" || s.Description != e.Description {
		t.Errorf("descriptions : %q %q", s.Routes[2].Description, s.Description)
	}
	if got := s.Routes[1].Line.Points[0]; got != [2]float64{0.1235, 0.95} {
		t.Errorf("point arrondi : %v", got)
	}
}

func TestSaveKeepsUnknownFieldsAndBlockPoints(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[1].Name = "Renommée"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	if !strings.Contains(out, "pitches:") || !strings.Contains(out, "length: 20") {
		t.Errorf("pitches perdus :\n%s", out)
	}
	if !strings.Contains(out, "        - [0.1, 0.9]") && !strings.Contains(out, "- [0.1, 0.9]") {
		t.Errorf("style des points non conservé :\n%s", out)
	}
	if !strings.Contains(out, "name: Renommée") {
		t.Error("nom non modifié")
	}
}

func TestSaveConflict(t *testing.T) {
	p := writeSample(t)
	st, _ := os.Stat(p)
	mt := st.ModTime().UnixNano()
	// modification externe
	if err := os.WriteFile(p, []byte(sampleSector), 0o644); err != nil {
		t.Fatal(err)
	}
	future := st.ModTime().Add(5e9)
	_ = os.Chtimes(p, future, future)
	if _, err := SaveSector(p, edit(t, p), mt); !errors.Is(err, ErrConflict) {
		t.Fatalf("attendu ErrConflict, obtenu %v", err)
	}
}

func TestSaveBadOrig(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Orig = 42
	before, _ := os.ReadFile(p)
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Fatal("erreur attendue")
	}
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Error("fichier modifié malgré l'erreur")
	}
}

func TestAddPhoto(t *testing.T) {
	p := writeSample(t)
	if _, err := AddPhoto(p, Photo{ID: "p2", File: "../images/b.jpg", Caption: "Autre"}, 0); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Photos) != 2 || s.Photos[1].ID != "p2" || s.Photos[1].Caption != "Autre" {
		t.Fatalf("%+v", s.Photos)
	}
}
