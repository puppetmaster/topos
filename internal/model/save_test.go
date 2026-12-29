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
	e.Routes[0].Line.Belays = []Belay{{At: 1}}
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

func f64(x float64) *float64 { return &x }

const sampleWithRefs = `name: S
photos:
  - id: main
    file: ../images/a.jpg
    references:
      # tracé de l'ouvreur
      - file: ../images/refs/ouvreur.jpg   # fichier source
        label: Tracé de René Hopf
        opacity: 0.7
        transform: [0.1, -0.02, 1.25, -3.0]
        # calage à la main
      - file: ../images/refs/autre.jpg
routes: []
`

func writeRefs(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "01-refs.yaml")
	if err := os.WriteFile(p, []byte(sampleWithRefs), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadReferences(t *testing.T) {
	p := writeRefs(t)
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	refs := s.Photos[0].References
	if len(refs) != 2 {
		t.Fatalf("%d références", len(refs))
	}
	if refs[0].Abs != filepath.Join(filepath.Dir(p), "../images/refs/ouvreur.jpg") || refs[0].EffOpacity() != 0.7 || refs[0].EffTransform() != [4]float64{0.1, -0.02, 1.25, -3} {
		t.Errorf("référence 0 : %+v", refs[0])
	}
	if refs[1].EffOpacity() != 0.5 || refs[1].EffTransform() != IdentityTransform {
		t.Errorf("valeurs par défaut : %+v", refs[1])
	}
}

func TestSaveReferencesRoundTrip(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Photos = []PhotoEdit{{ID: "main", References: []RefEdit{
		{Orig: -1, Reference: Reference{File: "../images/refs/o.jpg", Label: "Ouvreur", Opacity: f64(0.65), Transform: []float64{0.123456, -0.02, 1.25004, -3.14159}}},
		{Orig: -1, Reference: Reference{File: "../images/refs/d.jpg", Opacity: f64(0.5), Transform: []float64{0, 0, 1, 0}}},
	}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# En-tête du fichier", "# première voie", "references:", "label: Ouvreur", "opacity: 0.65", "transform: [0.1235, -0.02, 1.25, -3.14]"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q dans :\n%s", want, out)
		}
	}
	// la 2e référence est aux valeurs par défaut : ni opacity ni transform
	if strings.Count(out, "opacity:") != 1 || strings.Count(out, "transform:") != 1 {
		t.Errorf("valeurs par défaut écrites :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	refs := s.Photos[0].References
	if len(refs) != 2 || refs[0].Label != "Ouvreur" || refs[0].EffTransform() != [4]float64{0.1235, -0.02, 1.25, -3.14} || refs[1].File != "../images/refs/d.jpg" {
		t.Fatalf("relecture : %+v", refs)
	}
}

func TestSaveReferencesUpdateKeepsComments(t *testing.T) {
	p := writeRefs(t)
	e := SectorEdit{Name: "S", Photos: []PhotoEdit{{ID: "main", References: []RefEdit{
		{Orig: 0, Reference: Reference{File: "../images/refs/ouvreur.jpg", Label: "Tracé de René Hopf", Opacity: f64(0.3), Transform: []float64{0.2, 0.05, 0.8, 1.5}}},
		{Orig: 1, Reference: Reference{File: "../images/refs/autre.jpg"}},
	}}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# tracé de l'ouvreur", "# fichier source", "# calage à la main", "opacity: 0.3", "transform: [0.2, 0.05, 0.8, 1.5]"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q dans :\n%s", want, out)
		}
	}
	// remise à zéro : opacité par défaut et identité suppriment les clés
	e.Photos[0].References[0].Orig = 0
	e.Photos[0].References[0].Opacity = f64(0.5)
	e.Photos[0].References[0].Transform = []float64{0, 0, 1, 0}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if out = string(b); strings.Contains(out, "opacity:") || strings.Contains(out, "transform:") || !strings.Contains(out, "# fichier source") {
		t.Errorf("remise à zéro :\n%s", out)
	}
}

func TestSaveReferencesNoChangeAndRemoval(t *testing.T) {
	p := writeRefs(t)
	s, _ := LoadSector(p, nil)
	var refs []RefEdit
	for i, r := range s.Photos[0].References {
		refs = append(refs, RefEdit{Orig: i, Reference: r})
	}
	e := SectorEdit{Name: "S", Photos: []PhotoEdit{{ID: "main", References: refs}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "transform: [0.1, -0.02, 1.25, -3.0]") {
		t.Errorf("style d'origine non conservé :\n%s", b)
	}
	// retrait de la première référence : la seconde reste
	e.Photos[0].References = refs[1:]
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, _ = LoadSector(p, nil)
	if got := s.Photos[0].References; len(got) != 1 || got[0].File != "../images/refs/autre.jpg" {
		t.Fatalf("après retrait : %+v", got)
	}
	// retrait de toutes : la clé disparaît (le fichier image n'est jamais touché)
	e.Photos[0].References = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "references") {
		t.Errorf("clé references conservée :\n%s", b)
	}
}

func TestSaveReferencesInvalid(t *testing.T) {
	for name, pe := range map[string]PhotoEdit{
		"photo inconnue": {ID: "nope", References: []RefEdit{{Orig: -1, Reference: Reference{File: "x.jpg"}}}},
		"opacité":        {ID: "main", References: []RefEdit{{Orig: -1, Reference: Reference{File: "x.jpg", Opacity: f64(1.5)}}}},
		"échelle":        {ID: "main", References: []RefEdit{{Orig: -1, Reference: Reference{File: "x.jpg", Transform: []float64{0, 0, 0, 0}}}}},
		"orig":           {ID: "main", References: []RefEdit{{Orig: 7, Reference: Reference{File: "x.jpg"}}}},
		"sans fichier":   {ID: "main", References: []RefEdit{{Orig: -1}}},
	} {
		p := writeRefs(t)
		before, _ := os.ReadFile(p)
		if _, err := SaveSector(p, SectorEdit{Name: "S", Photos: []PhotoEdit{pe}}, 0); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
		if after, _ := os.ReadFile(p); string(before) != string(after) {
			t.Errorf("%s : fichier modifié", name)
		}
	}
}

func TestSaveGradePos(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Line.GradePos = &[2]float64{0.123456, 0.5}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "grade_pos: [0.1235, 0.5]") {
		t.Errorf("grade_pos absent ou mal formaté :\n%s", b)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Routes[0].Line.GradePos; got == nil || *got != [2]float64{0.1235, 0.5} {
		t.Fatalf("relecture : %v", got)
	}
	if s.Routes[0].Line.Label == nil {
		t.Error("label perdu")
	}
	// effacement : la clé disparaît, le reste du tracé est conservé
	e = edit(t, p)
	e.Routes[0].Line.GradePos = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "grade_pos") || !strings.Contains(string(b), "label: [0.08, 0.92]") {
		t.Errorf("grade_pos non effacé ou label modifié :\n%s", b)
	}
}

func TestSavePitchPos(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Line.PitchPos = map[int][2]float64{3: {0.5, 0.25}, 2: {0.123456, 0.4}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "pitch_pos: {2: [0.1235, 0.4], 3: [0.5, 0.25]}") {
		t.Errorf("pitch_pos absent ou mal formaté :\n%s", b)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Routes[0].Line.PitchPos; len(got) != 2 || got[2] != [2]float64{0.1235, 0.4} || got[3] != [2]float64{0.5, 0.25} {
		t.Fatalf("relecture : %v", got)
	}
	// effacement : la clé disparaît
	e = edit(t, p)
	e.Routes[0].Line.PitchPos = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(p); strings.Contains(string(b), "pitch_pos") {
		t.Errorf("pitch_pos non effacé :\n%s", b)
	}
}

func TestSaveOverlay(t *testing.T) {
	p := writeSample(t)
	set := func(o *string) string {
		t.Helper()
		e := edit(t, p)
		e.Photos = []PhotoEdit{{ID: "main", Overlay: o}}
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	str := func(s string) *string { return &s }

	out := set(str("none"))
	if !strings.Contains(out, "    overlay: none\n") || !strings.Contains(out, "# En-tête du fichier") || !strings.Contains(out, "# commentaire de ligne") {
		t.Fatalf("overlay non écrit ou commentaires perdus :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil || s.Photos[0].Overlay != "none" || s.EffOverlay(&s.Photos[0]) != OverlayNone {
		t.Fatalf("%v %+v", err, s.Photos)
	}
	// l'ordre des clés : overlay après file
	if strings.Index(out, "file: ../images/a.jpg") > strings.Index(out, "overlay: none") {
		t.Errorf("ordre des clés :\n%s", out)
	}
	if out = set(str("badges")); !strings.Contains(out, "overlay: badges") || strings.Count(out, "overlay:") != 1 {
		t.Errorf("badges :\n%s", out)
	}
	// nil : ne touche pas
	if out = set(nil); !strings.Contains(out, "overlay: badges") {
		t.Errorf("nil a modifié l'overlay :\n%s", out)
	}
	// vide (automatique) : clé retirée ; full et lines choisis : écrits
	set(str("none"))
	if out = set(str("")); strings.Contains(out, "overlay") {
		t.Errorf("vide : clé conservée :\n%s", out)
	}
	for _, v := range []string{"full", "lines"} {
		if out = set(str(v)); !strings.Contains(out, "overlay: "+v) {
			t.Errorf("%q : non écrit :\n%s", v, out)
		}
	}
	// valeur inconnue : refus, fichier intact
	before, _ := os.ReadFile(p)
	e := edit(t, p)
	e.Photos = []PhotoEdit{{ID: "main", Overlay: str("hidden")}}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Fatal("overlay invalide accepté")
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié malgré l'erreur")
	}
}

func TestSaveNameOnLine(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	at := 0.5555
	e.Routes[0].Line.NameOnLine = true
	e.Routes[0].Line.NameAt = &at
	e.Routes[0].Line.NameSide = "right"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"name: true", "name_at: 0.5555", "name_side: right", "# première voie", "# commentaire de ligne"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q absent :\n%s", want, b)
		}
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := s.Routes[0].Line
	if !l.NameOnLine || l.EffNameAt() != 0.5555 || l.EffNameSide() != "right" {
		t.Fatalf("relecture : %+v", l)
	}
	// valeurs par défaut : clés omises
	e = edit(t, p)
	def := DefaultNameAt
	e.Routes[0].Line.NameAt = &def
	e.Routes[0].Line.NameSide = "left"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "name_at") || strings.Contains(string(b), "name_side") || !strings.Contains(string(b), "name: true") {
		t.Errorf("défauts non omis :\n%s", b)
	}
	// désactivation : la clé disparaît
	e = edit(t, p)
	e.Routes[0].Line.NameOnLine = false
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "name: true") {
		t.Errorf("name non effacé :\n%s", b)
	}
}

// Une écriture qui ne change rien n'écrit rien : ni fichier, ni date de modification, ni .bak.
func TestSaveUnchangedWritesNothing(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Name = "Premier nom"
	mt1, err := SaveSector(p, e, 0)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(p)
	bak1, _ := os.ReadFile(p + ".bak")
	mt2, err := SaveSector(p, e, mt1)
	if err != nil {
		t.Fatal(err)
	}
	if mt2 != mt1 {
		t.Errorf("date de modification changée par une écriture sans changement : %d -> %d", mt1, mt2)
	}
	if b2, _ := os.ReadFile(p); string(b2) != string(b1) {
		t.Error("fichier réécrit sans changement")
	}
	if bak2, _ := os.ReadFile(p + ".bak"); string(bak2) != string(bak1) {
		t.Error(".bak modifié par une écriture sans changement")
	}
	// un fichier jamais modifié par l'éditeur n'a pas de .bak tant qu'on n'y écrit rien de nouveau
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Error("pas de .bak après la première modification")
	}
}

// Le .bak garde l'état d'avant la PREMIÈRE modification de la session et n'est plus réécrit ensuite.
func TestBakKeepsStateBeforeFirstModification(t *testing.T) {
	p := writeSample(t)
	orig, _ := os.ReadFile(p)
	for i, name := range []string{"Un", "Deux", "Trois"} {
		e := edit(t, p)
		e.Name = name
		if _, err := SaveSector(p, e, 0); err != nil {
			t.Fatal(err)
		}
		bak, err := os.ReadFile(p + ".bak")
		if err != nil {
			t.Fatalf("écriture %d : pas de .bak : %v", i+1, err)
		}
		if string(bak) != string(orig) {
			t.Fatalf("écriture %d : le .bak n'est plus l'état d'origine :\n%s", i+1, bak)
		}
	}
	if cur, _ := os.ReadFile(p); string(cur) == string(orig) || !strings.Contains(string(cur), "Trois") {
		t.Error("le fichier doit porter la dernière modification")
	}
}

func TestSaveRecallLabels(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Line.Labels = []float64{0.256, 0.8}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "labels: [0.26, 0.8]") {
		t.Fatalf("labels absent :\n%s", b)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Routes[0].Line.Labels; len(got) != 2 || got[0] != 0.26 || got[1] != 0.8 {
		t.Fatalf("relecture : %v", got)
	}
	// liste vidée : la clé disparaît
	e = edit(t, p)
	e.Routes[0].Line.Labels = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(p); strings.Contains(string(b), "labels") {
		t.Errorf("labels non retiré :\n%s", b)
	}
}

func TestSaveBorders(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	abbr := "Pil"
	e.Abbr = &abbr
	bs := []Border{{Sector: "voisin", Route: "12", Line: &Line{Photo: "main", Points: [][2]float64{{0.1, 0.9}, {0.15, 0.2}}, Labels: []float64{0.5}, From: &From{Route: "1", Belay: 1}}}}
	e.Borders = &bs
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"abbr: Pil", "borders:", "sector: voisin", "route: \"12\"", "labels: [0.5]"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q absent :\n%s", want, b)
		}
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Borders) != 1 || s.Borders[0].Line.From != nil || len(s.Borders[0].Line.Points) != 2 || s.Short() != "Pil" {
		t.Fatalf("relecture : %+v", s.Borders)
	}
	// liste vide : clé retirée
	e = edit(t, p)
	none := []Border{}
	e.Borders = &none
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(p); strings.Contains(string(b), "borders") {
		t.Errorf("borders non retiré :\n%s", b)
	}
}

func TestSectorShort(t *testing.T) {
	for name, want := range map[string]string{"Le pilier": "P", "L'arête": "A", "mur d'échauffement": "M", "": "?", "  ": "?"} {
		if got := (&Sector{Name: name}).Short(); got != want {
			t.Errorf("Short(%q) = %q, attendu %q", name, got, want)
		}
	}
}

// Un fichier YAML plus gros que MaxFileSize est refusé avec un message clair, sans être lu en entier.
func TestReadFileTooLarge(t *testing.T) {
	p := writeSample(t)
	if err := os.Truncate(p, MaxFileSize+1); err != nil { // fichier creux : rien n'occupe le disque
		t.Fatal(err)
	}
	if _, _, err := ReadFileStable(p); !errors.Is(err, ErrFileTooLarge) || !strings.Contains(err.Error(), "trop gros") {
		t.Fatalf("erreur %v ; attendu ErrFileTooLarge", err)
	}
	sp, _ := writeFine(t, fineSample) // chargement d'un topo : même refus
	if err := os.Truncate(sp, MaxFileSize+1); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filepath.Dir(filepath.Dir(sp))); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("Load : %v ; attendu ErrFileTooLarge", err)
	}
	if err := os.Truncate(p, MaxFileSize); err != nil { // pile au plafond : lu (puis refusé comme YAML, peu importe)
		t.Fatal(err)
	}
	if b, _, err := ReadFileStable(p); err != nil || len(b) != MaxFileSize {
		t.Fatalf("fichier au plafond : %d octets, %v", len(b), err)
	}
}
