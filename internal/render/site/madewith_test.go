package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
)

// withMadeWith : une page sans lien vers render.MadeWithURL (gabarit d'un thème utilisateur) reçoit la
// mention avant </body> ; une page qui l'a déjà reste telle quelle.
func TestWithMadeWith(t *testing.T) {
	p := &Page{Labels: map[string]string{"made_with": "Made with <b>"}}
	got := string(withMadeWith([]byte("<html><body><p>x</p></BODY></html>"), p))
	want := `<p class="made-with" style="text-align:center;font-size:.75rem;margin:1rem 0">Made with &lt;b&gt; <a href="` +
		render.MadeWithURL + `">croquis</a></p>` + "\n</BODY>"
	if !strings.Contains(got, want) {
		t.Errorf("mention absente ou mal placée : %s", got)
	}
	if got := string(withMadeWith([]byte("sans corps"), &Page{})); !strings.HasPrefix(got, "sans corps<p") || !strings.Contains(got, "Réalisé avec") {
		t.Errorf("sans </body> : %s", got)
	}
	has := `<body><a href="` + render.MadeWithURL + `">croquis</a></body>`
	if got := string(withMadeWith([]byte(has), p)); got != has {
		t.Errorf("mention en double : %s", got)
	}
}

// web/assets/variant.css rejoint assets/theme.css (pas de fichier à part) ; la licence d'une police ajoutée
// (fonts/OFL*.txt) est publiée avec elle ; chaque page porte la mention une seule fois.
func TestVariantCSSAndFontLicense(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if _, err := buildSite(t, map[string]string{
		"theme.yaml":             "name: th\n",
		"web/assets/variant.css": ".variante-x{color:red}",
		"fonts/OFL-X.txt":        "licence",
	}, out); err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(out, "assets", "theme.css"))
	if err != nil || !strings.Contains(string(css), ".variante-x") {
		t.Errorf("variant.css absente de theme.css : %v %s", err, css)
	}
	if _, err := os.Stat(filepath.Join(out, "assets", "variant.css")); err == nil {
		t.Error("variant.css publiée à part")
	}
	if b, err := os.ReadFile(filepath.Join(out, "assets", "fonts", "OFL-X.txt")); err != nil || string(b) != "licence" {
		t.Errorf("licence de police : %v %q", err, b)
	}
	html, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil || strings.Count(string(html), `href="`+render.MadeWithURL+`"`) != 1 {
		t.Errorf("mention sur index.html : %v", err)
	}
}
