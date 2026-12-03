package site

import (
	"strings"
	"testing"
)

// Blocs « ::: sens » : rendu (classe), arbre de l'éditeur (al), contenu Markdown gardé ; bloc non fermé ou mot
// inconnu : texte ordinaire.
func TestMarkdownAlign(t *testing.T) {
	h := string(mdBlock("Avant.\n\n::: center\n## Titre\n\nTexte **centré**.\n:::\n\nAprès."))
	for _, want := range []string{`<div class="md-align md-align-center">`, "<h2>Titre</h2>", "<strong>centré</strong>", "</div>", "<p>Après.</p>"} {
		if !strings.Contains(h, want) {
			t.Errorf("manque %q :\n%s", want, h)
		}
	}
	if h := string(mdBlock("::: right\nSigné.\n:::")); !strings.Contains(h, "md-align-right") {
		t.Errorf("droite : %s", h)
	}
	for _, src := range []string{"::: center\nJamais fermé.", "::: milieu\nMot inconnu.\n:::"} {
		if h := string(mdBlock(src)); strings.Contains(h, "md-align") || !strings.Contains(h, ":::") {
			t.Errorf("%q devait rester du texte : %s", src, h)
		}
	}
	tree := MarkdownTree("::: justify\nUn.\n\nDeux.\n:::\n")
	if len(tree) != 1 || tree[0].T != "al" || tree[0].Text != "justify" || len(tree[0].Kids) != 2 || tree[0].Kids[0].T != "p" {
		t.Errorf("arbre : %+v", tree)
	}
}
