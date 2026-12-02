package model

import (
	"path/filepath"
	"testing"
)

func TestLoadExample(t *testing.T) {
	topo, err := Load(filepath.Join("..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	// l'exemple évolue (sites, secteurs) : pas de comptage exact
	if len(topo.Sites) == 0 || topo.Slug == "" {
		t.Fatalf("sites=%d slug=%s", len(topo.Sites), topo.Slug)
	}
	for _, s := range topo.Sites {
		if len(s.Sectors) == 0 {
			t.Errorf("site %s sans secteur", s.Slug)
		}
	}
	for _, is := range topo.Check() {
		if !is.Warning {
			t.Errorf("%s", is)
		}
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Les enfants rois": "les-enfants-rois", "TD-": "td", "Côte-d'Or": "cote-dor", "01-Été": "01-ete"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q)=%q want %q", in, got, want)
		}
	}
}

func TestWithoutDrafts(t *testing.T) {
	a, b := &Site{Name: "A", Slug: "a"}, &Site{Name: "B", Slug: "b", Draft: true}
	tp := &Topo{Title: "T", Sites: []*Site{a, b}}
	if !tp.MultiSite() {
		t.Fatal("deux sites")
	}
	p, err := tp.WithoutDrafts()
	if err != nil || len(p.Sites) != 1 || p.Sites[0] != a || len(p.DraftSites) != 1 || p.DraftSites[0] != b || !p.MultiSite() {
		t.Fatalf("publié : %+v, %v", p, err)
	}
	if len(tp.Sites) != 2 || tp.DraftSites != nil {
		t.Error("topo d'origine modifié")
	}
	if one := p.ForSite("a"); one.MultiSite() || one.DraftSites != nil {
		t.Error("PDF d'un site seul : sans sites en construction")
	}
	if q, _ := (&Topo{Sites: []*Site{a}}).WithoutDrafts(); q == nil || len(q.Sites) != 1 {
		t.Error("sans brouillon : topo inchangé")
	}
	if _, err := (&Topo{Title: "T", Sites: []*Site{b}}).WithoutDrafts(); err == nil {
		t.Error("tous en construction : erreur attendue")
	}
}
