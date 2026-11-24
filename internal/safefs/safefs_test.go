package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestRemoveAllRefusesSymlinks(t *testing.T) {
	base := t.TempDir()
	victim := t.TempDir()
	keep := filepath.Join(victim, "k")
	_ = os.WriteFile(keep, []byte("x"), 0o644)
	_ = os.Mkdir(filepath.Join(base, "real"), 0o755)
	_ = os.Symlink(victim, filepath.Join(base, "link"))
	_ = os.Symlink(victim, filepath.Join(base, "real", "inner"))
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, n := range []string{"link", "link/x", "real/inner", "real/inner/k"} {
		if err := RemoveAll(root, n); !errors.Is(err, ErrSymlink) {
			t.Errorf("RemoveAll(%s) = %v", n, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("cible supprimée")
	}
	if err := RemoveAll(root, "../x"); err == nil {
		t.Error("chemin sortant accepté")
	}
}

func TestWriteFileThroughSymlinkedDirRefused(t *testing.T) {
	base := t.TempDir()
	victim := t.TempDir()
	_ = os.Symlink(victim, filepath.Join(base, "d"))
	root, _ := os.OpenRoot(base)
	defer func() { _ = root.Close() }()
	if err := WriteFile(root, "d/f", []byte("x"), 0o644); err == nil {
		t.Error("écriture à travers un dossier lien acceptée")
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("écrit dans la cible : %v", entries)
	}
}

// F13 : réservations concurrentes du même nom : tous les noms sont distincts.
func TestReserveUnique(t *testing.T) {
	root, _ := os.OpenRoot(t.TempDir())
	defer func() { _ = root.Close() }()
	const n = 20
	names := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if names[i], err = Reserve(root, "images", "photo", ".jpg"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, nm := range names {
		if seen[nm] {
			t.Fatalf("nom %s attribué deux fois", nm)
		}
		seen[nm] = true
	}
}

// N08 : noms de périphériques Windows et points/espaces finaux refusés partout.
func TestReservedNamesRefused(t *testing.T) {
	top := t.TempDir()
	bad := []string{"CON", "con", "NUL.md", "images/aux.txt", "a/Prn.tar.gz", "COM1", "com9.png", "LPT5.x", "LPT1", "nul ", "x/y.", "photo.jpg.", "photo.jpg ", "CON .txt", "sectors/COM³"}
	for _, r := range bad {
		if _, err := Join(top, r); !errors.Is(err, ErrReserved) {
			t.Errorf("Join(%q) = %v ; attendu ErrReserved", r, err)
		}
		if _, err := Resolve(top, top, r); !errors.Is(err, ErrReserved) {
			t.Errorf("Resolve(%q) = %v ; attendu ErrReserved", r, err)
		}
	}
	good := []string{"console.md", "COM0", "COM10", "LPT", "images/a.jpg", "auxiliaire.txt", "com.txt", ".hidden", "a/../b.md"}
	for _, r := range good {
		if _, err := Join(top, r); err != nil {
			t.Errorf("Join(%q) = %v ; attendu accepté", r, err)
		}
	}
}
