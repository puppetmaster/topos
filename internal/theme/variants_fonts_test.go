package theme

import (
	"slices"
	"testing"
)

// Chaque variante embarquée se charge et ses polices (titre, texte) sont fournies par le thème :
// une famille mal nommée tomberait en silence sur une police de repli.
func TestVariantFonts(t *testing.T) {
	for _, name := range VariantNames() {
		th, err := Load(t.TempDir(), name, false)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		fams := th.FontFamilies()
		for _, f := range []string{th.Fonts.Title, th.Fonts.Body} {
			if !slices.Contains(fams, f) {
				t.Errorf("%s : police %q absente de %v", name, f, fams)
			}
		}
		_ = th.Close()
	}
}
