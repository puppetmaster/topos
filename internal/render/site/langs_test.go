package site

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// demoTree : une copie de examples/demo (jamais l'original), avec, si langs, la langue anglaise publiée et
// quelques traductions.
func demoTree(t *testing.T, langs bool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "..", "examples", "demo"))); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Join(dir, "build"))
	monolingual(t, dir)
	if !langs {
		return dir
	}
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	files := map[string]string{
		"topo.yaml":               "format: 5\n" + strings.Replace(string(b), "lang: fr\n", "lang: fr\nlangs: [en]\n", 1),
		"i18n/en.yaml":            "lang: en\ntexts:\n  \"Topo de démonstration\": \"Demo topo\"\n",
		"sites/demo/i18n/en.yaml": "lang: en\ntexts:\n  \"Mur d'échauffement\": \"Warm-up wall\"\n  \"Dalle facile aux bonnes prises.\": \"Easy slab with good holds.\"\n",
		"intro.en.md":             "This topo is a fictitious example.\n",
	}
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readOut(t *testing.T, out, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Un topo dans une seule langue : ni dossier de langue, ni sélecteur, ni hreflang.
func TestSiteMonolingual(t *testing.T) {
	out, _ := renderDir(t, demoTree(t, false))
	if _, err := os.Stat(filepath.Join(out, "en")); err == nil {
		t.Error("dossier en/ pour un topo monolingue")
	}
	for name := range fileList(t, out) {
		if !strings.HasSuffix(name, ".html") {
			continue
		}
		if h := readOut(t, out, name); strings.Contains(h, "hreflang") || strings.Contains(h, "lang-switch") {
			t.Errorf("%s : sélecteur de langue pour un topo monolingue", name)
		}
	}
}

func TestSiteLangs(t *testing.T) {
	out, topo := renderDir(t, demoTree(t, true))
	sector := topo.Sites[0].Sectors[0].Slug
	files := fileList(t, out)
	checkLinks(t, out, files)
	for name := range files {
		if strings.HasPrefix(name, "en/images/") || strings.HasPrefix(name, "en/assets/") {
			t.Errorf("%s : les images et les feuilles ne sont publiées qu'une fois, à la racine", name)
		}
	}
	for _, name := range []string{"en/index.html", "en/voies.html", "en/secteurs/" + sector + ".html"} {
		if files[name] == nil {
			t.Fatalf("%s absent", name)
		}
	}

	home := readOut(t, out, "index.html")
	for _, want := range []string{`<html lang="fr">`, `hreflang="en" href="en/index.html"`, `hreflang="fr" href="index.html"`,
		`class="lang-switch"`, `href="en/index.html" hreflang="en" lang="en" title="English"`, "Topo de démonstration"} {
		if !strings.Contains(home, want) {
			t.Errorf("accueil français sans %q", want)
		}
	}
	en := readOut(t, out, "en/index.html")
	for _, want := range []string{`<html lang="en">`, `hreflang="fr" href="../index.html"`, `href="../assets/style.css"`,
		`href="../manifest.webmanifest"`, "Demo topo", "This topo is a fictitious example.", `aria-current="page" lang="en"`} {
		if !strings.Contains(en, want) {
			t.Errorf("accueil anglais sans %q", want)
		}
	}
	if strings.Contains(en, "Présentation") {
		t.Error("accueil anglais : libellé resté en français")
	}
	sec := readOut(t, out, "en/secteurs/"+sector+".html")
	for _, want := range []string{"Warm-up wall", "Easy slab with good holds.", `src="../../assets/topo.js"`,
		`hreflang="fr" href="../../secteurs/` + sector + `.html"`, `href="../index.html"`} {
		if !strings.Contains(sec, want) {
			t.Errorf("secteur anglais sans %q", want)
		}
	}
	// chaque image d'une page anglaise est un fichier publié à la racine
	imgRe := regexp.MustCompile(`(?:src|srcset)="\.\./\.\./(images/[^" ]+)`)
	ms := imgRe.FindAllStringSubmatch(sec, -1)
	if len(ms) == 0 {
		t.Fatal("secteur anglais sans image")
	}
	for _, m := range ms {
		if files[m[1]] == nil {
			t.Errorf("image %s absente du site", m[1])
		}
	}
	if sw := readOut(t, out, "sw.js"); !strings.Contains(sw, `"en/index.html"`) {
		t.Error("lecture hors ligne : pages anglaises non préchargées")
	}
	// la page française du secteur reste celle d'un topo monolingue, au sélecteur près
	if fr := readOut(t, out, "secteurs/"+sector+".html"); !strings.Contains(fr, "Mur d&#39;échauffement") || strings.Contains(fr, "Warm-up wall") {
		t.Error("secteur français : texte traduit")
	}
}

// Plusieurs sites, une page libre traduite : chaque page anglaise existe, tous ses liens aussi.
func TestSiteLangsMultiSite(t *testing.T) {
	dir := multiSiteTree(t)
	out, _ := renderDir(t, dir)
	files := fileList(t, out)
	for _, want := range []string{"en/index.html", "en/voies.html", "en/alpha/index.html", "en/alpha/x.html", "en/alpha/page-histoire.html", "en/beta/x.html"} {
		if files[want] == nil {
			t.Errorf("manque %s", want)
		}
	}
	checkLinks(t, out, files)
	if h := readOut(t, out, "en/alpha/index.html"); !strings.Contains(h, "Alpha text.") || !strings.Contains(h, ">History<") {
		t.Error("page de site anglaise non traduite")
	}
	if h := readOut(t, out, "en/alpha/page-histoire.html"); !strings.Contains(h, "Once upon a time.") || !strings.Contains(h, `hreflang="fr" href="../../alpha/page-histoire.html"`) {
		t.Error("page libre anglaise : texte ou lien vers la page française")
	}
}

// Une clé que l'éditeur traduit autrement (web.json) garde, sur le site, la traduction du rendu.
func TestSiteLabelsEnglish(t *testing.T) {
	l := labels("en")
	if l["belay_legend"] != "Legend" || l["bolts"] != "bolts" {
		t.Errorf("libellés anglais : %q, %q", l["belay_legend"], l["bolts"])
	}
}

// multiSiteTree : deux sites, le topo publié aussi en anglais.
func multiSiteTree(t *testing.T) string {
	return writeTree(t, map[string]string{
		"topo.yaml": "format: 5\ntitle: Topo\nlang: fr\nlangs: [en]\ncover: images/c.jpg\n", "images/c.jpg": "",
		"sites/alpha/site.yaml":         "name: Alpha\ndescription: Texte alpha.\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: Pano }\npages:\n  - { title: Histoire, file: pages/histoire.md }\n",
		"sites/alpha/pages/histoire.md": "Il était une fois.\n", "sites/alpha/pages/histoire.en.md": "Once upon a time.\n",
		"sites/alpha/i18n/en.yaml": "lang: en\ntexts:\n  Histoire: History\n  Texte alpha.: Alpha text.\n",
		"sites/alpha/images/p.jpg": "", "sites/alpha/sectors/01-x.yaml": sectorFor("X Alpha"),
		"sites/beta/site.yaml": "name: Bêta\n", "sites/beta/images/p.jpg": "", "sites/beta/sectors/01-x.yaml": sectorFor("X Bêta"),
	})
}

// fakeFile écrit un faux PDF (ou une fausse miniature) de contenu c et renvoie son chemin.
func fakeFile(t *testing.T, name, c string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Chaque langue propose ses PDF : le topo complet et chaque site seul, sous <nom>.en.pdf.
func TestSitePDFLangs(t *testing.T) {
	fr, en := fakeFile(t, "fr.pdf", "%PDF fr"), fakeFile(t, "en.pdf", "%PDF english")
	r := Renderer{PDF: fr, SitePDFs: map[string]string{"alpha": fr, "beta": fr},
		LangPDFs: map[string]PDFSet{"en": {PDF: en, SitePDFs: map[string]string{"alpha": en, "beta": en}}}}
	out, topo := renderDirWith(t, multiSiteTree(t), r)
	files := fileList(t, out)
	checkLinks(t, out, files)
	s := topo.Slug
	for name, want := range map[string]string{
		s + ".pdf": "%PDF fr", s + ".en.pdf": "%PDF english",
		"alpha/" + s + "-alpha.pdf": "%PDF fr", "alpha/" + s + "-alpha.en.pdf": "%PDF english",
	} {
		if got := string(files[name]); got != want {
			t.Errorf("%s : %q, attendu %q", name, got, want)
		}
	}
	for name, want := range map[string][]string{
		"index.html":          {`href="` + s + `.pdf"`, `href="alpha/` + s + `-alpha.pdf"`},
		"en/index.html":       {`href="../` + s + `.en.pdf"`, `href="../alpha/` + s + `-alpha.en.pdf"`, "12 B"},
		"en/alpha/index.html": {`href="../../alpha/` + s + `-alpha.en.pdf"`},
	} {
		h := readOut(t, out, name)
		for _, w := range want {
			if !strings.Contains(h, w) {
				t.Errorf("%s : manque %s", name, w)
			}
		}
		if strings.HasPrefix(name, "en/") && strings.Contains(h, `-alpha.pdf"`) {
			t.Errorf("%s : lien vers le PDF français", name)
		}
	}
}

// Sans PDF traduit, les pages d'une autre langue proposent ceux de la langue principale.
func TestSitePDFLangsFallback(t *testing.T) {
	fr := fakeFile(t, "fr.pdf", "%PDF fr")
	out, topo := renderDirWith(t, multiSiteTree(t), Renderer{PDF: fr, LangPDFs: map[string]PDFSet{"en": {}}})
	if h := readOut(t, out, "en/index.html"); !strings.Contains(h, `href="../`+topo.Slug+`.pdf"`) {
		t.Error("page anglaise sans lien vers le PDF de la langue principale")
	}
	for name := range fileList(t, out) {
		if strings.Contains(name, ".en.pdf") {
			t.Errorf("%s : PDF traduit inventé", name)
		}
	}
}

// monolingual ramène une copie de la démo (bilingue) à sa seule langue principale : sans langs, sans « format: 5 »
// ajouté pour elle, sans fichiers de traduction.
func monolingual(t *testing.T, dir string) {
	t.Helper()
	yml := filepath.Join(dir, "topo.yaml")
	b, err := os.ReadFile(yml)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(strings.TrimPrefix(string(b), "format: 5\n"), "langs: [en]\n", "", 1)
	if err := os.WriteFile(yml, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"i18n", "intro.en.md", "sites/demo/i18n"} {
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
}

// Fascicule des voies choisies : joint dans le dossier de son site, sous son nom de fichier suivi du suffixe de
// langue (deux langues au même nom de fichier ne s'écrasent pas), proposé à l'accueil et sur la page du site.
func TestSiteBooklets(t *testing.T) {
	// noms produits par le rendu : la copie traduite porte déjà sa langue (model.Topo.FileBase)
	fr, en := fakeFile(t, "livret.pdf", "%PDF fr"), fakeFile(t, "livret.en.pdf", "%PDF english")
	r := Renderer{Booklets: map[string]string{"alpha": fr},
		LangPDFs: map[string]PDFSet{"en": {PDF: fakeFile(t, "topo.pdf", "%PDF topo en"), Booklets: map[string]string{"alpha": en}}}}
	r.PDF = fakeFile(t, "topo.pdf", "%PDF topo")
	out, _ := renderDirWith(t, multiSiteTree(t), r)
	files := fileList(t, out)
	checkLinks(t, out, files)
	for name, want := range map[string]string{"alpha/livret.pdf": "%PDF fr", "alpha/livret.en.pdf": "%PDF english"} {
		if got := string(files[name]); got != want {
			t.Errorf("%s : %q, attendu %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"index.html": `href="alpha/livret.pdf"`, "alpha/index.html": `href="../alpha/livret.pdf"`,
		"en/index.html": `href="../alpha/livret.en.pdf"`, "en/alpha/index.html": `href="../../alpha/livret.en.pdf"`,
	} {
		if h := readOut(t, out, name); !strings.Contains(h, want) {
			t.Errorf("%s : manque %s", name, want)
		}
	}
	for name := range files {
		if strings.Contains(name, ".en.en.") {
			t.Errorf("%s : langue doublée", name)
		}
		if strings.HasPrefix(name, "beta/") && strings.Contains(name, "livret") {
			t.Errorf("%s : fascicule d'un site qui n'en a pas", name)
		}
	}
}
