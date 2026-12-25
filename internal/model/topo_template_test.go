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
	if len(topo.Authors) == 0 || len(topo.CreditedAuthors()) != 0 {
		t.Errorf("auteurs %v, crédités %v : « Votre nom » reste à remplir, sans être publié", topo.Authors, topo.CreditedAuthors())
	}
	topo.Authors = append(topo.Authors, Credit{Role: "Photos", Names: []string{"Your name", "Ana", ""}})
	if got := topo.CreditedAuthors(); len(got) != 1 || got[0].Role != "Photos" || len(got[0].Names) != 1 || got[0].Names[0] != "Ana" {
		t.Errorf("crédits %v, attendu Ana seule", got)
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
