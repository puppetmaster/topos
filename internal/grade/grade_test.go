package grade

import "testing"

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
