package site

import (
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
