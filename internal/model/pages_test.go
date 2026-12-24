package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func twoSites(t *testing.T, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		"topo.yaml":                   "title: Les topos\nauthors:\n  - { role: Auteur, names: [Moi] }\n",
		"sites/a/site.yaml":           "name: Arc\ndescription: Le site **A**.\nthumb: images/vignette.jpg\n# commentaire gardé\n",
		"sites/a/images/vignette.jpg": "",
		"sites/a/images/photo.jpg":    "",
		"sites/a/sectors/01-s.yaml":   sec("S"),
		"sites/b/site.yaml":           "name: Bou\ncover: images/couv.jpg\n",
		"sites/b/images/couv.jpg":     "",
		"sites/b/sectors/01-t.yaml":   sec("T"),
	}
	for k, v := range extra {
		files[k] = v
	}
	return tree(t, files)
}

// Le PDF d'un site seul : titre du site, topo en sous-titre, couverture du site (sans elle, la couverture
// générée : jamais la vignette), description en introduction ; le topo d'origine est intact.
func TestForSite(t *testing.T) {
	tp, err := Load(twoSites(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	a := tp.ForSite("a")
	if a == nil || a.Title != "Arc" || a.Subtitle != "Les topos" || a.Slug != tp.Slug+"-a" || len(a.Sites) != 1 ||
		a.Intro != "Le site **A**." || a.CoverAbs != "" || len(a.Authors) != 1 {
		t.Fatalf("site a : %+v", a)
	}
	if b := tp.ForSite("b"); !strings.HasSuffix(b.CoverAbs, "couv.jpg") {
		t.Errorf("couverture du site b : %q", b.CoverAbs)
	}
	if tp.ForSite("zz") != nil || len(tp.Sites) != 2 || tp.Title != "Les topos" {
		t.Error("topo d'origine modifié ou site inconnu accepté")
	}
}

// Pages : chargement, découpage texte / images (lignes seules), confinement et contrôles.
func TestSitePagesLoad(t *testing.T) {
	text := "Intro **gras**.\n\n![Une photo](images/photo.jpg \"Légende\")\n\nSuite ![en ligne](images/photo.jpg) du texte.\n![Absente](images/zz.jpg)\n"
	dir := twoSites(t, map[string]string{"sites/a/pages/01-histoire.md": text})
	p := filepath.Join(dir, "sites/a/site.yaml")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(b, []byte("pages:\n  - { title: Histoire, file: pages/01-histoire.md }\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	pg := tp.Site("a").Page("histoire")
	if pg == nil || pg.Title != "Histoire" || pg.Text != text {
		t.Fatalf("page : %+v", tp.Site("a").Pages)
	}
	bl := pg.Blocks()
	if len(bl) != 4 || bl[0].Text != "Intro **gras**." || !strings.HasSuffix(bl[1].Image, "photo.jpg") || bl[1].Caption != "Légende" ||
		bl[2].Text != "Suite en ligne du texte." || !strings.HasSuffix(bl[3].Image, "zz.jpg") {
		t.Fatalf("morceaux : %+v", bl)
	}
	if is := issues(tp); !strings.Contains(is, "image introuvable : images/zz.jpg") {
		t.Errorf("image absente non signalée : %s", is)
	}

	// hors du topo : refusé au chargement (un site de topo autonome lit les fichiers du topo)
	bad := twoSites(t, map[string]string{"sites/a/pages/p.md": "![x](../../../../etc/x.jpg)\n"})
	bp := filepath.Join(bad, "sites/a/site.yaml")
	b, _ = os.ReadFile(bp)
	_ = os.WriteFile(bp, append(b, []byte("pages:\n  - { title: P, file: pages/p.md }\n")...), 0o644)
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "sort du dossier") {
		t.Errorf("image hors du site : %v", err)
	}
}

// Édition : création (fichier et liste), texte et titre, ordre, suppression (corbeille) ;
// site.yaml garde ses commentaires.
func TestSitePagesEdit(t *testing.T) {
	dir := twoSites(t, nil)
	load := func() *Site {
		tp, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return tp.Site("a")
	}
	s1, mt, err := AddSitePage(load(), "Histoire du site")
	if err != nil || s1 != "histoire-du-site" || mt == 0 {
		t.Fatalf("création : %q %v", s1, err)
	}
	s2, _, err := AddSitePage(load(), "Histoire du site")
	if err != nil || s2 != "histoire-du-site-2" {
		t.Fatalf("deuxième page de même titre : %q %v", s2, err)
	}
	if _, _, err := AddSitePage(load(), "  "); err == nil {
		t.Error("titre vide accepté")
	}
	st := load()
	tm, smt, err := SaveSitePage(st, s1, "Notre histoire", "Il était une fois.", st.Page(s1).MTime)
	if err != nil || tm == 0 || smt == 0 {
		t.Fatalf("enregistrement : %v", err)
	}
	if _, _, err := SaveSitePage(load(), s1, "Notre histoire", "autre", 1); err == nil {
		t.Error("conflit non détecté")
	}
	if _, err := OrderSitePages(load(), []string{s2, s1}); err != nil {
		t.Fatal(err)
	}
	if _, err := OrderSitePages(load(), []string{s2}); err == nil {
		t.Error("ordre incomplet accepté")
	}
	st = load()
	if len(st.Pages) != 2 || st.Pages[0].Slug != s2 || st.Pages[1].Title != "Notre histoire" || st.Pages[1].Text != "Il était une fois.\n" {
		t.Fatalf("après ordre : %+v", st.Pages)
	}
	if _, err := DeleteSitePage(st, s2); err != nil {
		t.Fatal(err)
	}
	st = load()
	if len(st.Pages) != 1 || st.Pages[0].Slug != s1 {
		t.Fatalf("après suppression : %+v", st.Pages)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "sites/a", TrashDir, "*-histoire-du-site-2.md")); len(m) != 1 {
		t.Errorf("fichier non mis à la corbeille : %v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/a/site.yaml")); !strings.Contains(string(b), "# commentaire gardé") {
		t.Errorf("commentaire perdu :\n%s", b)
	}
	if _, err := DeleteSitePage(load(), s1); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sites/a/site.yaml")); strings.Contains(string(b), "pages") {
		t.Errorf("liste vide restée :\n%s", b)
	}
}

// Emplacement et largeur des illustrations dans le PDF : écrits par l'éditeur (valeurs par
// défaut retirées), contrôlés par Check.
func TestIllustrationPlaceSize(t *testing.T) {
	dir := twoSites(t, map[string]string{"sites/a/sectors/01-s.yaml": "name: S\nillustrations:\n  - { file: ../images/photo.jpg }\n  - { file: ../images/vignette.jpg }\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"})
	p := filepath.Join(dir, "sites/a/sectors/01-s.yaml")
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := tp.Site("a").Sectors[0]
	split := "split"
	e := SectorEdit{Name: s.Name, PDFLayout: &split, Illustrations: &[]IllustrationEdit{
		{Orig: 0, File: "../images/photo.jpg", Place: "page", Width: 25},
		{Orig: 1, File: "../images/vignette.jpg", Place: "auto", Width: 40, Route: "1"}}}
	for _, r := range s.Routes {
		e.Routes = append(e.Routes, RouteEdit{Orig: 0, Num: r.Num, Name: r.Name, Grade: r.Grade})
	}
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "place: page") || !strings.Contains(string(b), "width: 25") || strings.Contains(string(b), "place: auto") || !strings.Contains(string(b), "width: 40") ||
		!strings.Contains(string(b), "pdf_layout: split") || !strings.Contains(string(b), `route: "1"`) {
		t.Fatalf("YAML :\n%s", b)
	}
	(*e.Illustrations)[0].Place = "ailleurs"
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Error("emplacement inconnu accepté")
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), "place: page", "place: dehors", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	tp, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if is := issues(tp); !strings.Contains(is, `place "dehors" inconnu`) {
		t.Errorf("emplacement inconnu non signalé : %s", is)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), `route: "1"`, `route: "99"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if tp, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	if is := issues(tp); !strings.Contains(is, `route "99" : aucune voie`) {
		t.Errorf("voie d'ancrage inconnue non signalée : %s", is)
	}
}

// Le sous-topo d'un secteur : un seul site, un seul secteur, ni couverture ni introduction ;
// le topo d'origine est intact ; un secteur introuvable ou ambigu donne nil.
func TestForSector(t *testing.T) {
	tp, err := Load(twoSites(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	a := tp.ForSector("a", "s")
	if a == nil || len(a.Sites) != 1 || len(a.Sites[0].Sectors) != 1 || a.Sites[0].Sectors[0].Slug != "s" ||
		a.Title != "S" || a.Subtitle != "Arc" || a.Slug != tp.Slug+"-a-s" || a.Intro != "" || a.Cover != "" || a.CoverAbs != "" ||
		a.MultiSite() || len(a.Authors) != 1 {
		t.Fatalf("secteur a/s : %+v", a)
	}
	if tp.ForSector("a", "zz") != nil || tp.ForSector("zz", "s") != nil {
		t.Error("secteur ou site inconnu accepté")
	}
	if tp.ForSector("", "t") == nil || tp.ForSector("", "s") == nil {
		t.Error("slug unique sans site refusé")
	}
	if len(tp.Sites) != 2 || len(tp.Site("a").Sectors) != 1 || tp.Title != "Les topos" || tp.Site("a").CoverAbs != "" {
		t.Error("topo d'origine modifié")
	}
}

// Réglage d'une image de page ({moyenne droite}) : taille et position, mots français ou anglais, dans n'importe
// quel ordre ; mot inconnu ignoré ; sans réglage, vides.
func TestPageImageOpts(t *testing.T) {
	for in, want := range map[string][2]string{
		"moyenne droite": {"medium", "right"}, "Gauche, PETITE": {"small", "left"}, "large center": {"large", "center"},
		"grande": {"large", ""}, "centre": {"", "center"}, "petite milieu": {"small", "middle"}, "middle": {"", "middle"}, "énorme": {"", ""}, "": {"", ""},
	} {
		if s, p := ImageOpts(in); s != want[0] || p != want[1] {
			t.Errorf("ImageOpts(%q) = %q %q, attendu %v", in, s, p, want)
		}
	}
	text := "![Le mur](images/photo.jpg){moyenne droite}\n\nTexte.\n\n![Sans réglage](images/photo.jpg)\n"
	dir := twoSites(t, map[string]string{"sites/a/pages/h.md": text})
	p := filepath.Join(dir, "sites/a/site.yaml")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(b, []byte("pages:\n  - { title: H, file: pages/h.md }\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	tp, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	bl := tp.Site("a").Page("h").Blocks()
	if len(bl) != 3 || bl[0].Size != "medium" || bl[0].Pos != "right" || bl[0].Caption != "Le mur" || bl[2].Size != "" || bl[2].Pos != "" {
		t.Errorf("morceaux : %+v", bl)
	}
}

// TestSavePageNoMTimeConflict : une page dont le fichier n'existait pas à la lecture (date 0) est créée en
// exclusivité ; si quelqu'un l'a créé entre-temps, c'est un conflit et son texte reste.
func TestSavePageNoMTimeConflict(t *testing.T) {
	dir := twoSites(t, nil)
	load := func() *Site {
		tp, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return tp.Site("a")
	}
	slug, _, err := AddSitePage(load(), "Histoire")
	if err != nil {
		t.Fatal(err)
	}
	st := load()
	file := st.Page(slug).Abs
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	st = load()
	if mt := st.Page(slug).MTime; mt != 0 {
		t.Fatalf("date d'un fichier absent : %d", mt)
	}
	// un autre membre crée le fichier avant notre enregistrement
	if err := os.WriteFile(file, []byte("Texte de l'autre.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveSitePage(st, slug, "Histoire", "Mon texte", 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("écrasement sans conflit : %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "Texte de l'autre.\n" {
		t.Errorf("texte de l'autre écrasé : %q", b)
	}
	// fichier réellement absent : création normale
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if mt, _, err := SaveSitePage(load(), slug, "Histoire", "Mon texte", 0); err != nil || mt == 0 {
		t.Fatalf("création : %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "Mon texte\n" {
		t.Errorf("texte écrit : %q", b)
	}
}
