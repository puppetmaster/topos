package site

import (
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// withSiteURL : ajoute `url:` (format 6) au topo.yaml de dir.
func withSiteURL(t *testing.T, dir, u string) {
	t.Helper()
	yml := filepath.Join(dir, "topo.yaml")
	b, err := os.ReadFile(yml)
	if err != nil {
		t.Fatal(err)
	}
	s := regexp.MustCompile(`(?m)^format: \d+\n`).ReplaceAllString(string(b), "")
	if err := os.WriteFile(yml, []byte("format: 6\n"+s+"url: "+u+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Sans adresse du site : un aperçu sans lien ni image (les aperçus n'acceptent pas d'adresse relative),
// ni sitemap ni robots.txt.
func TestShareWithoutURL(t *testing.T) {
	out, _ := renderDir(t, demoTree(t, false))
	home := readOut(t, out, "index.html")
	for _, want := range []string{`<meta property="og:title" content="Topo de démonstration — Falaise de démonstration">`, `<meta property="og:site_name" content="Topo de démonstration">`, `<meta property="og:locale" content="fr_FR">`} {
		if !strings.Contains(home, want) {
			t.Errorf("accueil sans %q", want)
		}
	}
	for _, no := range []string{"og:url", "og:image", "canonical"} {
		if strings.Contains(home, no) {
			t.Errorf("accueil : %s sans adresse du site", no)
		}
	}
	for _, f := range []string{"sitemap.xml", "robots.txt"} {
		if _, err := os.Stat(filepath.Join(out, f)); err == nil {
			t.Errorf("%s sans adresse du site", f)
		}
	}
}

// Avec l'adresse du site : liens et images complets dans chaque langue, sitemap avec les équivalents
// des autres langues, robots.txt à la racine du domaine.
func TestShareWithURL(t *testing.T) {
	dir := demoTree(t, true)
	withSiteURL(t, dir, "https://topo.example.org")
	out, topo := renderDir(t, dir)
	sector := topo.Sites[0].Sectors[0].Slug
	files := fileList(t, out)

	sec := readOut(t, out, "en/secteurs/"+sector+".html")
	for _, want := range []string{
		`<link rel="canonical" href="https://topo.example.org/en/secteurs/` + sector + `.html">`,
		`<meta property="og:locale" content="en_GB">`,
		`<meta property="og:title" content="Warm-up wall — Demo topo">`, `<meta property="og:description" content="Mur équipé de 4c à 7a, idéal pour se mettre en jambes.">`,
		`<meta name="twitter:card" content="summary_large_image">`,
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("secteur anglais sans %q", want)
		}
	}
	m := regexp.MustCompile(`<meta property="og:image" content="https://topo\.example\.org/([^"]+)">`).FindStringSubmatch(sec)
	if m == nil {
		t.Fatal("secteur anglais sans image d'aperçu complète")
	}
	if files[m[1]] == nil {
		t.Errorf("image d'aperçu %s absente du site", m[1])
	}

	sm := readOut(t, out, "sitemap.xml")
	for _, want := range []string{
		`<loc>https://topo.example.org/index.html</loc>`,
		`<loc>https://topo.example.org/en/voies.html</loc>`,
		`<xhtml:link rel="alternate" hreflang="en" href="https://topo.example.org/en/secteurs/` + sector + `.html"/>`,
	} {
		if !strings.Contains(sm, want) {
			t.Errorf("sitemap sans %q", want)
		}
	}
	pages := 0
	for name := range files {
		if strings.HasSuffix(name, ".html") {
			pages++
		}
	}
	if n := strings.Count(sm, "<loc>"); n != pages {
		t.Errorf("sitemap : %d pages, le site en a %d", n, pages)
	}
	if r := readOut(t, out, "robots.txt"); !strings.Contains(r, "Sitemap: https://topo.example.org/sitemap.xml") {
		t.Errorf("robots.txt sans le sitemap :\n%s", r)
	}
}

// Site GitHub Pages d'un dépôt (sous-dossier) : adresse devinée de `publish:`, sitemap sans robots.txt
// (lu seulement à la racine du domaine).
func TestShareGitHubPages(t *testing.T) {
	dir := demoTree(t, false)
	yml := filepath.Join(dir, "topo.yaml")
	b, _ := os.ReadFile(yml)
	if err := os.WriteFile(yml, append(b, "publish: { git: https://github.com/moi/mon-topo.git }\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := renderDir(t, dir)
	if h := readOut(t, out, "voies.html"); !strings.Contains(h, `<meta property="og:url" content="https://moi.github.io/mon-topo/voies.html">`) {
		t.Error("adresse GitHub Pages non reprise")
	}
	if _, err := os.Stat(filepath.Join(out, "robots.txt")); err == nil {
		t.Error("robots.txt pour un site dans un sous-dossier")
	}
	if !strings.Contains(readOut(t, out, "sitemap.xml"), "https://moi.github.io/mon-topo/index.html") {
		t.Error("sitemap sans l'accueil")
	}
}

func TestShareText(t *testing.T) {
	long := strings.Repeat("Une dalle grise et belle, ", 20)
	got := shareText(template.HTML("<p>"+long+"</p>"), 60)
	if n := len([]rune(got)); n > 60 || !strings.HasSuffix(got, "…") {
		t.Errorf("shareText : %q (%d caractères)", got, n)
	}
	if got := shareText("<p>A &amp; <em>B</em></p>", 60); got != "A & B" {
		t.Errorf("shareText : %q", got)
	}
}
