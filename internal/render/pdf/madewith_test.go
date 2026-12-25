package pdf_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// pdfWords : texte d'un PDF (pdftotext), espaces normalisés.
func pdfWords(t *testing.T, file string) string {
	t.Helper()
	out, err := exec.Command("pdftotext", file, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(out)), " ")
}

// La mention « Réalisé avec croquis » est sur tout PDF complet, même quand le gabarit Typst d'un
// thème utilisateur l'omet : croquis l'ajoute en fin de document.
func TestPDFMadeWith(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : PDF ignoré")
	}
	for _, tool := range []string{"typst", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " absent")
		}
	}
	topo, def := newTopo(t)
	defer func() { _ = def.Close() }()
	thDir := filepath.Join(topo.Dir, "perso")
	if err := os.MkdirAll(filepath.Join(thDir, "typst"), 0o755); err != nil {
		t.Fatal(err)
	}
	for f, c := range map[string]string{
		"theme.yaml":     "name: perso\n",
		"typst/topo.typ": "#let json = none\n#let data = std.json(\"data.json\")\nGabarit perso : #data.title\n",
	} {
		if err := os.WriteFile(filepath.Join(thDir, f), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	perso, err := theme.Load(topo.Dir, "perso", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = perso.Close() }()
	if !def.Builtin("typst/topo.typ") || perso.Builtin("typst/topo.typ") {
		t.Fatal("Builtin : gabarit embarqué / perso mal reconnu")
	}
	for name, th := range map[string]*theme.Theme{"défaut": def, "perso": perso} {
		out := filepath.Join(t.TempDir(), "pdf")
		if err := render1(t, topo, th, out); err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		pdfs, _ := filepath.Glob(filepath.Join(out, "*.pdf"))
		if len(pdfs) != 1 {
			t.Fatalf("%s : PDF produits %v", name, pdfs)
		}
		words := pdfWords(t, pdfs[0])
		if n := strings.Count(words, "Réalisé avec croquis"); n != 1 {
			t.Errorf("%s : mention %d fois : %q", name, n, words)
		}
	}
}

// Le fascicule des voies choisies, sans crédits, porte aussi la mention.
func TestBookletMadeWith(t *testing.T) {
	if testing.Short() {
		t.Skip("-short : PDF ignoré")
	}
	for _, tool := range []string{"typst", "pdftotext"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " absent")
		}
	}
	tp, err := model.Load(choiceTopo(t, true))
	if err != nil {
		t.Fatal(err)
	}
	tb := pdf.BookletTopo(tp, "a")
	th, err := theme.Load(tb.Dir, tb.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	rc := &render.Context{Topo: tb, Theme: th, OutDir: filepath.Join(t.TempDir(), "pdf"), Cache: cache, PDFScope: pdf.ScopeChoices,
		Logf: func(string, ...any) {}, TypstTimeout: 120 * time.Second}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	pdfs, _ := filepath.Glob(filepath.Join(rc.OutDir, "*.pdf"))
	if len(pdfs) != 1 {
		t.Fatalf("PDF produits : %v", pdfs)
	}
	if words := pdfWords(t, pdfs[0]); strings.Count(words, "Réalisé avec croquis") != 1 {
		t.Errorf("fascicule : %q", words)
	}
}
