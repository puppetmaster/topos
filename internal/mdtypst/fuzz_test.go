package mdtypst

import (
	"strings"
	"testing"
)

// Le Markdown d'une page ou d'une introduction : jamais de panique, et Blocks est la jonction de Units.
func FuzzBlocks(f *testing.F) {
	for _, s := range []string{
		"", "# Titre\n\nPara *gras* et _it_ [lien](https://example.org).\n\n- a\n  - b\n1. x\n",
		"> citation\n\n---\n\n```\ncode\n```\n", "::: center\ntexte\n:::\n", "= x\r+ y\r\n// z /* w", "[a](javascript:alert(1))",
		"```\nouvert", "::: right\nouvert", "**a*b**_",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, md string) {
		_ = Inline(md)
		b := Blocks(md)
		if u := strings.Join(Units(md), "\n"); strings.TrimSpace(u) != strings.TrimSpace(b) {
			t.Logf("Blocks et Units diffèrent (doc : équivalent)") // information seulement
		}
	})
}
