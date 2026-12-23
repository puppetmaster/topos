package render

import "testing"

func TestLabels(t *testing.T) {
	table := map[string]string{"credits": "Crédits"}
	for lang, want := range map[string]string{"fr": "Crédits", "en": "Credits", "de": "Crédits"} {
		if got := Labels(table, lang)["credits"]; got != want {
			t.Errorf("Labels(%q) = %q, attendu %q", lang, got, want)
		}
	}
}
