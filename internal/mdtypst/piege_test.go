package mdtypst

import (
	"strings"
	"testing"
	"time"
)

// Textes piégés : chaque conversion restait quadratique (fermeture cherchée jusqu'au bout du texte pour chaque
// « * », « [ », « ::: », niveau de citation recopié…) : plusieurs secondes pour 60 Ko. Elles doivent rester
// sous la seconde.
func TestTextesPieges(t *testing.T) {
	cas := map[string]string{
		"emphases":      strings.Repeat("*a ", 20000),
		"gras":          strings.Repeat("__a ", 20000),
		"emphases-nich": strings.Repeat("*a ", 20000) + "a*",
		"crochets":      strings.Repeat("[", 60000),
		"liens-ouverts": strings.Repeat("[a](", 20000),
		"liens-auto":    strings.Repeat("<http://", 20000) + ">",
		"citations":     strings.Repeat(">", 20000) + " x",
		"citations-l":   strings.Repeat("> ", 5000) + "x\n" + strings.Repeat(">\n", 5000),
		"alignements":   strings.Repeat("::: center\n", 20000),
		"code":          "`" + strings.Repeat("a", 60000),
	}
	for nom, s := range cas {
		for _, f := range []func(string) string{Blocks, Inline, func(s string) string { return strings.Join(Units(s), "") }} {
			t0 := time.Now()
			_ = f(s)
			if d := time.Since(t0); d > time.Second {
				t.Errorf("%s : %v (attendu < 1 s)", nom, d)
			}
		}
	}
}

// Au-delà de maxQuoteDepth niveaux de citation, « > » reste du texte (échappé) ; en deçà, les citations
// s'imbriquent toujours.
func TestCitationsProfondes(t *testing.T) {
	if got := Blocks("> > a"); strings.Count(got, "#quote(") != 2 {
		t.Errorf("deux niveaux : %q", got)
	}
	got := Blocks(strings.Repeat("> ", maxQuoteDepth+5) + "a")
	if n := strings.Count(got, "#quote("); n != maxQuoteDepth {
		t.Errorf("%d citations, %d attendues : %q", n, maxQuoteDepth, got)
	}
	if !strings.Contains(got, `\>`) {
		t.Errorf("« > » au-delà de la limite non échappé : %q", got)
	}
}

// Au-delà de maxInlineDepth styles ou liens imbriqués, « * », « _ » et « [ » restent du texte échappé.
func TestStylesProfonds(t *testing.T) {
	s := strings.Repeat("*a ", maxInlineDepth+4) + "a" + strings.Repeat("*", 1)
	got := Inline(s)
	if n := strings.Count(got, "#emph["); n > maxInlineDepth {
		t.Errorf("%d emphases imbriquées (au plus %d) : %q", n, maxInlineDepth, got)
	}
	if !strings.Contains(got, `\*`) {
		t.Errorf("« * » au-delà de la limite non échappé : %q", got)
	}
	if got := Inline("**[a *b*](https://x.org)**"); !strings.Contains(got, "#strong[#link(") || !strings.Contains(got, "#emph[b]") {
		t.Errorf("imbrication ordinaire perdue : %q", got)
	}
}

// Un « \r » isolé devenait un saut de ligne pour Typst : « - a\r= Titre » glissait un titre dans un élément de
// liste. Il est lu comme une espace.
func TestRetourChariotSeul(t *testing.T) {
	for _, md := range []string{"- a\r= Titre", "# t\r+ liste", "1. a\r= x", "para\r- b"} {
		for _, got := range append([]string{Blocks(md)}, Units(md)...) {
			if strings.Contains(got, "\r") {
				t.Errorf("%q : « \\r » gardé : %q", md, got)
			}
		}
	}
	if got := Blocks("- a\r= Titre"); got != `- a \= Titre` && got != "- a = Titre" {
		t.Errorf("élément de liste : %q", got)
	}
	// « \r\n » reste un saut de ligne
	if got := Blocks("a\r\n\r\nb"); got != "a\n\nb" {
		t.Errorf("\\r\\n : %q", got)
	}
}
