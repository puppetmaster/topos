package grade

import (
	"strings"
	"testing"
)

func TestFrenchParse(t *testing.T) {
	sys, err := Get("french")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		ok   bool
		band string
		unk  bool
	}{
		{"6b+/c", true, "6", false},
		{"5c+/6a", true, "5", false},
		{"7a+/b", true, "7", false},
		{"7a/+", true, "7", false},
		{"?", true, "?", true},
		{"", true, "?", true},
		{"4c+", true, "4", false},
		{"3a+", true, "3", false},
		{"zz", false, "?", true},
		{"6x", false, "?", true},
		{"6b+/zz", false, "?", true},
	}
	for _, c := range cases {
		g, ok := sys.Parse(c.in)
		if ok != c.ok || g.Band != c.band || g.IsUnknown() != c.unk {
			t.Errorf("Parse(%q) = %+v ok=%v ; attendu ok=%v band=%s", c.in, g, ok, c.ok, c.band)
		}
	}
	g, ok := sys.Parse("7a/+")
	if !ok || g.Rank != 700 || g.Band != "7" {
		t.Errorf("Parse(%q) = %+v ok=%v ; attendu le rang de 7a dans la bande 7", "7a/+", g, ok)
	}
}

func TestFrenchOrdering(t *testing.T) {
	sys, _ := Get("french")
	order := []string{"3a", "3a+", "4a", "4c+", "5a", "5c", "5c+", "6a", "6a+", "6b", "6b+", "6c", "7a", "7b+", "9c"}
	prev := -2
	for _, s := range order {
		g, _ := sys.Parse(s)
		if g.Rank <= prev {
			t.Errorf("rang de %s (%d) non croissant (précédent %d)", s, g.Rank, prev)
		}
		prev = g.Rank
	}
	a, _ := sys.Parse("6b+/c")
	b, _ := sys.Parse("6b+")
	if a.Rank != b.Rank {
		t.Errorf("une cotation composée prend le rang de la première : %d != %d", a.Rank, b.Rank)
	}
}

func TestOtherSystems(t *testing.T) {
	u, _ := Get("uiaa")
	if g, ok := u.Parse("VI+"); !ok || g.Band != "6" {
		t.Errorf("uiaa VI+ = %+v %v", g, ok)
	}
	y, _ := Get("yds")
	if g, ok := y.Parse("5.10b"); !ok || g.Band != "6" {
		t.Errorf("yds 5.10b = %+v %v", g, ok)
	}
	if _, err := Get("nope"); err == nil {
		t.Error("système inconnu accepté")
	}
}

// Une cotation acceptée a toujours une bande de Bands (sinon l'histogramme ne la compte pas).
func TestParsedBandInBands(t *testing.T) {
	for _, name := range Names() {
		sys, _ := Get(name)
		bands := map[string]bool{Unknown: true}
		for _, b := range sys.Bands() {
			bands[b] = true
		}
		for _, d := range "123456789" {
			for _, l := range []string{"", "a", "b", "c", "a+", "c+"} {
				in := string(d) + l
				if g, ok := sys.Parse(in); ok && !bands[g.Band] {
					t.Errorf("%s : Parse(%q) accepté, bande %q absente de %v", name, in, g.Band, sys.Bands())
				}
			}
		}
	}
	fr, _ := Get("french")
	if _, ok := fr.Parse("1c"); ok {
		t.Error("french : 1c accepté (pas de bande 1)")
	}
	ft, _ := Get("font")
	if _, ok := ft.Parse("2a"); ok {
		t.Error("font : 2a accepté (pas de bande 2)")
	}
	if g, ok := ft.Parse("6A+"); !ok || g.Band != "6" {
		t.Errorf("font 6A+ = %+v %v", g, ok)
	}
}

// Toute l'échelle de chaque système est lue, dans l'ordre : une cotation courante refusée empêche de construire le topo.
func TestWholeScales(t *testing.T) {
	for name, scale := range map[string]string{
		"uiaa": "I II III- III III+ IV- IV IV+ V- V V+ VI- VI VI+ VII- VII VII+ VIII- VIII VIII+ IX- IX IX+ X- X X+ XI- XI XI+ XII- XII XII+",
		"yds": "5.0 5.1 5.2 5.3 5.4 5.5 5.6 5.7 5.8- 5.8 5.8+ 5.9- 5.9 5.9+ 5.10a 5.10- 5.10b 5.10 5.10c 5.10+ 5.10d 5.11a 5.11- 5.11b 5.11 5.11c 5.11+ 5.11d " +
			"5.12a 5.12 5.12d 5.13a 5.13d 5.14a 5.14d 5.15a 5.15b 5.15 5.15c 5.15d",
		"font": "1 2 3 3+ 4 4+ 5 5+ 6A 6A+ 6B 6B+ 6C 6C+ 7A 7A+ 7B 7B+ 7C 7C+ 8A 8A+ 8B 8B+ 8C 8C+ 9A",
	} {
		sys, _ := Get(name)
		prev := 0 // un rang est toujours positif : la recherche du site écarte les autres
		for _, s := range strings.Fields(scale) {
			g, ok := sys.Parse(s)
			if !ok || g.IsUnknown() || g.Rank <= prev {
				t.Errorf("%s %s : %+v ok=%v, rang attendu au-dessus de %d", name, s, g, ok, prev)
			}
			prev = g.Rank
		}
	}
	for name, in := range map[string][]string{
		"uiaa": {"6+", "vii-", "VI−", "V/V+"}, "yds": {"5.10a/b", "5.9–"}, "font": {"6C/6C+", "7A/B", "7a/+"},
	} {
		sys, _ := Get(name)
		for _, s := range in {
			if g, ok := sys.Parse(s); !ok || g.IsUnknown() {
				t.Errorf("%s : %q refusée", name, s)
			}
		}
	}
	for name, in := range map[string][]string{
		"uiaa": {"XIII", "IIII", "0", "6a"}, "yds": {"5.16", "5.9a", "5.10e", "6a"}, "font": {"6D", "1A", "6A/zz", "/6A"},
	} {
		sys, _ := Get(name)
		for _, s := range in {
			if g, ok := sys.Parse(s); ok {
				t.Errorf("%s : %q acceptée (%+v)", name, s, g)
			}
		}
	}
}

// Cotation double : BandTo est la bande du niveau du dessus, seulement si les deux moitiés sont à cheval sur deux bandes.
func TestBandTo(t *testing.T) {
	for _, c := range []struct{ sys, g, band, to string }{
		{"french", "8c+/9a", "8", "9"}, {"french", "6c / 7a", "6", "7"}, {"french", "6a/b", "6", ""}, {"french", "7a/+", "7", ""},
		{"french", "7a/6c", "7", ""}, {"french", "6c", "6", ""}, {"french", "?", "?", ""},
		{"font", "7C+/8A", "7", "8"}, {"font", "6A/B", "6", ""},
		{"uiaa", "7/7+", "6", "7"}, {"uiaa", "VII/+", "6", "7"}, {"uiaa", "V/V+", "5", ""},
		{"yds", "5.11c/d", "6", "7"}, {"yds", "5.14c/5.14d", "8", "9"}, {"yds", "5.10a/b", "5", "6"}, {"yds", "5.12a/b", "7", ""},
	} {
		sys, err := Get(c.sys)
		if err != nil {
			t.Fatal(err)
		}
		if g, ok := sys.Parse(c.g); !ok || g.Band != c.band || g.BandTo != c.to {
			t.Errorf("%s %s : %q → %q (lisible %v), attendu %q → %q", c.sys, c.g, g.Band, g.BandTo, ok, c.band, c.to)
		}
	}
}
