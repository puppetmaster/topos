package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sp(s string) *string { return &s }
func bp(b bool) *bool     { return &b }

const richSector = `# tête
name: Riche   # nom
approach: 5 min   # approche
orientation: S
photos:
  # première photo
  - id: a
    file: ../images/a.jpg
    caption: Ancienne   # légende
    credit: Moi
    no_title: true
  - id: b
    file: ../images/b.jpg
  - id: c
    file: ../images/c.jpg
illustrations:
  # une illustration
  - { file: ../images/i1.jpg, caption: Un }
  - { file: ../images/i2.jpg, credit: "@x" }
routes:
  - num: "1"
    name: Un
    pitches:
      # longueur 1
      - { grade: 5a, length: 20 }
      - { grade: 6a }
    line:
      photo: a
      points: [[0.1, 0.9], [0.2, 0.5]]
  - num: "2"
    name: Deux
    line:
      photo: b
      points: [[0.1, 0.9], [0.2, 0.5]]
  - num: "3"
    name: Trois
`

func writeRich(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "01-riche.yaml")
	if err := os.WriteFile(p, []byte(richSector), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func richEdit(t *testing.T, p string) SectorEdit {
	t.Helper()
	e := edit(t, p)
	return e
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSaveApproachOrientation(t *testing.T) {
	p := writeRich(t)
	e := richEdit(t, p)
	e.Approach, e.Orientation = sp("  10 min depuis le parking "), sp("NE")
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	out := readFile(t, p)
	for _, want := range []string{"approach: 10 min depuis le parking", "# approche", "orientation: NE", "# tête", "# nom"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q :\n%s", want, out)
		}
	}
	// nil : intact ; vide : clé retirée
	e = richEdit(t, p)
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if out2 := readFile(t, p); out2 != out {
		t.Errorf("nil a modifié le fichier :\n%s", out2)
	}
	e.Approach, e.Orientation = sp(""), sp("")
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	out = readFile(t, p)
	if strings.Contains(out, "approach") || strings.Contains(out, "orientation") {
		t.Errorf("clés non retirées :\n%s", out)
	}
	// création sur un secteur qui n'a pas la clé : placée après la description/nom
	q := writeSample(t)
	e = edit(t, q)
	e.Orientation = sp("SO")
	if _, err := SaveSector(q, e, 0); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSector(q, nil)
	if err != nil || s.Orientation != "SO" {
		t.Fatalf("%v %+v", err, s)
	}
	if o := readFile(t, q); strings.Index(o, "orientation:") > strings.Index(o, "photos:") {
		t.Errorf("clé mal placée :\n%s", o)
	}
}

func TestSavePhotoFields(t *testing.T) {
	p := writeRich(t)
	e := richEdit(t, p)
	e.Photos = []PhotoEdit{
		{ID: "a", Caption: sp(" Nouvelle "), Credit: sp(""), NoTitle: bp(false)},
		{ID: "b", Caption: sp("Deux"), Credit: sp("Paul"), NoTitle: bp(true)},
	}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	out := readFile(t, p)
	if !strings.Contains(out, "# légende") || !strings.Contains(out, "# première photo") {
		t.Errorf("commentaires perdus :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := s.Photo("a"), s.Photo("b"), s.Photo("c")
	if a.Caption != "Nouvelle" || a.Credit != "" || a.NoTitle {
		t.Errorf("a : %+v", a)
	}
	if b.Caption != "Deux" || b.Credit != "Paul" || !b.NoTitle {
		t.Errorf("b : %+v", b)
	}
	if c.Caption != "" || c.NoTitle {
		t.Errorf("c touchée : %+v", c)
	}
	if strings.Contains(out, "credit: Moi") {
		t.Error("credit non retiré")
	}
}

func TestSavePhotoOrderAndDelete(t *testing.T) {
	p := writeRich(t)
	// ordre seul
	e := richEdit(t, p)
	e.PhotoOrder = []string{"c", "a", "b"}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, _ := LoadSector(p, nil)
	if len(s.Photos) != 3 || s.Photos[0].ID != "c" || s.Photos[1].ID != "a" || s.Photos[2].ID != "b" {
		t.Fatalf("ordre : %+v", s.Photos)
	}
	if out := readFile(t, p); !strings.Contains(out, "# légende") || !strings.Contains(out, "# première photo") {
		t.Errorf("commentaires perdus :\n%s", out)
	}
	// suppression d'une photo référencée par une voie : refusée, fichier intact
	before := readFile(t, p)
	e = richEdit(t, p)
	e.PhotoOrder = []string{"c", "b"}
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), `photo "a"`) {
		t.Fatalf("attendu un refus, obtenu %v", err)
	}
	if readFile(t, p) != before {
		t.Error("fichier modifié par un enregistrement refusé")
	}
	// avec le tracé retiré : accepté, voie conservée
	e.Routes[0].Line = nil
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, _ = LoadSector(p, nil)
	if len(s.Photos) != 2 || s.Photo("a") != nil || len(s.Routes) != 3 || s.Routes[0].Line != nil {
		t.Fatalf("après suppression : %+v", s.Photos)
	}
	// inconnue / doublon
	for _, ids := range [][]string{{"zz"}, {"b", "b"}} {
		e.PhotoOrder = ids
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("%v accepté", ids)
		}
	}
	// toutes retirées : la clé disparaît
	e = richEdit(t, p)
	e.Routes[1].Line = nil
	e.PhotoOrder = []string{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if out := readFile(t, p); strings.Contains(out, "photos:") {
		t.Errorf("photos: devrait disparaître :\n%s", out)
	}
}

func TestSaveDeleteOnlyPhotoWithImplicitLine(t *testing.T) {
	p := writeSample(t) // une photo, tracé de la voie 1 sans clé photo explicite ? (photo: main)
	e := edit(t, p)
	e.Routes[0].Line = nil
	e.PhotoOrder = []string{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	// tracé implicite (clé photo absente) sur l'unique photo retirée : refusé
	q := filepath.Join(t.TempDir(), "01-x.yaml")
	src := "name: X\nphotos:\n  - id: main\n    file: ../images/a.jpg\nroutes:\n  - num: \"1\"\n    name: V\n    line:\n      points: [[0.1, 0.9], [0.2, 0.5]]\n"
	if err := os.WriteFile(q, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	e = edit(t, q)
	e.Routes[0].Line.Photo = "" // LoadSector ne résout pas la photo implicite sans topo ; cas du client
	e.PhotoOrder = []string{}
	if _, err := SaveSector(q, e, 0); err == nil {
		t.Error("tracé implicite sur photo retirée accepté")
	}
}

func TestSaveIllustrations(t *testing.T) {
	p := writeRich(t)
	e := richEdit(t, p)
	// ordre inversé, légende modifiée, une nouvelle ; commentaire gardé
	e.Illustrations = &[]IllustrationEdit{
		{Orig: 1, File: "../images/i2.jpg", Caption: "Deux", Credit: "@x"},
		{Orig: 0, File: "../images/i1.jpg", Caption: "Un"},
		{Orig: -1, File: "../images/i3.jpg", Caption: " Trois ", Credit: "Moi"},
	}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	out := readFile(t, p)
	if !strings.Contains(out, "# une illustration") {
		t.Errorf("commentaire perdu :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Illustrations) != 3 || s.Illustrations[0].File != "../images/i2.jpg" || s.Illustrations[0].Caption != "Deux" ||
		s.Illustrations[1].File != "../images/i1.jpg" || s.Illustrations[2].Caption != "Trois" || s.Illustrations[2].Credit != "Moi" {
		t.Fatalf("%+v", s.Illustrations)
	}
	// retrait d'une illustration, puis de toutes
	e = richEdit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 2, File: "../images/i3.jpg", Caption: "Trois"}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, _ = LoadSector(p, nil)
	if len(s.Illustrations) != 1 || s.Illustrations[0].Credit != "" {
		t.Fatalf("%+v", s.Illustrations)
	}
	e.Illustrations = &[]IllustrationEdit{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if out := readFile(t, p); strings.Contains(out, "illustrations") {
		t.Errorf("clé non retirée :\n%s", out)
	}
	// nil : intact ; origine invalide ou file vide : refusé
	e = richEdit(t, p)
	before := readFile(t, p)
	if _, err := SaveSector(p, e, 0); err != nil || readFile(t, p) != before {
		t.Errorf("nil a modifié le fichier : %v", err)
	}
	for _, bad := range []IllustrationEdit{{Orig: 5, File: "x.jpg"}, {Orig: -1, File: ""}} {
		e.Illustrations = &[]IllustrationEdit{bad}
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("%+v accepté", bad)
		}
	}
}

func TestSaveIllustrationSide(t *testing.T) {
	p := writeRich(t)
	e := richEdit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../images/i1.jpg", Side: "left"}, {Orig: 1, File: "../images/i2.jpg", Side: "right"}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Illustrations[0].Side != "left" || s.Illustrations[0].EffSide() != "left" || s.Illustrations[1].Side != "" || s.Illustrations[1].EffSide() != "right" {
		t.Fatalf("%+v", s.Illustrations)
	}
	// retour à droite : clé retirée ; côté inconnu : refusé
	e = richEdit(t, p)
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../images/i1.jpg"}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if out := readFile(t, p); strings.Contains(out, "side:") {
		t.Errorf("side non retiré :\n%s", out)
	}
	e.Illustrations = &[]IllustrationEdit{{Orig: 0, File: "../images/i1.jpg", Side: "haut"}}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("côté inconnu accepté")
	}
}

func TestSavePitches(t *testing.T) {
	p := writeRich(t)
	// nil : longueurs et commentaire conservés
	e := richEdit(t, p)
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if out := readFile(t, p); !strings.Contains(out, "# longueur 1") || !strings.Contains(out, "{grade: 6a}") {
		t.Fatalf("pitches touchées :\n%s", out)
	}
	// réordonner, modifier, ajouter (aussi sur une voie sans pitches)
	e.Routes[0].PitchList = &[]PitchEdit{
		{Orig: 1, Grade: "6b", Length: 30},
		{Orig: 0, Grade: "5a", Length: 20},
		{Orig: -1, Grade: " 7a ", Length: 0},
	}
	e.Routes[2].PitchList = &[]PitchEdit{{Orig: -1, Grade: "5c", Length: 15}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	out := readFile(t, p)
	if !strings.Contains(out, "# longueur 1") {
		t.Errorf("commentaire perdu :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	pi := s.Routes[0].Pitches
	if len(pi) != 3 || pi[0] != (Pitch{Grade: "6b", Length: 30}) || pi[1] != (Pitch{Grade: "5a", Length: 20}) || pi[2] != (Pitch{Grade: "7a"}) {
		t.Fatalf("%+v", pi)
	}
	if len(s.Routes[2].Pitches) != 1 || s.Routes[2].Pitches[0] != (Pitch{Grade: "5c", Length: 15}) {
		t.Fatalf("%+v", s.Routes[2].Pitches)
	}
	// liste vide : clé retirée
	e = richEdit(t, p)
	e.Routes[0].PitchList = &[]PitchEdit{}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	s, _ = LoadSector(p, nil)
	if len(s.Routes[0].Pitches) != 0 || len(s.Routes[2].Pitches) != 1 {
		t.Fatalf("%+v", s.Routes)
	}
	// invalides
	for _, bad := range [][]PitchEdit{
		{{Orig: -1, Grade: ""}}, {{Orig: -1, Grade: "5a", Length: -1}}, {{Orig: -1, Grade: "5a", Length: MaxPitchLength + 1}},
		{{Orig: 9, Grade: "5a"}}, make([]PitchEdit, MaxPitches+1),
	} {
		for i := range bad {
			if bad[i].Grade == "" && len(bad) > 1 {
				bad[i] = PitchEdit{Orig: -1, Grade: "5a"}
			}
		}
		e.Routes[0].PitchList = &bad
		if _, err := SaveSector(p, e, 0); err == nil {
			t.Errorf("%+v accepté", bad)
		}
	}
}

func TestReplacePhotoFile(t *testing.T) {
	p := writeRich(t)
	st, _ := os.Stat(p)
	if _, err := ReplacePhotoFile(p, "b", "../images/new.jpg", st.ModTime().UnixNano()+1); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflit attendu : %v", err)
	}
	if _, err := ReplacePhotoFile(p, "zz", "../images/new.jpg", 0); err == nil {
		t.Error("photo inconnue acceptée")
	}
	if _, err := ReplacePhotoFile(p, "b", "../images/new.jpg", st.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	s, _ := LoadSector(p, nil)
	if s.Photo("b").File != "../images/new.jpg" || s.Photo("a").File != "../images/a.jpg" || s.Routes[1].Line.Photo != "b" {
		t.Errorf("%+v", s.Photos)
	}
	if out := readFile(t, p); !strings.Contains(out, "# légende") {
		t.Errorf("commentaire perdu :\n%s", out)
	}
}

const topoWithComments = `# mon topo
title: T   # titre
cover_title: false   # image sans titre
sectors:
  - 02-b.yaml   # b d'abord
  - 01-a.yaml
`

func makeTopo(t *testing.T, topoYAML string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte(topoYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(f, ".yaml")
		if err := os.WriteFile(filepath.Join(dir, "sectors", f), []byte("name: "+name+"\nroutes: []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSaveTopoOrder(t *testing.T) {
	dir := makeTopo(t, topoWithComments, "01-a.yaml", "02-b.yaml", "03-c.yaml")
	st, _ := os.Stat(filepath.Join(dir, "topo.yaml"))
	mt := st.ModTime().UnixNano()
	// conflit
	if _, err := SaveTopoOrder(dir, []string{"sectors/01-a.yaml"}, mt+5); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflit attendu : %v", err)
	}
	nmt, err := SaveTopoOrder(dir, []string{"sectors/01-a.yaml", "sectors/03-c.yaml", "sectors/02-b.yaml"}, mt)
	if err != nil {
		t.Fatal(err)
	}
	if nmt == mt {
		t.Error("date inchangée")
	}
	out := readFile(t, filepath.Join(dir, "topo.yaml"))
	for _, want := range []string{"# mon topo", "# titre", "# image sans titre", "# b d'abord", "cover_title: false"} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q :\n%s", want, out)
		}
	}
	// forme conservée : noms seuls
	if !strings.Contains(out, "- 03-c.yaml") || strings.Contains(out, "sectors/0") {
		t.Errorf("forme des entrées :\n%s", out)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(topo.Sites[0].Sectors) != 3 || topo.Sites[0].Sectors[0].Slug != "a" || topo.Sites[0].Sectors[1].Slug != "c" || topo.Sites[0].Sectors[2].Slug != "b" {
		t.Fatalf("ordre : %v", topo.Sites[0].Sectors)
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml.bak")); err != nil {
		t.Error("pas de .bak")
	}
	// ancienne date : conflit
	if _, err := SaveTopoOrder(dir, []string{"sectors/01-a.yaml"}, mt); !errors.Is(err, ErrConflict) {
		t.Errorf("conflit attendu : %v", err)
	}
	// refus : hors dossier, doublon, pas YAML
	for _, bad := range [][]string{{"../x.yaml"}, {"sectors/01-a.yaml", "01-a.yaml"}, {"sectors/a.txt"}, {"/etc/passwd.yaml"}} {
		if _, err := SaveTopoOrder(dir, bad, 0); err == nil {
			t.Errorf("%v accepté", bad)
		}
	}
}

func TestSaveTopoOrderCreatesList(t *testing.T) {
	dir := makeTopo(t, "title: T\npdf: { paper: a4 }\n# fin\n", "01-a.yaml", "02-b.yaml")
	if _, err := SaveTopoOrder(dir, []string{"sectors/02-b.yaml", "sectors/01-a.yaml"}, 0); err != nil {
		t.Fatal(err)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.Sites[0].Sectors[0].Slug != "b" || topo.PDF.Paper != "a4" {
		t.Errorf("%v", topo.Sites[0].Sectors)
	}
	if out := readFile(t, filepath.Join(dir, "topo.yaml")); !strings.Contains(out, "# fin") {
		t.Errorf("commentaire perdu :\n%s", out)
	}
}

func TestCreateSector(t *testing.T) {
	dir := makeTopo(t, "title: T\n", "01-a.yaml", "03-c.yaml")
	rel, err := CreateSector(dir, "  Grand Mur : été ", false)
	if err != nil {
		t.Fatal(err)
	}
	if rel != "sectors/04-grand-mur-ete.yaml" {
		t.Errorf("rel = %s", rel)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found *Sector
	for _, s := range topo.Sites[0].Sectors {
		if s.Slug == "grand-mur-ete" {
			found = s
		}
	}
	if found == nil || found.Name != "Grand Mur : été" {
		t.Fatalf("secteur non rechargé : %+v", topo.Sites[0].Sectors)
	}
	if issues := topo.Check(); len(issues) > 0 {
		for _, is := range issues {
			if !is.Warning {
				t.Errorf("secteur vide invalide : %v", is)
			}
		}
	}
	// refus : doublon d'identifiant, nom vide, caractères de contrôle, sans lettre, trop long
	for _, bad := range []string{"Grand mur été", "", "  ", "x\ny", "!!!", strings.Repeat("a", MaxSectorName+1)} {
		if _, err := CreateSector(dir, bad, false); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
	// avec exemple : photo et voie d'exemple
	if _, err := CreateSector(dir, "Exemple", true); err != nil {
		t.Fatal(err)
	}
}

func TestCreateSectorRefusesSymlinkedDir(t *testing.T) {
	dir := makeTopo(t, "title: T\n", "01-a.yaml")
	victim := t.TempDir()
	if err := os.RemoveAll(filepath.Join(dir, "sectors")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, "sectors")); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateSector(dir, "Neuf", false); err == nil {
		t.Error("création accepté dans un dossier lié")
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("écrit dans la cible : %v", entries)
	}
}

func TestTrashSector(t *testing.T) {
	dir := makeTopo(t, "title: T\n", "01-a.yaml", "02-b.yaml")
	a := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(a+".bak", []byte("bak"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst, err := TrashSector(dir, "sectors/01-a.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dst, TrashDir+"/") || !strings.HasSuffix(dst, "-01-a.yaml") {
		t.Errorf("dst = %s", dst)
	}
	if _, err := os.Stat(a); err == nil {
		t.Error("fichier encore là")
	}
	if b := readFile(t, filepath.Join(dir, filepath.FromSlash(dst))); !strings.Contains(b, "name: 01-a") {
		t.Errorf("contenu : %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(dst)+".bak")); err != nil {
		t.Error(".bak non déplacé")
	}
	topo, err := Load(dir)
	if err != nil || len(topo.Sites[0].Sectors) != 1 {
		t.Fatalf("%v %v", err, topo)
	}
	// refus : hors dossier, pas YAML, absent
	for _, bad := range []string{"../topo.yaml", "sectors/../../x.yaml", "topo.txt", "sectors/zz.yaml"} {
		if _, err := TrashSector(dir, bad); err == nil {
			t.Errorf("%s accepté", bad)
		}
	}
}
