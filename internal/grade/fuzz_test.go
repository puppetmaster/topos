package grade

import "testing"

// Une cotation saisie à la main : jamais de panique, quel que soit le système ; une cotation lue a un rang et
// une bande cohérents, et relue depuis son texte d'origine elle donne le même résultat.
func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "?", "6a", "6a+", "7c/8a", "V4", "5.10a", "7A+", "3", "6b+/6c", "x", "６a", "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, name := range Names() {
			sys, _ := Get(name)
			g, ok := sys.Parse(s)
			if !ok {
				continue
			}
			if g.IsUnknown() != (g.Rank < 0) {
				t.Fatalf("%s %q : inconnu incohérent", name, s)
			}
			g2, ok2 := sys.Parse(g.Raw)
			if !ok2 || g2.Rank != g.Rank || g2.Band != g.Band {
				t.Fatalf("%s %q : relecture de %q différente : %+v / %+v", name, s, g.Raw, g, g2)
			}
		}
	})
}
