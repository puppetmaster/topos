package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleAnnots() []Annotation {
	at := [2]float64{0.512345, 0.3}
	return []Annotation{
		{Kind: AnnotPath, Style: StyleTrail, Points: [][2]float64{{0.1, 0.9}, {0.2, 0.8}, {0.3, 0.85}}},
		{Kind: AnnotPath, Style: StyleArrow, Points: [][2]float64{{0.5, 0.5}, {0.6, 0.4}}},
		{Kind: AnnotText, At: &at, Text: "  Accès par la vire ", Size: 1.5},
		{Kind: AnnotPicto, At: &at, Picto: "interdit", Size: 1},
		{Kind: AnnotZone, Points: [][2]float64{{0.7, 0.1}, {0.9, 0.1}, {0.9, 0.4}}, Text: "Faucon pèlerin", Period: "15 fév. – 30 juin"},
	}
}

func TestSaveSectorAnnotations(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	list := sampleAnnots()
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &list}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"annotations:", "kind: path", "style: fleche", "at: [0.5123, 0.3]", "text: Accès par la vire", "size: 1.5", "picto: interdit", "period: 15 fév. – 30 juin"} {
		if !strings.Contains(out, want) {
			t.Errorf("YAML sans %q :\n%s", want, out)
		}
	}
	if strings.Contains(out, "style: sentier") || strings.Contains(out, "size: 1.0") {
		t.Errorf("valeurs par défaut écrites :\n%s", out)
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Photos[0].Annotations
	if len(got) != 5 || got[0].EffStyle() != StyleTrail || got[2].Text != "Accès par la vire" || got[4].Period == "" {
		t.Fatalf("relu : %+v", got)
	}
	// Liste inchangée : le fichier n'est pas réécrit à l'identique près.
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &got}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p)
	if string(b2) != out {
		t.Errorf("réécriture d'une liste inchangée :\n%s", b2)
	}
	empty := []Annotation{}
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &empty}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "annotations") {
		t.Errorf("clé non retirée :\n%s", b)
	}
}

func TestAnnotationValidate(t *testing.T) {
	at := [2]float64{0.5, 0.5}
	far := [2]float64{1.5, 0.5}
	bad := []Annotation{
		{Kind: "x"},
		{Kind: AnnotPath, Points: [][2]float64{{0.1, 0.1}}},
		{Kind: AnnotPath, Style: "zigzag", Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotZone, Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotText, At: &at},
		{Kind: AnnotText, Text: "x"},
		{Kind: AnnotText, At: &far, Text: "x"},
		{Kind: AnnotText, At: &at, Text: strings.Repeat("ligne\n", MaxAnnotLines) + "de trop"},
		{Kind: AnnotPicto, At: &at, Picto: "eau", Text: "a\nb"},
		{Kind: AnnotText, At: &at, Text: "x", Font: `Comic"; x`},
		{Kind: AnnotText, At: &at, Text: "x", Bg: "nuage"},
		{Kind: AnnotText, At: &at, Text: "x", Rotate: 200},
		{Kind: AnnotPicto, At: &at, Picto: "eau", Font: "Kalam"},
		{Kind: AnnotPicto, At: &at, Picto: "licorne"},
		{Kind: AnnotPicto, At: &at, Picto: "eau", Size: 10},
	}
	for i, a := range bad {
		if a.Validate() == nil {
			t.Errorf("%d : %+v accepté", i, a)
		}
	}
	for i, a := range sampleAnnots() {
		if err := a.Validate(); err != nil {
			t.Errorf("%d : %v", i, err)
		}
	}
	p := writeSample(t)
	e := edit(t, p)
	list := []Annotation{bad[0]}
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &list}}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("annotation invalide enregistrée")
	}
}

func TestSaveSitePanoramaAnnotations(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "site.yaml")
	src := "name: Site   # nom\npanorama:\n  image: images/p.jpg\n  caption: Vue\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &Site{Name: "Site", Path: p, Dir: dir}
	save := func(list []Annotation) string {
		t.Helper()
		e := SiteEdit{Name: "Site", Panorama: &Panorama{Image: "images/p.jpg", Caption: "Vue", Annotations: list}}
		if _, err := SaveSite(dir, st, e, 0); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	out := save(sampleAnnots()[:2])
	if !strings.Contains(out, "# nom") || !strings.Contains(out, "  annotations:\n") || !strings.Contains(out, "caption: Vue") {
		t.Errorf("site.yaml :\n%s", out)
	}
	if got := save(nil); got != out { // nil : annotations non touchées
		t.Errorf("annotations touchées :\n%s", got)
	}
	if got := save([]Annotation{}); strings.Contains(got, "annotations") {
		t.Errorf("clé non retirée :\n%s", got)
	}
}

func TestAnnotationBelayColorFill(t *testing.T) {
	at := [2]float64{0.4, 0.2}
	ok := []Annotation{
		{Kind: AnnotBelay, At: &at, Belay: "rappel", Text: "2 × 30 m"},
		{Kind: AnnotPath, Style: StyleBoth, Color: "#2E7D32", Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotPath, Style: StyleAbsei, Size: 2, Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotZone, Fill: FillTint, Color: "#1565c0", Points: [][2]float64{{0.1, 0.1}, {0.2, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotText, At: &at, Text: "Relais de rappel", Color: "#ffffff"},
	}
	for i, a := range ok {
		if err := a.Validate(); err != nil {
			t.Errorf("%d : %v", i, err)
		}
	}
	bad := []Annotation{
		{Kind: AnnotBelay, At: &at, Belay: "piton"},
		{Kind: AnnotBelay, Belay: "relais"},
		{Kind: AnnotPath, Color: "red", Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotZone, Fill: "pois", Points: [][2]float64{{0.1, 0.1}, {0.2, 0.1}, {0.2, 0.2}}},
		{Kind: AnnotPath, Fill: FillTint, Points: [][2]float64{{0.1, 0.1}, {0.2, 0.2}}},
	}
	for i, a := range bad {
		if a.Validate() == nil {
			t.Errorf("%d : %+v accepté", i, a)
		}
	}
	if c := ok[1].EffColor(); c != "#2e7d32" {
		t.Errorf("couleur : %q", c)
	}
	if c := ok[2].EffColor(); c != "#1565c0" {
		t.Errorf("couleur du rappel : %q", c)
	}
	if (Annotation{Kind: AnnotZone}).EffFill() != FillHatch {
		t.Error("remplissage par défaut")
	}
	p := writeSample(t)
	e := edit(t, p)
	hatch := append(ok, Annotation{Kind: AnnotZone, Fill: FillHatch, Points: [][2]float64{{0.1, 0.1}, {0.2, 0.1}, {0.2, 0.2}}})
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &hatch}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"kind: belay", "belay: rappel", "style: double", "color: '#2e7d32'", "fill: teinte", "style: rappel"} {
		if !strings.Contains(out, want) {
			t.Errorf("YAML sans %q :\n%s", want, out)
		}
	}
	if strings.Contains(out, "fill: hachures") {
		t.Errorf("remplissage par défaut écrit :\n%s", out)
	}
}

func TestAnnotationTextStyle(t *testing.T) {
	at, lead := [2]float64{0.4, 0.2}, [2]float64{0.55, 0.4123456}
	a := Annotation{Kind: AnnotText, At: &at, Text: " Relais \n  à 25 m ", Font: "DejaVu Serif", Weight: "regular", Italic: true, Bg: BgOutline, Align: "left", Rotate: -12.34, Leader: &lead}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	if l := a.Lines(); len(l) != 2 || l[1] != "à 25 m" || a.Bold() {
		t.Errorf("lignes %q, gras %v", l, a.Bold())
	}
	p := writeSample(t)
	e := edit(t, p)
	list := []Annotation{a, {Kind: AnnotText, At: &at, Text: "Défauts", Bg: BgLabel, Align: "center", Weight: "bold"}}
	e.Photos = []PhotoEdit{{ID: "main", Annotations: &list}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"text: |-\n", "Relais\n", "à 25 m", "font: DejaVu Serif", "weight: regular", "italic: true", "bg: contour", "align: left", "rotate: -12.3", "leader: [0.55, 0.4123]"} {
		if !strings.Contains(out, want) {
			t.Errorf("YAML sans %q :\n%s", want, out)
		}
	}
	for _, no := range []string{"bg: etiquette", "align: center", "weight: bold"} {
		if strings.Contains(out, no) {
			t.Errorf("valeur par défaut %q écrite :\n%s", no, out)
		}
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Photos[0].Annotations[0]; got.Text != "Relais\nà 25 m" || got.Leader == nil || got.Rotate != -12.3 {
		t.Errorf("relu : %+v", got)
	}
}
