package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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
	bad := []string{"CON", "con", "NUL.md", "images/aux.txt", "a/Prn.tar.gz", "COM1", "com9.png", "LPT5.x", "LPT1", "nul ", "x/y.", "photo.jpg.", "photo.jpg ", "CON .txt", "sectors/COM³",
		"a.yaml:flux", "images/a<b.jpg", "a>b", `x/"y".md`, "a|b", "quoi?.md", "*.jpg"}
	for _, r := range bad {
		if _, err := Join(top, r); !errors.Is(err, ErrReserved) {
			t.Errorf("Join(%q) = %v ; attendu ErrReserved", r, err)
		}
		if _, err := Resolve(top, top, r); !errors.Is(err, ErrReserved) {
			t.Errorf("Resolve(%q) = %v ; attendu ErrReserved", r, err)
		}
	}
	good := []string{"console.md", "COM0", "COM10", "LPT", "images/a.jpg", "auxiliaire.txt", "com.txt", ".hidden", "a/../b.md",
		"sites/la-face-nord/sectors/01-dalle_grise.yaml", "images/Été (2).jpg", "topo-publication.txt", "a+b,c;d=e#f@g!h'i&j%k~l.md"}
	for _, r := range good {
		if _, err := Join(top, r); err != nil {
			t.Errorf("Join(%q) = %v ; attendu accepté", r, err)
		}
	}
}

// Le marqueur d'un dossier de sortie est posé à côté, jamais dedans : le dossier
// du site est publié tel quel et ne doit contenir aucun fichier caché.
func TestResetDirMarkerBesideDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "site")
	root, err := ResetDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(root, "index.html", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = root.Close()
	if _, err := os.Stat(MarkerPath(dir)); err != nil {
		t.Fatalf("marqueur voisin absent : %v", err)
	}
	if filepath.Base(MarkerPath(dir)) != ".site.topo-output" {
		t.Errorf("nom du marqueur : %s", MarkerPath(dir))
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 || ents[0].Name() != "index.html" {
		t.Errorf("le dossier ne doit contenir que le rendu : %v", ents)
	}
	// seconde génération : recréé, marqueur reconnu
	root, err = ResetDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.Close()
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("dossier non recréé : %v", ents)
	}
	if err := RemoveOutput(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MarkerPath(dir)); err == nil {
		t.Error("RemoveOutput doit supprimer le marqueur")
	}
}

// Un dossier non vide sans marqueur n'est jamais vidé ; l'ancien marqueur interne reste reconnu.
func TestResetDirProtection(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "site")
	_ = os.MkdirAll(dir, 0o755)
	keep := filepath.Join(dir, "perso.txt")
	_ = os.WriteFile(keep, []byte("x"), 0o644)
	if _, err := ResetDir(dir); !errors.Is(err, ErrNotOwned) {
		t.Fatalf("err = %v ; ErrNotOwned attendu", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("fichier de l'utilisateur supprimé")
	}
	// marqueur interne d'une version antérieure
	_ = os.WriteFile(filepath.Join(dir, Marker), []byte("x"), 0o644)
	root, err := ResetDir(dir)
	if err != nil {
		t.Fatalf("marqueur interne ancien non reconnu : %v", err)
	}
	_ = root.Close()
	if _, err := os.Stat(filepath.Join(dir, Marker)); err == nil {
		t.Error("l'ancien marqueur interne doit disparaître du dossier recréé")
	}
	// Adopt pose le marqueur voisin d'un dossier existant
	other := filepath.Join(base, "pdf")
	_ = os.MkdirAll(other, 0o755)
	_ = os.WriteFile(filepath.Join(other, "a.pdf"), []byte("x"), 0o644)
	if err := Adopt(other); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MarkerPath(other)); err != nil {
		t.Fatal(err)
	}
}

// Le dossier d'un fichier écrit est synchronisé après le renommage (le renommage tient
// après une panne) ; syncDir réussit sur un dossier existant.
func TestSyncDir(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := WriteFile(root, "a/b.yaml", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".", "a"} {
		if err := syncDir(root, d); err != nil {
			t.Errorf("syncDir(%q) : %v", d, err)
		}
	}
	if err := syncDir(root, "absent"); err == nil && runtime.GOOS != "windows" {
		t.Error("dossier absent accepté")
	}
}
