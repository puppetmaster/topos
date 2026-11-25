package model

import (
	"path/filepath"
	"testing"
)

func TestLoadExample(t *testing.T) {
	topo, err := Load(filepath.Join("..", "..", "examples", "bouilland"))
	if err != nil {
		t.Fatal(err)
	}
	// l'exemple évolue (sites, secteurs) : pas de comptage exact
	if len(topo.Sites) == 0 || topo.Slug != "bouilland" {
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
