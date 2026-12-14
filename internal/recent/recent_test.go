package recent

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Le plus récent en tête, sans doublon, Max au plus, relu d'un programme à l'autre ; une
// ancienne liste (desktop.json) sert de départ quand recent.json n'existe pas.
func TestList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	old := filepath.Join(t.TempDir(), "desktop.json")
	if err := os.WriteFile(old, []byte(`{"recent":["/ancien"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := Default(old)
	if got := l.Paths(); !slices.Equal(got, []string{"/ancien"}) {
		t.Fatalf("reprise : %v", got)
	}
	for i := range Max + 3 {
		l.Add("/d" + strconv.Itoa(i))
	}
	l.Add("/d5")
	got := Default().Paths() // autre lecteur, même fichier
	if len(got) != Max || got[0] != "/d5" || slices.Index(got[1:], "/d5") >= 0 {
		t.Fatalf("liste : %v", got)
	}
	l.Forget("/d5")
	if slices.Contains(l.Paths(), "/d5") {
		t.Error("dossier oublié encore là")
	}
	if fi, err := os.Stat(l.Path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier : %v %v", fi, err)
	}
}
