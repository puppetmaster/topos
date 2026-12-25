package model

import (
	"path/filepath"
	"testing"
)

// Un topo neuf n'a ni introduction, ni description ou accès de site : un texte factice partirait tel
// quel dans le PDF et la page web.
func TestNewTopoNoPlaceholderText(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "neuf")
	if _, err := CreateTopo(dir, "Falaise d'essai", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateSite(dir, "Autre site", "", true); err != nil {
		t.Fatal(err)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.Intro != "" {
		t.Errorf("introduction factice : %q", topo.Intro)
	}
	if len(topo.Sites) != 2 {
		t.Fatalf("%d sites, attendu 2", len(topo.Sites))
	}
	for _, s := range topo.Sites {
		if s.Description != "" || s.Approach != "" {
			t.Errorf("site %s : description %q, accès %q", s.Slug, s.Description, s.Approach)
		}
	}
}
