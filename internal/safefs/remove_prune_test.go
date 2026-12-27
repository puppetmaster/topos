package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestRemoveAllAndPruneLimits : la racine n'est jamais supprimée ; un chemin absent n'est pas une erreur ; Prune ne
// suit pas un lien qu'il trouve dans le dossier, il supprime le lien seul.
func TestRemoveAllAndPruneLimits(t *testing.T) {
	base := t.TempDir()
	victim := t.TempDir()
	keep := filepath.Join(victim, "k")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(keep, []byte("x"), 0o644))
	must(os.MkdirAll(filepath.Join(base, "out", "sub"), 0o755))
	must(os.WriteFile(filepath.Join(base, "out", "a"), []byte("a"), 0o644))
	must(os.WriteFile(filepath.Join(base, "out", "sub", "b"), []byte("b"), 0o644))
	must(os.Symlink(victim, filepath.Join(base, "out", "lien")))
	root, err := os.OpenRoot(base)
	must(err)
	defer func() { _ = root.Close() }()

	for _, n := range []string{".", "", "out/.."} {
		if err := RemoveAll(root, n); err == nil {
			t.Errorf("RemoveAll(%q) : racine supprimable", n)
		}
		if err := Prune(root, n, nil); !errors.Is(err, ErrEscape) {
			t.Errorf("Prune(%q) = %v", n, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "out", "a")); err != nil {
		t.Fatal("contenu supprimé par un refus")
	}
	if err := RemoveAll(root, "absent/x"); err != nil {
		t.Errorf("chemin absent : %v", err)
	}
	if err := Prune(root, "absent", nil); err != nil {
		t.Errorf("dossier absent : %v", err)
	}

	must(Prune(root, "out", map[string]bool{"out/sub/b": true}))
	for p, want := range map[string]bool{"out/sub/b": true, "out/a": false, "out/lien": false} {
		_, err := os.Lstat(filepath.Join(base, p))
		if (err == nil) != want {
			t.Errorf("%s présent = %v, attendu %v", p, err == nil, want)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("Prune a suivi le lien : fichier hors du dossier supprimé")
	}

	must(RemoveAll(root, "out"))
	if _, err := os.Lstat(filepath.Join(base, "out")); !os.IsNotExist(err) {
		t.Errorf("out pas supprimé : %v", err)
	}
}
