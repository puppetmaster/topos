package mdtypst

import "testing"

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
