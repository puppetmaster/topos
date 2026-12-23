package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalized(t *testing.T) {
	dir := demoCopy(t)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	writeFile(t, yml, "format: 5\n"+strings.Replace(string(b), "lang: fr\n", "lang: fr\nlangs: [en]\n", 1))
	writeFile(t, filepath.Join(dir, "i18n", "en.yaml"), "lang: en\ntexts:\n  \"Topo de démonstration\": \"Demo topo\"\n  \"Auteur\": \"Author\"\n")
	writeFile(t, filepath.Join(dir, "sites", "demo", "i18n", "en.yaml"), `lang: en
texts:
  "Mur d'échauffement": "Warm-up wall"
  "Dalle facile aux bonnes prises.": "Easy slab with good holds."
`)
	writeFile(t, filepath.Join(dir, "intro.en.md"), "This topo is a fictitious example.\n")
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if topo.Localized("fr") != topo || topo.Localized("") != topo {
		t.Error("Localized dans la langue principale : pas le topo lui-même")
	}
	en := topo.Localized("en")
	if en.Lang != "en" || en.Title != "Demo topo" || en.Authors[0].Role != "Author" || en.Intro != "This topo is a fictitious example.\n" {
		t.Errorf("topo anglais : lang %q, titre %q, rôle %q, intro %q", en.Lang, en.Title, en.Authors[0].Role, en.Intro)
	}
	if en.Subtitle != topo.Subtitle {
		t.Errorf("sous-titre sans traduction changé : %q", en.Subtitle)
	}
	s, orig := en.Sites[0].Sectors[0], topo.Sites[0].Sectors[0]
	if s.Name != "Warm-up wall" || orig.Name != "Mur d'échauffement" {
		t.Errorf("secteur : %q (original %q)", s.Name, orig.Name)
	}
	var found bool
	for i, r := range s.Routes {
		if orig.Routes[i] == r {
			t.Fatal("voie partagée avec l'original")
		}
		if r.Description == "Easy slab with good holds." {
			found = true
			if orig.Routes[i].Description != "Dalle facile aux bonnes prises." {
				t.Error("voie d'origine modifiée")
			}
		}
	}
	if !found {
		t.Error("description de voie non traduite")
	}
	if en.Sites[0].Name != topo.Sites[0].Name {
		t.Errorf("nom de site sans entrée traduit : %q", en.Sites[0].Name)
	}
	if en.ForSite(en.Sites[0].Slug).Lang != "en" {
		t.Error("ForSite d'un topo traduit : langue perdue")
	}
}

func TestPublishedLangsFileBase(t *testing.T) {
	tp := &Topo{Slug: "demo", Lang: "fr", Langs: []string{"en", "fr", "en", "zz", "EN!"}}
	if got := strings.Join(tp.PublishedLangs(), ","); got != "fr,en" {
		t.Errorf("PublishedLangs = %s (la principale, puis les langues à catalogue, sans doublon)", got)
	}
	if tp.FileBase() != "demo" || tp.Localized("fr").FileBase() != "demo" {
		t.Error("FileBase de la langue principale : le slug")
	}
	en := tp.Localized("en")
	if en.FileBase() != "demo.en" {
		t.Errorf("FileBase anglais = %s", en.FileBase())
	}
	if en.ForSite("x") != nil {
		t.Error("site inconnu")
	}
	tp.Sites = []*Site{{Slug: "alpha", Name: "Alpha"}}
	if got := tp.Localized("en").ForSite("alpha").FileBase(); got != "demo-alpha.en" {
		t.Errorf("FileBase du PDF du site anglais = %s", got)
	}
	if got := tp.ForSite("alpha").FileBase(); got != "demo-alpha" {
		t.Errorf("FileBase du PDF du site = %s", got)
	}
}
