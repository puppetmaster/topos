package render

import "testing"

func TestMadeWith(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	for v, want := range map[string]string{"": "croquis", "dev": "croquis", "v0.15.0": "croquis v0.15.0"} {
		Version = v
		if got := MadeWith(); got != want {
			t.Errorf("MadeWith() avec %q = %q, attendu %q", v, got, want)
		}
	}
}
