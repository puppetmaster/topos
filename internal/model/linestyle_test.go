package model

import (
	"os"
	"strings"
	"testing"
)

func TestLineStyleValidate(t *testing.T) {
	for _, c := range []struct {
		s  LineStyle
		ok bool
	}{
		{LineStyle{}, true},
		{LineStyle{Width: 1.5, Dash: DashDashed, Halo: "#1A2b3c"}, true},
		{LineStyle{Dash: DashDotted, Halo: HaloNone}, true},
		{LineStyle{Halo: HaloAuto}, true},
		{LineStyle{Width: 0.2}, false},
		{LineStyle{Width: 3.5}, false},
		{LineStyle{Dash: "zigzag"}, false},
		{LineStyle{Halo: "rouge"}, false},
		{LineStyle{Halo: "#12345"}, false},
	} {
		if err := c.s.Validate(); (err == nil) != c.ok {
			t.Errorf("%+v : %v", c.s, err)
		}
	}
}

// Style d'une photo (line_style) et d'un tracé (line.style) : écrits en flux, relus, retirés vides.
func TestSaveLineStyle(t *testing.T) {
	p := writeSample(t)
	e := edit(t, p)
	e.Routes[0].Line.Style = &LineStyle{Width: 1.5, Dash: DashDashed, Halo: "#000000"}
	e.Photos = []PhotoEdit{{ID: "main", LineStyle: &LineStyle{Width: 0.8, Halo: HaloNone}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{`style: {width: 1.5, dash: dashed, halo: "#000000"}`, "line_style: {width: 0.8, halo: none}"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%q absent :\n%s", want, b)
		}
	}
	s, err := LoadSector(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st := s.Routes[0].Line.Style; st == nil || *st != (LineStyle{1.5, DashDashed, "#000000"}) {
		t.Errorf("relecture tracé : %+v", st)
	}
	if st := s.Photos[0].LineStyle; st == nil || *st != (LineStyle{Width: 0.8, Halo: HaloNone}) {
		t.Errorf("relecture photo : %+v", st)
	}
	// vides : clés retirées ; épaisseur 1 seule : rien à écrire
	e = edit(t, p)
	e.Routes[0].Line.Style = &LineStyle{Width: 1}
	e.Photos = []PhotoEdit{{ID: "main", LineStyle: &LineStyle{}}}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(p); strings.Contains(string(b), "style") {
		t.Errorf("style vide conservé :\n%s", b)
	}
	// invalide : refusé
	e = edit(t, p)
	e.Routes[0].Line.Style = &LineStyle{Dash: "zigzag"}
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("dash inconnu accepté")
	}
}

func TestApplyThemeOverridesLines(t *testing.T) {
	doc := NewThemeDoc("")
	ApplyThemeOverrides(doc.Content[0], ThemeOverrides{Lines: map[string]any{"width": 1.4, "dash": "dotted", "halo": "#112233"}})
	out := encodeTheme(t, doc)
	for _, want := range []string{"lines:", "width: 1.4", "dash: dotted", `halo: "#112233"`} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q :\n%s", want, out)
		}
	}
	ApplyThemeOverrides(doc.Content[0], ThemeOverrides{Lines: map[string]any{"width": nil, "dash": nil, "halo": nil}})
	if out = encodeTheme(t, doc); strings.Contains(out, "lines") {
		t.Errorf("section vide conservée :\n%s", out)
	}
}
