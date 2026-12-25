package site

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/safefs"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// F16 : liens Markdown du site limités à http, https, mailto.
func TestMarkdownLinkSchemes(t *testing.T) {
	cases := map[string]bool{
		`[x](https://a.org)`:             true,
		`[x](http://a.org)`:              true,
		`[x](mailto:a@b.org)`:            true,
		`<https://a.org>`:                true,
		`[x](smb://h/s)`:                 false,
		`[x](file:///etc/passwd)`:        false,
		`[x](javascript:alert(1))`:       false,
		`[x](JaVaScRiPt:alert(1))`:       false,
		`[x](ftp://h/f)`:                 false,
		`[x](page.html)`:                 true,
		`[x](secteurs/a.html#v1)`:        true,
		`[x](../b.html)`:                 true,
		`[x](#ancre)`:                    true,
		`<contact@ex.com>`:               true,
		`[x](//evil.com/x)`:              false,
		`[x](&#106;avascript:alert(1))`:  false,
		`[x](java&#x09;script:alert(1))`: false,
		`[x](javascript&colon;alert(1))`: false,
		`[x](%6Aavascript:alert(1))`:     false,
		`[x](vbscript:x)`:                false,
		`<ftp://h/f>`:                    false,
		`ftp://h/f`:                      false,
		`[x](data:text/html;base64,)`:    false,
	}
	for in, wantLink := range cases {
		out := string(mdBlock(in))
		if got := strings.Contains(out, "<a "); got != wantLink {
			t.Errorf("mdBlock(%q) = %q ; lien attendu : %v", in, out, wantLink)
		}
	}
	if out := string(mdBlock(`avant [le texte](smb://h/s) après`)); !strings.Contains(out, "avant le texte après") {
		t.Errorf("le texte d'un lien refusé doit rester : %q", out)
	}
}

func buildSite(t *testing.T, themeFiles map[string]string, outDir string) (*model.Topo, error) {
	t.Helper()
	return buildSiteWith(t, themeFiles, "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n", outDir)
}

// buildSiteWith : buildSite avec le secteur sectorYAML (secteurs/a.html).
func buildSiteWith(t *testing.T, themeFiles map[string]string, sectorYAML, outDir string) (*model.Topo, error) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	for n, c := range map[string]string{
		"topo.yaml":         "title: T\ntheme: th\nlocation: { lat: 1, lon: 2 }\n",
		"sectors/01-a.yaml": sectorYAML,
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if themeFiles == nil {
		themeFiles = map[string]string{"theme.yaml": "name: th\n"}
	}
	for n, c := range themeFiles {
		p := filepath.Join(dir, "th", n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: outDir, Cache: cache, Logf: func(string, ...any) {}}
	return topo, Renderer{}.Render(context.Background(), rc)
}

// F03 : seules les extensions autorisées sont publiées dans assets/ ; F19 : CSP et Referer.
func TestAssetsAllowListAndCSP(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	_, err := buildSite(t, map[string]string{
		"theme.yaml":            "name: th\n",
		"web/assets/ok.css":     "a{}",
		"web/assets/app.js":     "1",
		"web/assets/secret.env": "TOKEN=1",
		"web/assets/notes.txt":  "x",
		"web/assets/run.sh":     "#!/bin/sh",
		"fonts/F.ttf":           "font",
		"fonts/leak.pem":        "key",
	}, out)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"assets/ok.css", "assets/app.js", "assets/fonts/F.ttf", "assets/theme.css", "assets/style.css"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Errorf("%s non publié : %v", p, err)
		}
	}
	for _, p := range []string{"assets/secret.env", "assets/notes.txt", "assets/run.sh", "assets/fonts/leak.pem"} {
		if _, err := os.Stat(filepath.Join(out, p)); err == nil {
			t.Errorf("%s publié alors que son extension n'est pas autorisée", p)
		}
	}
	for _, page := range []string{"index.html", "voies.html", "secteurs/a.html"} {
		b, err := os.ReadFile(filepath.Join(out, page))
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, `http-equiv="Content-Security-Policy"`) || !strings.Contains(s, "script-src 'self'") ||
			!strings.Contains(s, `<meta name="referrer" content="no-referrer">`) {
			t.Errorf("%s : CSP ou referrer absents", page)
		}
		if strings.Contains(s, "<script>") || strings.Contains(s, "onsubmit=") || strings.Contains(s, "onclick=") {
			t.Errorf("%s : script en ligne", page)
		}
	}
	idx, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if strings.Contains(string(idx), "openstreetmap") && !strings.Contains(string(idx), `rel="noopener noreferrer"`) {
		t.Error("lien OpenStreetMap sans rel=noopener noreferrer")
	}
}

// F06 : le dossier de sortie du site est un lien : refus, la cible est intacte.
func TestSiteRefusesSymlinkedOutput(t *testing.T) {
	victim := t.TempDir()
	keep := filepath.Join(victim, "précieux.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if err := os.Symlink(victim, out); err != nil {
		t.Fatal(err)
	}
	if _, err := buildSite(t, nil, out); err == nil {
		t.Fatal("la sortie en lien symbolique aurait dû être refusée")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("le contenu de la cible du lien a été supprimé : %v", err)
	}
}

// Un lien symbolique laissé dans une sortie précédente n'est jamais suivi : il est supprimé.
func TestSiteOutputDropsInnerSymlinks(t *testing.T) {
	victim := filepath.Join(t.TempDir(), "victime.css")
	if err := os.WriteFile(victim, []byte("intact"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(filepath.Join(out, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(out, "assets", "style.css")); err != nil {
		t.Fatal(err)
	}
	if err := safefs.Adopt(out); err != nil { // sortie d'une génération précédente de topo
		t.Fatal(err)
	}
	if _, err := buildSite(t, nil, out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("la cible du lien a été écrasée : %q", b)
	}
}

// Infobulle de voie : chemin de contact `.hit` dans chaque tracé, libellés passés au JS par data-*
// (pas de script en ligne), libellé de l'aide tactile à jour, feuille de style et script publiés.
func TestSectorTooltipMarkup(t *testing.T) {
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	// un seul site : avec plusieurs, les pages seraient rangées par site
	if len(topo.Sites) != 1 {
		t.Fatalf("l'exemple demo doit compter un seul site : %d", len(topo.Sites))
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := (Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	pages, _ := filepath.Glob(filepath.Join(out, "secteurs", "*.html"))
	if len(pages) == 0 {
		t.Fatal("aucune page secteur")
	}
	found := false
	for _, p := range pages {
		b, _ := os.ReadFile(p)
		s := string(b)
		if strings.Contains(s, `class="line"`) {
			found = true
			if !strings.Contains(s, `<path class="hit" d="`) {
				t.Errorf("%s : chemin .hit absent des tracés", p)
			}
		}
		if !strings.Contains(s, `data-see-in-list="`) || strings.Contains(s, `data-see-in-list=""`) {
			t.Errorf("%s : data-see-in-list absent ou vide", p)
		}
	}
	if !found {
		t.Fatal("aucun tracé dans l'exemple")
	}
	css, _ := os.ReadFile(filepath.Join(out, "assets", "style.css"))
	js, _ := os.ReadFile(filepath.Join(out, "assets", "topo.js"))
	if !strings.Contains(string(css), ".route-tip") || !strings.Contains(string(js), "route-tip") {
		t.Error("infobulle absente de style.css ou topo.js")
	}
	for _, lang := range []string{"fr", "en"} {
		l := labels(lang)
		if l["see_in_list"] == "" || l["tap_hint"] == "" {
			t.Errorf("labels %s : see_in_list ou tap_hint manquant", lang)
		}
	}
}

// Audit A-26, A-29 : date de parution en toutes lettres (comme le PDF), « cotations 4 à 7 » au lieu de « du 4 au 7 »,
// libellé visible des filtres de cotation et consigne adaptée au pointeur précis.
func TestIndexDateGradesAndFilterLabel(t *testing.T) {
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(topo.Sites) != 1 {
		t.Fatalf("l'exemple demo doit compter un seul site : %d", len(topo.Sites))
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "site")
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := (Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(out, "index.html"))
	s := string(idx)
	if strings.Contains(s, "<dd>"+topo.Date+"</dd>") {
		t.Errorf("date brute %q dans l'index", topo.Date)
	}
	if !strings.Contains(s, i18n.MonthYear(topo.Lang, topo.Date, true)) {
		t.Errorf("date localisée absente de l'index")
	}
	if strings.Contains(s, "du <strong>") || !strings.Contains(s, "cotations <strong>") {
		t.Errorf("décompte des cotations : « cotations 4 à 7 » attendu")
	}
	pages, _ := filepath.Glob(filepath.Join(out, "secteurs", "*.html"))
	if len(pages) == 0 {
		t.Fatal("aucune page secteur")
	}
	b, _ := os.ReadFile(pages[0])
	if !strings.Contains(string(b), `class="chips-label"`) || !strings.Contains(string(b), `class="hint-fine"`) {
		t.Error("libellé des filtres ou consigne au pointeur précis absents")
	}
}
