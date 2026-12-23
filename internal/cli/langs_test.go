package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Un topo publié aussi en anglais : un PDF par langue (topo complet, chaque site seul), joints au site sous
// <nom>.en.pdf ; les PDF de la langue principale ne changent ni de nom ni de place.
func TestBuildLangs(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	dir := filepath.Join(t.TempDir(), "topo")
	sector := "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"
	for n, c := range map[string]string{
		"topo.yaml":                   "format: 5\ntitle: Falaises\nlang: fr\nlangs: [en]\n",
		"i18n/en.yaml":                "lang: en\ntexts:\n  Falaises: Cliffs\n",
		"sites/alpha/site.yaml":       "name: Alpha\n",
		"sites/alpha/sectors/01.yaml": sector,
		"sites/beta/site.yaml":        "name: Bêta\n",
		"sites/beta/sectors/01.yaml":  sector,
	} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdBuild([]string{"--site-pdf", dir}); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "build")
	main, _ := filepath.Glob(filepath.Join(b, "pdf", "*.pdf"))
	if len(main) != 1 {
		t.Fatalf("PDF de la langue principale : %v", main)
	}
	slug := strings.TrimSuffix(filepath.Base(main[0]), ".pdf")
	for _, f := range []string{
		"pdf-sites/alpha/" + slug + "-alpha.pdf",
		"en/pdf/" + slug + ".en.pdf", "en/pdf/" + slug + ".en-cover.png",
		"en/pdf-sites/alpha/" + slug + "-alpha.en.pdf", "en/pdf-sites/beta/" + slug + "-beta.en.pdf",
		"site/" + slug + ".pdf", "site/" + slug + ".en.pdf", "site/alpha/" + slug + "-alpha.en.pdf",
	} {
		if !exists(filepath.Join(b, filepath.FromSlash(f))) {
			t.Errorf("%s absent", f)
		}
	}
	fr, _ := os.ReadFile(filepath.Join(b, "pdf", slug+".pdf"))
	en, _ := os.ReadFile(filepath.Join(b, "en", "pdf", slug+".en.pdf"))
	if !strings.Contains(string(en), "Cliffs") || strings.Contains(string(fr), "Cliffs") {
		t.Error("titre du PDF anglais non traduit (métadonnées)")
	}
	idx, _ := os.ReadFile(filepath.Join(b, "site", "en", "index.html"))
	if !strings.Contains(string(idx), `href="../`+slug+`.en.pdf"`) {
		t.Error("l'accueil anglais ne propose pas le PDF anglais")
	}
}
