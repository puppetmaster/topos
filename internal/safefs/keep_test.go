package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResetDirKeepAndPrune(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	root, err := ResetDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"index.html", "images/a.jpg", "images/b.jpg", "images/sub/c.jpg", "autre/x"} {
		if err := WriteFile(root, n, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = root.Close()
	root, err = ResetDirKeep(dir, "images")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for n, want := range map[string]bool{"index.html": false, "autre": false, "images/a.jpg": true, "images/sub/c.jpg": true, Marker: false} {
		if _, err := root.Lstat(n); (err == nil) != want {
			t.Errorf("%s : présent=%v ; attendu %v", n, err == nil, want)
		}
	}
	if _, err := os.Lstat(MarkerPath(dir)); err != nil { // marqueur voisin, jamais dans le dossier
		t.Errorf("marqueur absent : %v", err)
	}
	if err := Prune(root, "images", map[string]bool{"images/a.jpg": true}); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]bool{"images/a.jpg": true, "images/b.jpg": false, "images/sub": false} {
		if _, err := root.Lstat(n); (err == nil) != want {
			t.Errorf("%s : présent=%v ; attendu %v", n, err == nil, want)
		}
	}
	if err := Prune(root, "absent", nil); err != nil {
		t.Errorf("dossier absent : %v", err)
	}
	if err := Prune(root, "../x", nil); err == nil {
		t.Error("chemin hors racine accepté")
	}
}

// Un dossier non vide qui n'est pas à topo reste refusé, même avec keep ; un
// images/ en lien symbolique est supprimé (le lien, pas sa cible).
func TestResetDirKeepSafety(t *testing.T) {
	base := t.TempDir()
	foreign := filepath.Join(base, "perso")
	_ = os.Mkdir(foreign, 0o755)
	_ = os.WriteFile(filepath.Join(foreign, "f"), []byte("x"), 0o644)
	if _, err := ResetDirKeep(foreign, "images"); !errors.Is(err, ErrNotOwned) {
		t.Errorf("dossier étranger : %v", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "f")); err != nil {
		t.Error("fichier étranger supprimé")
	}
	dir := filepath.Join(base, "out")
	root, _ := ResetDir(dir)
	_ = root.Close()
	target := filepath.Join(base, "cible")
	_ = os.Mkdir(target, 0o755)
	_ = os.WriteFile(filepath.Join(target, "k"), []byte("x"), 0o644)
	if err := os.Symlink(target, filepath.Join(dir, "images")); err != nil {
		t.Skip("liens non disponibles")
	}
	root, err := ResetDirKeep(dir, "images")
	if err != nil {
		t.Fatal(err)
	}
	_ = root.Close()
	if _, err := os.Lstat(filepath.Join(dir, "images")); err == nil {
		t.Error("lien images/ conservé")
	}
	if _, err := os.Stat(filepath.Join(target, "k")); err != nil {
		t.Error("cible du lien supprimée")
	}
}

func TestCopyFromAt(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	at := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := CopyFromAt(root, "a/b", strings.NewReader("hello"), 0o644, at); err != nil {
		t.Fatal(err)
	}
	st, err := root.Stat("a/b")
	if err != nil || !st.ModTime().Equal(at) || st.Size() != 5 {
		t.Errorf("%v %v", st, err)
	}
}
