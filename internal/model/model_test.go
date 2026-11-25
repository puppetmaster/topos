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
	if len(topo.Sites[0].Sectors) != 3 || topo.Slug != "bouilland" {
		t.Fatalf("secteurs=%d slug=%s", len(topo.Sites[0].Sectors), topo.Slug)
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
