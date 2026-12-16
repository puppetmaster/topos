package model

import (
	"os"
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
// retirée par un objet vide, intacte avec nil ; refusée invalide ; topo check la contrôle aussi.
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

// topo check : une couverture composée (topo ou site d'un topo autonome) dans un topo encore au format 1.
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
