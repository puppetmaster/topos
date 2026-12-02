package site

import (
	"slices"
	"strings"
	"testing"
)

func TestParseOrientation(t *testing.T) {
	for in, want := range map[string][]string{
		"Ouest": {"w"}, "ouest": {"w"}, "O": {"w"}, "W": {"w"}, "Sud": {"s"}, "Est": {"e"}, "Nord": {"n"},
		"Sud-Est": {"se"}, "sud est": {"se"}, "SE": {"se"}, "Nord-Ouest": {"nw"}, "NO": {"nw"}, "SO": {"sw"}, "south-west": {"sw"},
		"S/SE": {"s", "se"}, "E à SE": {"e", "se"}, "NNE": {"n", "ne"}, "Sud et Ouest": {"s", "w"}, "Ést": {"e"},
		"variable": nil, "": nil, "à l'ombre": nil,
	} {
		if got := parseOrientation(in); !slices.Equal(got, want) {
			t.Errorf("%q : %v, attendu %v", in, got, want)
		}
	}
}

// Rose d'un site : directions des secteurs colorées (opacité selon leur nombre), lettres selon la langue ; nil
// sans orientation reconnue ; petite icône d'un secteur sans lettres.
func TestSiteCompass(t *testing.T) {
	c := siteCompass([]OrientView{{"Sud", 2}, {"Sud-Est", 1}, {"variable", 1}}, 5, "fr")
	if c == nil || c.Known != 3 || c.Total != 5 {
		t.Fatalf("rose : %+v", c)
	}
	svg := string(c.SVG)
	for _, want := range []string{`class="cw on" data-dir="s" style="--o:1.00"`, `class="cw on" data-dir="se" style="--o:0.73"`, `class="cw" data-dir="n"`, `>O</text>`, `aria-label="Sud : 2, Sud-Est : 1"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("manque %q dans %s", want, svg)
		}
	}
	if strings.Count(svg, `class="cw on"`) != 2 {
		t.Errorf("secteurs colorés : %s", svg)
	}
	if siteCompass([]OrientView{{"variable", 2}}, 2, "fr") != nil {
		t.Error("rose sans orientation reconnue")
	}
	if en := string(siteCompass([]OrientView{{"West", 1}}, 1, "en").SVG); !strings.Contains(en, ">W</text>") {
		t.Errorf("anglais : %s", en)
	}
	ic := string(orientIcon("Ouest", "fr"))
	if !strings.Contains(ic, "compass-sm") || strings.Contains(ic, "<text") || !strings.Contains(ic, `data-dir="w" style`) {
		t.Errorf("icône : %s", ic)
	}
	if orientIcon("variable", "fr") != "" {
		t.Error("icône d'une orientation non reconnue")
	}
}
