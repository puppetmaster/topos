package model

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverDesignValidate(t *testing.T) {
	ok := &CoverDesign{Focus: []float64{0.2, 1}, Color: "#1F6FB5", Texts: []CoverText{
		{Text: "Titre\nsur deux lignes", X: 0.5, Y: 0.1, Size: 12, Font: "Abril Fatface", Align: "left", Color: "#ffffff", Outline: "#000000"},
		{Text: "x", X: 0, Y: 1, W: 0.05, Size: 0.5}, {Text: "y", X: 1, Y: 0, W: 1, Size: 40},
	}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valide : %v", err)
	}
	if err := (*CoverDesign)(nil).Validate(); err != nil {
		t.Errorf("absente : %v", err)
	}
	txt := func(f func(*CoverText)) *CoverDesign {
		c := CoverText{Text: "T", X: 0.5, Y: 0.5, Size: 10}
		f(&c)
		return &CoverDesign{Texts: []CoverText{c}}
	}
	for name, d := range map[string]*CoverDesign{
		"cadrage à trois valeurs": {Focus: []float64{0.1, 0.2, 0.3}},
		"cadrage hors page":       {Focus: []float64{-0.1, 0.5}},
		"fond illisible":          {Color: "bleu"},
		"texte vide":              txt(func(c *CoverText) { c.Text = "  " }),
		"x hors page":             txt(func(c *CoverText) { c.X = 1.2 }),
		"largeur trop petite":     txt(func(c *CoverText) { c.W = 0.01 }),
		"taille nulle":            txt(func(c *CoverText) { c.Size = 0 }),
		"taille énorme":           txt(func(c *CoverText) { c.Size = 41 }),
		"alignement":              txt(func(c *CoverText) { c.Align = "justify" }),
		"couleur":                 txt(func(c *CoverText) { c.Color = "#fff" }),
		"contour":                 txt(func(c *CoverText) { c.Outline = "red" }),
		"police":                  txt(func(c *CoverText) { c.Font = "a\"b" }),
		"contrôle":                txt(func(c *CoverText) { c.Text = "a\x07" }),
		"trop long":               txt(func(c *CoverText) { c.Text = strings.Repeat("é", MaxCoverTextLen+1) }),
	} {
		if err := d.Validate(); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	many := &CoverDesign{}
	for range MaxCoverTexts + 1 {
		many.Texts = append(many.Texts, CoverText{Text: "t", Size: 5})
	}
	if many.Validate() == nil {
		t.Error("trop de textes acceptés")
	}
}

// Couverture composée : écrite dans topo.yaml (un texte par ligne, valeurs par défaut omises), relue,
// retirée par un objet vide, intacte avec nil ; refusée invalide ; croquis check la contrôle aussi.
func TestSaveCoverDesign(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\ncover_title: false\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	d := &CoverDesign{Focus: []float64{0.5, 0.5}, Texts: []CoverText{{Text: "Mon topo", X: 0.5, Y: 0.123456, Size: 12.345, Font: " Kalam ", Bold: true, Align: "center", Color: "#FFFFFF"}}}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: d}, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dir + "/topo.yaml")
	want := "cover_design:\n  texts:\n    - {text: Mon topo, x: 0.5, \"y\": 0.1235, size: 12.35, font: Kalam, bold: true}\n"
	if !strings.Contains(string(b), want) || strings.Contains(string(b), "cover_title") || strings.Contains(string(b), "focus") {
		t.Errorf("topo.yaml :\n%s\nattendu :\n%s", b, want)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c := tp.CoverDesign; c == nil || len(c.Texts) != 1 || c.Texts[0].Font != "Kalam" || !c.Texts[0].Bold {
		t.Fatalf("relue : %+v", c)
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T2", CoverTitle: true}, 0); err != nil { // nil : inchangée
		t.Fatal(err)
	}
	if tp, _ = Load(dir); tp.CoverDesign == nil {
		t.Error("nil a retiré la couverture")
	}
	bad := &CoverDesign{Texts: []CoverText{{Text: "x", Size: 99}}}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: bad}, 0); err == nil {
		t.Error("couverture invalide enregistrée")
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: &CoverDesign{}}, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(dir + "/topo.yaml"); strings.Contains(string(b), "cover_design") {
		t.Errorf("objet vide : clé gardée\n%s", b)
	}
	// site : même écriture ; check signale une couverture invalide écrite à la main
	st := tp.Sites[0]
	if _, err := SaveSite(dir, st, SiteEdit{Name: "S", CoverDesign: &CoverDesign{Color: "#112233"}}, 0); err != nil {
		t.Fatal(err)
	}
	if tp, _ = Load(dir); tp.Sites[0].CoverDesign == nil || tp.Sites[0].CoverDesign.Color != "#112233" {
		t.Fatalf("site : %+v", tp.Sites[0].CoverDesign)
	}
	if err := os.WriteFile(st.Path, []byte("name: S\ncover_design: {texts: [{text: a, x: 3, \"y\": 0, size: 5}]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tp, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, is := range tp.Check() {
		found = found || (!is.Warning && strings.Contains(is.Msg, "cover_design"))
	}
	if !found {
		t.Errorf("check : couverture invalide non signalée : %v", tp.Check())
	}
}

func hasIssue(is []Issue, sub string) bool {
	for _, i := range is {
		if strings.Contains(i.Msg, sub) {
			return true
		}
	}
	return false
}

// croquis check : une couverture composée (topo ou site d'un topo autonome) dans un topo encore au format 1.
func TestCheckCoverDesignFormat(t *testing.T) {
	site := "name: S\ncover_design: {color: \"#112233\"}\n"
	for topoYAML, want := range map[string]bool{"title: T\n": true, "format: 2\ntitle: T\n": false} {
		dir := tree(t, map[string]string{"topo.yaml": topoYAML, "sites/s/site.yaml": site, "sites/s/sectors/01-a.yaml": sec("A")})
		tp, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := hasIssue(tp.Check(), "format: 2"); got != want {
			t.Errorf("%q : signalé %v, attendu %v (%v)", topoYAML, got, want, tp.Check())
		}
	}
}

func TestCoverShapesValidate(t *testing.T) {
	ok := &CoverDesign{Shapes: []CoverShape{
		{Kind: "rect", X: -0.1, Y: 0.2, W: 1.2, H: 0.3, Fill: "#000000", Opacity: 0.4, Radius: 2},
		{Kind: "ellipse", X: 0.7, Y: -0.05, W: 0.4, H: 0.3, Stroke: "#ffffff", Width: 0.5, Front: true},
		{Kind: "line", Points: [][2]float64{{0.1, 0.9}, {0.6, 0.8}}, Stroke: "#f1d750", Width: 0.6, Arrow: true},
		{Kind: "path", Points: [][2]float64{{0.1, 0.6}, {0.2, 0.7}, {0.3, 0.6}}, Stroke: "#ffffff", Width: 0.4},
	}}
	if err := ok.Validate(); err != nil || ok.Empty() {
		t.Fatalf("valide : %v", err)
	}
	line := func(f func(*CoverShape)) *CoverDesign {
		sh := CoverShape{Kind: "line", Points: [][2]float64{{0, 0}, {1, 1}}, Stroke: "#ffffff", Width: 1}
		f(&sh)
		return &CoverDesign{Shapes: []CoverShape{sh}}
	}
	for name, d := range map[string]*CoverDesign{
		"sorte inconnue":       line(func(s *CoverShape) { s.Kind = "star" }),
		"trait à trois points": line(func(s *CoverShape) { s.Points = append(s.Points, [2]float64{0.5, 0.5}) }),
		"tracé d'un point":     line(func(s *CoverShape) { s.Kind = "path"; s.Points = s.Points[:1] }),
		"trait invisible":      line(func(s *CoverShape) { s.Width = 0 }),
		"trait rempli":         line(func(s *CoverShape) { s.Fill = "#000000" }),
		"point loin":           line(func(s *CoverShape) { s.Points[1] = [2]float64{2, 0} }),
		"épaisseur":            line(func(s *CoverShape) { s.Width = 6 }),
		"opacité":              line(func(s *CoverShape) { s.Opacity = 0.01 }),
		"couleur":              line(func(s *CoverShape) { s.Stroke = "blanc" }),
		"rectangle vide":       {Shapes: []CoverShape{{Kind: "rect", W: 0.2, H: 0.2}}},
		"rectangle plat":       {Shapes: []CoverShape{{Kind: "rect", W: 0, H: 0.2, Fill: "#000000"}}},
		"rectangle à points":   {Shapes: []CoverShape{{Kind: "rect", W: 0.2, H: 0.2, Fill: "#000000", Points: [][2]float64{{0, 0}}}}},
	} {
		if err := d.Validate(); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	many := &CoverDesign{Shapes: make([]CoverShape, MaxCoverShapes+1)}
	for i := range many.Shapes {
		many.Shapes[i] = CoverShape{Kind: "rect", W: 0.1, H: 0.1, Fill: "#000000"}
	}
	if many.Validate() == nil {
		t.Error("trop de formes acceptées")
	}
	pts := make([][2]float64, MaxCoverPoints+1)
	if (&CoverDesign{Shapes: []CoverShape{{Kind: "path", Points: pts, Stroke: "#ffffff", Width: 1}}}).Validate() == nil {
		t.Error("trop de points acceptés")
	}
}

// Les formes s'écrivent une par ligne, arrondies, l'opacité pleine omise.
func TestSaveCoverShapes(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	d := &CoverDesign{Shapes: []CoverShape{
		{Kind: "path", Points: [][2]float64{{0.123456, 0.5}, {0.2, 0.654321}}, Stroke: "#FFFFFF", Width: 0.4567, Opacity: 1},
		{Kind: "rect", X: 0.1, Y: 0.2, W: 0.3, H: 0.4, Fill: "#000000", Opacity: 0.4, Front: true},
	}}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: d}, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dir + "/topo.yaml")
	for _, want := range []string{
		"    - {kind: path, points: [[0.1235, 0.5], [0.2, 0.6543]], stroke: '#ffffff', width: 0.46}\n",
		"    - {kind: rect, x: 0.1, \"y\": 0.2, w: 0.3, h: 0.4, fill: '#000000', opacity: 0.4, front: true}\n",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manque %q :\n%s", want, b)
		}
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sh := tp.CoverDesign.Shapes; len(sh) != 2 || sh[0].Points[1] != [2]float64{0.2, 0.6543} || !sh[1].Front {
		t.Errorf("relues : %+v", sh)
	}
}

// Images posées : validées, vérifiées à l'enregistrement (fichier présent), résolues au chargement.
func TestCoverImageShapes(t *testing.T) {
	img := CoverShape{Kind: "image", File: "images/logo.png", X: 0.1, Y: 0.1, W: 0.3, H: 0.2}
	if err := (&CoverDesign{Shapes: []CoverShape{img}}).Validate(); err != nil {
		t.Fatalf("valide : %v", err)
	}
	for name, f := range map[string]func(*CoverShape){
		"sans fichier":  func(s *CoverShape) { s.File = "" },
		"pas une image": func(s *CoverShape) { s.File = "images/a.pdf" },
		"remplie":       func(s *CoverShape) { s.Fill = "#000000" },
		"taille nulle":  func(s *CoverShape) { s.W = 0 },
	} {
		c := img
		f(&c)
		if (&CoverDesign{Shapes: []CoverShape{c}}).Validate() == nil {
			t.Errorf("%s : acceptée", name)
		}
	}
	var png1 bytes.Buffer
	if err := png.Encode(&png1, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "images/logo.png": png1.String(), "sites/s/site.yaml": "name: S\n",
		"sites/s/images/s.png": png1.String(), "sites/s/sectors/01-a.yaml": sec("A")})
	missing := img
	missing.File = "images/absent.png"
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: &CoverDesign{Shapes: []CoverShape{missing}}}, 0); err == nil {
		t.Error("image absente enregistrée")
	}
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, CoverDesign: &CoverDesign{Shapes: []CoverShape{img}}}, 0); err != nil {
		t.Fatal(err)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sh := tp.CoverDesign.Shapes[0]; sh.Abs != filepath.Join(dir, "images", "logo.png") {
		t.Errorf("topo : %q", sh.Abs)
	}
	si := img
	si.File = "images/s.png" // relative au dossier du site
	if _, err := SaveSite(dir, tp.Sites[0], SiteEdit{Name: "S", CoverDesign: &CoverDesign{Shapes: []CoverShape{si}}}, 0); err != nil {
		t.Fatal(err)
	}
	if tp, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	if sh := tp.Sites[0].CoverDesign.Shapes[0]; sh.Abs != filepath.Join(dir, "sites", "s", "images", "s.png") {
		t.Errorf("site : %q", sh.Abs)
	}
	// une image hors du dossier est refusée au chargement
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("format: 2\ntitle: T\ncover_design: {shapes: [{kind: image, file: ../x.png, x: 0, \"y\": 0, w: 0.1, h: 0.1}]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("image hors du topo acceptée")
	}
}
