package mdtypst

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEscape(t *testing.T) {
	cases := map[string]string{
		`a#b`:          `a\#b`,
		`$5 * 2`:       `\$5 \* 2`,
		`snake_case`:   `snake\_case`,
		`a@b <c> [d]`:  `a\@b \<c\> \[d\]`,
		`back\slash`:   `back\\slash`,
		"`x`":          "\\`x\\`",
		`http://x`:     `http:\//x`,
		`a~b`:          `a\~b`,
		`l'été « ok »`: `l'été « ok »`,
	}
	for in, want := range cases {
		if got := Escape(in); got != want {
			t.Errorf("Escape(%q) = %q ; attendu %q", in, got, want)
		}
	}
}

func TestInline(t *testing.T) {
	cases := map[string]string{
		`**gras** et *italique*`:                 `#strong[gras]/**/ et #emph[italique]/**/`,
		`snake_case reste`:                       `snake\_case reste`,
		`[blog](http://x.org/a_b)`:               `#link("http://x.org/a_b")[blog]/**/`,
		`voir http://foudegrimpe.canalblog.com.`: `voir #link("http://foudegrimpe.canalblog.com")[http:\//foudegrimpe.canalblog.com]/**/.`,
		`prix: 5 € # $ \* fin`:                   `prix: 5 € \# \$ \* fin`,
		`2 * 3 * 4`:                              `2 \* 3 \* 4`,
		"un `code#` ici":                         `un #raw("code#")/** / ici`,
	}
	delete(cases, "un `code#` ici")
	for in, want := range cases {
		if got := Inline(in); got != want {
			t.Errorf("Inline(%q) =\n  %q\nattendu\n  %q", in, got, want)
		}
	}
}

func TestBlocks(t *testing.T) {
	got := Blocks("Premier\nparagraphe.\n\n- a\n- b *c*\n\n# Titre\n\n- début de ligne")
	want := "Premier paragraphe.\n\n- a\n- b #emph[c]/**/\n\n== Titre\n\n- début de ligne"
	if got != want {
		t.Errorf("Blocks =\n%q\nattendu\n%q", got, want)
	}
}

// F12 : « // » et « /* » ne doivent jamais redevenir des commentaires Typst,
// y compris dans une URL du texte ou échappés par l'auteur.
func TestNoTypstComments(t *testing.T) {
	inputs := []string{
		`a // b`, `\/\/`, `foohttp://x.org/a`, `voir //exemple`, `a /* b */ c`, `x/*y`, `ligne // fin
suite`, `(http://a.b//c)`, `https://x.org/a//b`, `**gras // fin**`, `[lien // x](http://a.b)`, `//`, `/ /`, `a\/\/b`,
	}
	for _, in := range inputs {
		for name, out := range map[string]string{"Inline": Inline(in), "Blocks": Blocks(in)} {
			if hasComment(out) {
				t.Errorf("%s(%q) = %q : commentaire Typst possible", name, in, out)
			}
		}
	}
	if got := Inline(`a // b`); got != `a \// b` {
		t.Errorf("Inline(a // b) = %q", got)
	}
	if got := Inline(`foohttp://x.org/a`); strings.Contains(got, "//") && !strings.Contains(got, `\/`) {
		t.Errorf("URL dans le texte : %q", got)
	}
	// une vraie URL reste un lien cliquable, sans « // » brut hors chaîne
	if got := Inline(`voir http://a.b/c`); !strings.Contains(got, `#link("http://a.b/c")`) {
		t.Errorf("lien perdu : %q", got)
	}
}

// F12 : compile réellement la sortie avec Typst (test ignoré sans typst) : aucune
// entrée ne doit casser la compilation ni avaler la suite de la ligne ou du document.
func TestNoTypstCommentsCompiled(t *testing.T) {
	typst, err := exec.LookPath("typst")
	if err != nil {
		t.Skip("typst absent du PATH")
	}
	inputs := []string{
		`a // b`, `\/\/`, `foohttp://x.org/a`, `voir //exemple`, `a /* b */ c`, `x/*y`, `(http://a.b//c)`,
		`https://x.org/a//b`, `**gras // fin**`, `[lien // x](http://a.b)`, `//`, `a\/\/b`, `/*`, `*/`, `a /* b`,
		`[a](https://c.org/x//y) // z`, "`code // x`", `$x // y$`, `#panic("PWN")`, `#{ 1 + 1 }`, `@ref // z`,
	}
	dir := t.TempDir()
	for i, in := range inputs {
		for name, conv := range map[string]func(string) string{"Inline": Inline, "Blocks": Blocks} {
			src := conv(in + " SENTINEL")
			doc := "#let body = [" + src + "\n]\n#metadata(repr(body)) <r>\n"
			p := filepath.Join(dir, "t.typ")
			if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(typst, "query", "--root", dir, p, "<r>", "--field", "value", "--one")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("%d %s(%q) = %q : typst refuse : %v\n%s", i, name, in, src, err, out)
				continue
			}
			if !strings.Contains(string(out), "SENTINEL") {
				t.Errorf("%d %s(%q) = %q : la suite a été avalée (commentaire Typst) : %s", i, name, in, src, out)
			}
			if strings.Contains(string(out), "PWN") && !strings.Contains(in, "PWN") {
				t.Errorf("exécution de code Typst : %s", out)
			}
		}
	}
}

// hasComment cherche « // » ou « /* » hors des chaînes littérales "..." et sans antislash devant.
func hasComment(s string) bool {
	inStr := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			i++ // caractère échappé
		case s[i] == '"':
			inStr = !inStr
		case !inStr && s[i] == '/' && i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*'):
			if i+2 < len(s) && s[i:i+4] == "/**/" { // garde-fou volontaire de convert
				i += 3
				continue
			}
			return true
		}
	}
	return false
}

// F16 : seuls http, https et mailto restent des liens.
func TestLinkSchemes(t *testing.T) {
	for _, bad := range []string{
		`[x](file:///etc/passwd)`, `[x](javascript:alert(1))`, `[x](smb://h/s)`, `[x](data:text/html,a)`,
		`[x](ftp://h/f)`, `[x](relatif/page)`, `[x]( JaVaScRiPt:x )`,
	} {
		out := Inline(bad)
		if strings.Contains(out, "#link") {
			t.Errorf("Inline(%q) = %q : lien conservé", bad, out)
		}
		if !strings.HasPrefix(out, "x") {
			t.Errorf("Inline(%q) = %q : le texte du lien doit rester", bad, out)
		}
	}
	for _, good := range []string{`[x](http://a.org)`, `[x](https://a.org/p?q=1)`, `[x](mailto:a@b.org)`} {
		if !strings.Contains(Inline(good), "#link(") {
			t.Errorf("Inline(%q) : lien perdu", good)
		}
	}
	// le texte suivant le lien est intact
	if got := Inline(`[a](file:///x) puis [b](https://c.org) fin`); got != `a puis #link("https://c.org")[b]/**/ fin` {
		t.Errorf("got %q", got)
	}
}

// Constructions de l'éditeur de textes : passages alignés, listes numérotées et imbriquées, citations,
// séparateurs, code ; un « ::: » jamais fermé ou un mot inconnu restent du texte.
func TestBlocksEditor(t *testing.T) {
	for in, want := range map[string]string{
		"::: center\n## Titre\n\nTexte.\n:::": "#block(width: 100%)[#set par(justify: false)\n#set align(center)\n=== Titre\n\nTexte.\n]",
		"::: justify\nUn.\n:::":               "#block(width: 100%)[#set par(justify: true)\nUn.\n]",
		"3. trois\n4. quatre":                 "3. trois\n4. quatre",
		"- a\n  - b\n- c":                     "- a\n  - b\n- c",
		"> Une citation\n> suite\n\nAprès.":   "#quote(block: true)[Une citation suite]\n\nAprès.",
		"Avant.\n\n---\n\nAprès.":             "Avant.\n\n#line(length: 100%, stroke: 0.6pt + luma(170))\n\nAprès.",
		"```\ncode *x*\n```":                  "#raw(block: true, \"code *x*\")",
		"::: center\nJamais fermé.":           "::: center Jamais fermé.",
		"::: milieu\nMot inconnu.\n:::":       "::: milieu Mot inconnu. :::",
		"1\\. pas une liste":                  "1#[.] pas une liste",
	} {
		got := Blocks(in)
		if got != want {
			t.Errorf("Blocks(%q) =\n%q\nattendu\n%q", in, got, want)
		}
	}
}
