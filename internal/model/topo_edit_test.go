package model

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const richTopo = `# en-tête
title: Bouilland   # titre
subtitle: Falaise
date: 2025-10
lang: fr
grading: french
theme: default
cover: images/cover.jpg
panorama:
  image: images/pano.jpg
  caption: Vue   # légende
location: { lat: 47.10, lon: 4.78 }   # approximatif
authors:
  # auteur
  - { role: Auteur, names: [Jean] }
  - { role: Photos, names: [Anne, Luc] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }
cover_title: false   # déjà dans l'image
sectors:
  - 01-a.yaml
`

func jpg(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func topoFixture(t *testing.T, yml string) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"images", "sectors"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w := func(rel string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, rel), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("topo.yaml", []byte(yml))
	w("intro.md", []byte("Bonjour\n"))
	w("sectors/01-a.yaml", []byte("name: A\nroutes:\n  - num: \"1\"\n    name: V\n    grade: 6a\n"))
	for _, f := range []string{"cover.jpg", "pano.jpg", "new.jpg", "other.jpg"} {
		w("images/"+f, jpg(t))
	}
	return dir
}

// baseEdit reproduit l'état de richTopo : la sauvegarde sans changement ne doit rien modifier.
func baseEdit() TopoEdit {
	return TopoEdit{
		Title: "Bouilland", Subtitle: "Falaise", Date: "2025-10", Lang: "fr", Grading: "french",
		Cover: "images/cover.jpg", CoverTitle: false,
		Panorama: &Panorama{Image: "images/pano.jpg", Caption: "Vue"},
		Location: &Location{Lat: 47.10, Lon: 4.78},
		Authors:  []CreditEdit{{0, "Auteur", []string{"Jean"}}, {1, "Photos", []string{"Anne", "Luc"}}},
		License:  "CC BY-NC-SA 4.0", PDFPaper: "a4", PDFOrientation: "landscape",
	}
}

func readTopo(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSaveTopoNoChangeKeepsFile(t *testing.T) {
	dir := topoFixture(t, richTopo)
	before := readTopo(t, dir)
	st, _ := os.Stat(filepath.Join(dir, "topo.yaml"))
	mt, err := SaveTopo(dir, baseEdit(), st.ModTime().UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	if after := readTopo(t, dir); after != before {
		t.Errorf("fichier modifié sans changement :\n%s", after)
	}
	if mt != st.ModTime().UnixNano() {
		t.Error("date de modification changée")
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml.bak")); err == nil {
		t.Error(".bak créé sans écriture")
	}
}

func TestSaveTopoFieldRoundTrips(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TopoEdit)
		want   []string // présents
		absent []string
	}{
		{"title", func(e *TopoEdit) { e.Title = "Nouveau" }, []string{"title: Nouveau   # titre", "# en-tête"}, nil},
		{"subtitle", func(e *TopoEdit) { e.Subtitle = "" }, nil, []string{"subtitle"}},
		{"date", func(e *TopoEdit) { e.Date = "2026-03-05" }, []string{"2026-03-05"}, []string{"2025-10"}},
		{"lang en", func(e *TopoEdit) { e.Lang = "en" }, []string{"lang: en"}, nil},
		{"grading", func(e *TopoEdit) { e.Grading = "yds" }, []string{"grading: yds"}, nil},
		{"cover", func(e *TopoEdit) { e.Cover = "images/new.jpg" }, []string{"cover: images/new.jpg"}, []string{"cover.jpg"}},
		{"cover removed", func(e *TopoEdit) { e.Cover = "" }, nil, []string{"cover:"}},
		{"cover_title default removes key", func(e *TopoEdit) { e.CoverTitle = true }, nil, []string{"cover_title"}},
		{"panorama caption", func(e *TopoEdit) { e.Panorama.Caption = "Autre" }, []string{"caption: Autre   # légende"}, nil},
		{"panorama removed", func(e *TopoEdit) { e.Panorama = nil }, nil, []string{"panorama", "pano.jpg"}},
		{"location", func(e *TopoEdit) { e.Location = &Location{Lat: 45.5, Lon: -1.25} }, []string{"lat: 45.5", "lon: -1.25", "# approximatif"}, nil},
		{"location removed", func(e *TopoEdit) { e.Location = nil }, nil, []string{"location"}},
		{"license", func(e *TopoEdit) { e.License = "Tous droits réservés" }, []string{"license: Tous droits réservés"}, nil},
		{"license removed", func(e *TopoEdit) { e.License = "" }, nil, []string{"license"}},
		{"paper", func(e *TopoEdit) { e.PDFPaper = "a5"; e.PDFOrientation = "portrait" }, []string{"paper: a5", "orientation: portrait"}, nil},
		{"authors reorder keeps comment", func(e *TopoEdit) { e.Authors[0], e.Authors[1] = e.Authors[1], e.Authors[0] }, []string{"# auteur", "role: Photos"}, nil},
		{"authors add", func(e *TopoEdit) {
			e.Authors = append(e.Authors, CreditEdit{-1, "Relecture", []string{"Zoé"}})
		}, []string{"role: Relecture", "names: [Zoé]"}, nil},
		{"authors names edit", func(e *TopoEdit) { e.Authors[1].Names = []string{"Anne"} }, []string{"names: [Anne]"}, []string{"Luc"}},
		{"authors removed", func(e *TopoEdit) { e.Authors = nil }, nil, []string{"authors", "# auteur"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := topoFixture(t, richTopo)
			e := baseEdit()
			c.mutate(&e)
			if _, err := SaveTopo(dir, e, 0); err != nil {
				t.Fatal(err)
			}
			out := readTopo(t, dir)
			// yaml.v3 normalise les blancs (« x   # c » -> « x # c », « { a } » -> « {a} ») : on les ignore
			nb := func(s string) string { return strings.ReplaceAll(s, " ", "") }
			for _, w := range c.want {
				if !strings.Contains(nb(out), nb(w)) {
					t.Errorf("manque %q :\n%s", w, out)
				}
			}
			for _, a := range c.absent {
				if strings.Contains(nb(out), nb(a)) {
					t.Errorf("devrait être absent %q :\n%s", a, out)
				}
			}
			// toujours : clés non éditées, commentaire d'en-tête et chargeable
			for _, k := range []string{"theme: default", "intro: intro.md", "sectors:", "- 01-a.yaml"} {
				if !strings.Contains(nb(out), nb(k)) {
					t.Errorf("clé non touchée perdue %q :\n%s", k, out)
				}
			}
			if _, err := Load(dir); err != nil {
				t.Errorf("rechargement : %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(dir, "topo.yaml.bak")); err != nil {
				t.Error(".bak absent")
			}
		})
	}
}

func TestSaveTopoValidation(t *testing.T) {
	bad := map[string]func(*TopoEdit){
		"date":        func(e *TopoEdit) { e.Date = "2025-13" },
		"date jour":   func(e *TopoEdit) { e.Date = "2025-02-30" },
		"date texte":  func(e *TopoEdit) { e.Date = "octobre" },
		"lat":         func(e *TopoEdit) { e.Location = &Location{Lat: 91, Lon: 0} },
		"lon":         func(e *TopoEdit) { e.Location = &Location{Lat: 0, Lon: -181} },
		"grading":     func(e *TopoEdit) { e.Grading = "klingon" },
		"lang":        func(e *TopoEdit) { e.Lang = "de" },
		"paper":       func(e *TopoEdit) { e.PDFPaper = "a3" },
		"orientation": func(e *TopoEdit) { e.PDFOrientation = "carré" },
		"titre vide":  func(e *TopoEdit) { e.Title = "  " },
		"titre long":  func(e *TopoEdit) { e.Title = strings.Repeat("x", MaxTitle+1) },
		"titre ligne": func(e *TopoEdit) { e.Title = "a\nb" },
		"rôle vide":   func(e *TopoEdit) { e.Authors[0].Role = "" },
		"sans nom":    func(e *TopoEdit) { e.Authors[0].Names = nil },
		"nom vide":    func(e *TopoEdit) { e.Authors[0].Names = []string{" "} },
		"orig":        func(e *TopoEdit) { e.Authors[0].Orig = 9 },
		"orig double": func(e *TopoEdit) { e.Authors[1].Orig = 0 },
		"légende seule": func(e *TopoEdit) {
			e.Panorama = &Panorama{Caption: "x"}
		},
		"cover absente":    func(e *TopoEdit) { e.Cover = "images/nope.jpg" },
		"cover hors":       func(e *TopoEdit) { e.Cover = "../x.jpg" },
		"cover absolue":    func(e *TopoEdit) { e.Cover = "/etc/passwd.jpg" },
		"cover extension":  func(e *TopoEdit) { e.Cover = "topo.yaml" },
		"panorama absente": func(e *TopoEdit) { e.Panorama.Image = "images/nope.png" },
	}
	for name, mut := range bad {
		t.Run(name, func(t *testing.T) {
			dir := topoFixture(t, richTopo)
			before := readTopo(t, dir)
			e := baseEdit()
			mut(&e)
			_, err := SaveTopo(dir, e, 0)
			var ie *InvalidError
			if !errors.As(err, &ie) {
				t.Fatalf("erreur %v (%T) ; attendu InvalidError", err, err)
			}
			if readTopo(t, dir) != before {
				t.Error("fichier modifié par une requête refusée")
			}
		})
	}
}

func TestSaveTopoCoverSymlinkEscape(t *testing.T) {
	dir := topoFixture(t, richTopo)
	outside := filepath.Join(t.TempDir(), "o.jpg")
	_ = os.WriteFile(outside, jpg(t), 0o644)
	if err := os.Symlink(outside, filepath.Join(dir, "images", "link.jpg")); err != nil {
		t.Fatal(err)
	}
	e := baseEdit()
	e.Cover = "images/link.jpg"
	if _, err := SaveTopo(dir, e, 0); err == nil {
		t.Fatal("couverture hors du topo acceptée")
	}
}

func TestSaveTopoConflict(t *testing.T) {
	dir := topoFixture(t, richTopo)
	st, _ := os.Stat(filepath.Join(dir, "topo.yaml"))
	_, err := SaveTopo(dir, baseEdit(), st.ModTime().UnixNano()+1)
	if !errors.Is(err, ErrConflict) {
		t.Errorf("attendu ErrConflict : %v", err)
	}
	var ie *InvalidError
	if errors.As(err, &ie) {
		t.Error("un conflit n'est pas une erreur de validation")
	}
}

func TestSaveTopoIntro(t *testing.T) {
	dir := topoFixture(t, richTopo)
	ip := filepath.Join(dir, "intro.md")
	st, _ := os.Stat(ip)
	e := baseEdit()
	e.Intro = &IntroEdit{Text: "Nouveau [lien](https://x.org)\r\nsuite", ModTime: st.ModTime().UnixNano()}
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ip); string(b) != "Nouveau [lien](https://x.org)\nsuite\n" {
		t.Errorf("intro : %q", b)
	}
	if b, _ := os.ReadFile(ip + ".bak"); string(b) != "Bonjour\n" {
		t.Errorf(".bak : %q", b)
	}
	if got := readTopo(t, dir); got != richTopo {
		t.Errorf("topo.yaml touché par une simple modification d'intro :\n%s", got)
	}
	// conflit sur le fichier d'introduction
	e.Intro = &IntroEdit{Text: "x", ModTime: st.ModTime().UnixNano()}
	if _, err := SaveTopo(dir, e, 0); !errors.Is(err, ErrConflict) {
		t.Errorf("attendu ErrConflict : %v", err)
	}
	// trop long
	e.Intro = &IntroEdit{Text: strings.Repeat("x", MaxIntroBytes+1)}
	if _, err := SaveTopo(dir, e, 0); err == nil {
		t.Error("introduction trop longue acceptée")
	}
}

func TestSaveTopoIntroCreatesFileAndKey(t *testing.T) {
	yml := strings.Replace(richTopo, "intro: intro.md\n", "", 1)
	dir := topoFixture(t, yml)
	e := baseEdit()
	e.Intro = &IntroEdit{Text: "Salut"}
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	// intro.md existe déjà (non référencé) : un nom libre est choisi, l'existant intact
	if b, _ := os.ReadFile(filepath.Join(dir, "intro.md")); string(b) != "Bonjour\n" {
		t.Errorf("intro.md existant écrasé : %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "intro-2.md")); string(b) != "Salut\n" {
		t.Errorf("intro-2.md : %q", b)
	}
	if out := readTopo(t, dir); !strings.Contains(out, "intro: intro-2.md") {
		t.Errorf("clé intro absente :\n%s", out)
	}
	tp, err := Load(dir)
	if err != nil || tp.Intro != "Salut\n" {
		t.Errorf("rechargement : %v %q", err, tp.Intro)
	}
	// texte vide sans fichier : rien n'est créé
	dir = topoFixture(t, yml)
	_ = os.Remove(filepath.Join(dir, "intro.md"))
	e.Intro = &IntroEdit{Text: "  \n"}
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "intro.md")); err == nil {
		t.Error("fichier vide créé")
	}
}

func TestSaveTopoIntroSymlinkNotFollowed(t *testing.T) {
	for _, name := range []string{"outside", "inside"} {
		t.Run(name, func(t *testing.T) {
			dir := topoFixture(t, richTopo)
			victim := filepath.Join(t.TempDir(), "victim.md")
			if name == "inside" {
				victim = filepath.Join(dir, "real.md")
			}
			if err := os.WriteFile(victim, []byte("intact"), 0o644); err != nil {
				t.Fatal(err)
			}
			ip := filepath.Join(dir, "intro.md")
			_ = os.Remove(ip)
			if err := os.Symlink(victim, ip); err != nil {
				t.Fatal(err)
			}
			e := baseEdit()
			e.Intro = &IntroEdit{Text: "pwned"}
			_, err := SaveTopo(dir, e, 0)
			var ie *InvalidError
			if !errors.As(err, &ie) {
				t.Errorf("attendu InvalidError : %v", err)
			}
			if b, _ := os.ReadFile(victim); string(b) != "intact" {
				t.Errorf("cible du lien écrite : %q", b)
			}
		})
	}
}

func TestSaveTopoIntroBakSymlinkNotFollowed(t *testing.T) {
	dir := topoFixture(t, richTopo)
	victim := filepath.Join(t.TempDir(), "rc")
	_ = os.WriteFile(victim, []byte("intact"), 0o644)
	if err := os.Symlink(victim, filepath.Join(dir, "intro.md.bak")); err != nil {
		t.Fatal(err)
	}
	e := baseEdit()
	e.Intro = &IntroEdit{Text: "autre"}
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf(".bak lien suivi : %q", b)
	}
}

func TestSaveTopoIntroNotYAMLFile(t *testing.T) {
	dir := topoFixture(t, strings.Replace(richTopo, "intro: intro.md", "intro: topo.yaml", 1))
	e := baseEdit()
	e.Intro = &IntroEdit{Text: "x"}
	if _, err := SaveTopo(dir, e, 0); err == nil {
		t.Error("écriture de l'introduction dans topo.yaml acceptée")
	}
}

func TestGradeImpactAndLicense(t *testing.T) {
	dir := topoFixture(t, richTopo)
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sysFr := tp.System
	if gi := tp.GradeImpact(sysFr); gi.Total != 1 || gi.Unreadable != 0 {
		t.Errorf("même système : %+v", gi)
	}
	if LicenseURL("CC BY-NC-SA 4.0") != "https://creativecommons.org/licenses/by-nc-sa/4.0/" ||
		LicenseURL("cc by 4.0") != "https://creativecommons.org/licenses/by/4.0/" || LicenseURL("Tous droits réservés") != "" ||
		LicenseURL("CC javascript:alert(1) 4.0") != "" {
		t.Error("LicenseURL")
	}
	if !ValidDate("") || !ValidDate("2025-10") || !ValidDate("2024-02-29") || ValidDate("2025-02-29") || ValidDate("25-10") {
		t.Error("ValidDate")
	}
}

// Une clé réglée à sa valeur par défaut est retirée ; réglée à une valeur effective
// inchangée, elle n'est pas touchée.
func TestSaveTopoDefaultsRemoveKeys(t *testing.T) {
	yml := strings.NewReplacer("lang: fr", "lang: en", "grading: french", "grading: yds",
		"pdf: { paper: a4, orientation: landscape }", "pdf:\n  paper: a5   # petit\n  orientation: portrait").Replace(richTopo)
	dir := topoFixture(t, yml)
	e := baseEdit()
	e.Lang, e.Grading, e.PDFPaper, e.PDFOrientation = "", "french", "a4", "landscape"
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	out := readTopo(t, dir)
	for _, k := range []string{"lang:", "grading:", "pdf:", "paper", "orientation:", "petit"} {
		if strings.Contains(out, k) {
			t.Errorf("%q devrait être retiré :\n%s", k, out)
		}
	}
	// pdf partiel : seule la clé non défaut reste
	dir = topoFixture(t, yml)
	e.PDFPaper, e.PDFOrientation = "a4", "portrait"
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	out = readTopo(t, dir)
	if strings.Contains(out, "paper") || !strings.Contains(out, "orientation: portrait") {
		t.Errorf("pdf partiel :\n%s", out)
	}
}

// Bannière du site web : écrite, relue, gardée quand nil, refusée si l'image manque, retirée par "".
func TestSaveTopoBanner(t *testing.T) {
	dir := topoFixture(t, richTopo)
	str := func(s string) *string { return &s }
	e := baseEdit()
	e.Banner = str("images/pano.jpg")
	if _, err := SaveTopo(dir, e, 0); err != nil {
		t.Fatal(err)
	}
	if got := readTopo(t, dir); !strings.Contains(got, "banner: images/pano.jpg") || !strings.Contains(got, "# titre") {
		t.Fatalf("topo.yaml :\n%s", got)
	}
	tp, err := Load(dir)
	if err != nil || !strings.HasSuffix(tp.BannerAbs, filepath.Join("images", "pano.jpg")) {
		t.Fatalf("relecture : %v %q", err, tp.BannerAbs)
	}
	if _, err := SaveTopo(dir, baseEdit(), 0); err != nil || !strings.Contains(readTopo(t, dir), "banner:") {
		t.Errorf("bannière perdue sans changement demandé : %v", err)
	}
	e.Banner = str("images/absente.jpg")
	if _, err := SaveTopo(dir, e, 0); err == nil {
		t.Error("image absente acceptée")
	}
	e.Banner = str("")
	if _, err := SaveTopo(dir, e, 0); err != nil || strings.Contains(readTopo(t, dir), "banner") {
		t.Errorf("bannière non retirée : %v", err)
	}
}
