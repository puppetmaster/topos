package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Les variantes embarquées : Classique (default) d'abord, chacune avec un nom et une phrase ;
// chacune se charge, valide, et garde les gabarits du thème par défaut.
func TestVariants(t *testing.T) {
	vs := Variants()
	if len(vs) < 3 || vs[0].Name != "default" || vs[0].Label != "Classique" {
		t.Fatalf("variantes : %+v", vs)
	}
	for _, v := range vs {
		if v.Label == "" || v.Description == "" {
			t.Errorf("%s : nom ou description manquant", v.Name)
		}
		th, err := Load(t.TempDir(), v.Name, false)
		if err != nil {
			t.Fatalf("%s : %v", v.Name, err)
		}
		if _, err := th.ReadFile("typst/topo.typ"); err != nil {
			t.Errorf("%s : gabarit absent : %v", v.Name, err)
		}
		_ = th.Close()
	}
	th, err := Load(t.TempDir(), "sobre", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Fonts.Title != "Open Sans" || th.PDF.Corners != 0 || th.PDF.Titles != "plain" || th.PDF.Scale != 1 || th.Colors.Bands["6"].BG == "" {
		t.Errorf("sobre : %+v %+v", th.Fonts, th.PDF)
	}
	def, _ := Defaults()
	if p := def.PDF; p.Scale != 1 || p.Margin != 12 || p.Corners != 4.5 || p.Titles != "plain" || p.Footer != "pages" {
		t.Errorf("défauts : %+v", p)
	}
	if IsVariant("default") || IsVariant("") || IsVariant("../default") || !IsVariant("compact") {
		t.Error("IsVariant")
	}
}

// Un thème local se pose sur sa base (clé base) : la base donne ses valeurs, le thème local
// les surcharge ; une base inconnue est refusée.
func TestLocalThemeBase(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) {
		if err := os.MkdirAll(filepath.Join(dir, "theme"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "theme", "theme.yaml"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base: compact\npdf:\n  margin: 15\ncolors:\n  accent: \"#123456\"\n")
	th, err := Load(dir, "theme", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Base != "compact" || th.PDF.Scale != 0.88 || th.PDF.Titles != "band" || th.PDF.Margin != 15 || th.Colors.Accent != "#123456" {
		t.Errorf("base compact : %+v %+v", th.Base, th.PDF)
	}
	_ = th.Close()
	if d, err := FromYAML([]byte("base: sobre\ntext:\n  grade: 1.2\n")); err != nil || d.Fonts.Title != "Open Sans" || d.Text.Grade != 1.2 {
		t.Errorf("FromYAML avec base : %v %+v", err, d)
	}
	write("base: inconnu\n")
	if _, err := Load(dir, "theme", false); err == nil || !strings.Contains(err.Error(), "base \"inconnu\"") {
		t.Errorf("base inconnue : %v", err)
	}
}

// Bornes et choix de pdf.
func TestPDFStyleValidate(t *testing.T) {
	ok := PDFStyle{Scale: 1, Margin: 12, Corners: 4.5, Titles: "rule", Footer: "pages"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*PDFStyle){
		func(p *PDFStyle) { p.Scale = 0.5 }, func(p *PDFStyle) { p.Scale = 2 },
		func(p *PDFStyle) { p.Margin = 3 }, func(p *PDFStyle) { p.Margin = 40 },
		func(p *PDFStyle) { p.Corners = -1 }, func(p *PDFStyle) { p.Corners = 9 },
		func(p *PDFStyle) { p.IllustrationCorners = -0.5 }, func(p *PDFStyle) { p.IllustrationCorners = 8.5 },
		func(p *PDFStyle) { p.Titles = "fancy" }, func(p *PDFStyle) { p.Footer = "" },
	} {
		p := ok
		bad(&p)
		if p.Validate() == nil {
			t.Errorf("accepté : %+v", p)
		}
	}
	if th, err := FromYAML([]byte("pdf:\n  illustration_corners: 3\n")); err != nil || th.PDF.IllustrationCorners != 3 || th.PDF.Corners != 4.5 {
		t.Errorf("illustration_corners : %v %+v", err, th)
	}
	if _, err := FromYAML([]byte("pdf:\n  titles: wavy\n")); err == nil {
		t.Error("theme.yaml avec pdf.titles inconnu accepté")
	}
}
