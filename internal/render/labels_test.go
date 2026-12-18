package render

import "testing"

func TestLabels(t *testing.T) {
	table := map[string]Label{"credits": {"Crédits", "Credits"}}
	for lang, want := range map[string]string{"fr": "Crédits", "en": "Credits", "": "Credits", "de": "Credits"} {
		if got := Labels(table, lang)["credits"]; got != want {
			t.Errorf("Labels(%q) = %q, attendu %q", lang, got, want)
		}
	}
}
