package site

import "testing"

func TestPagePlural(t *testing.T) {
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{{"fr", 0, "secteur"}, {"fr", 1, "secteur"}, {"fr", 2, "secteurs"}, {"en", 0, "sectors"}, {"en", 1, "sector"}, {"en", 2, "sectors"}} {
		p := &Page{Lang: c.lang, Labels: labels(c.lang)}
		if got := p.Plural(c.n, "sectors_one", "sectors_lc"); got != c.want {
			t.Errorf("%s, %d : %q, attendu %q", c.lang, c.n, got, c.want)
		}
	}
}
