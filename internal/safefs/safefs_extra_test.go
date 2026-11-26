package safefs

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func TestJoinRefusesEscapes(t *testing.T) {
	top := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(top, "out")); err != nil {
		t.Skip("liens symboliques indisponibles :", err)
	}
	for _, rel := range []string{"", "../x", "a/../../x", "/etc/passwd", "a\\b", "a\x00b", "out", "out/f", "out/new/dir"} {
		if _, err := Join(top, rel); err == nil {
			t.Errorf("Join(%q) accepté", rel)
		}
	}
	// un lien qui reste dans le dossier est accepté
	if err := os.Mkdir(filepath.Join(top, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(top, "real"), filepath.Join(top, "in")); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(top, "in/f"); err != nil {
		t.Errorf("lien interne refusé : %v", err)
	}
	if got, err := Join(top, "a/../b.md"); err != nil || got != filepath.Join(top, "b.md") {
		t.Errorf("Join(a/../b.md) = %q, %v", got, err)
	}
}

func TestResolve(t *testing.T) {
	top := t.TempDir()
	base := filepath.Join(top, "sectors")
	if err := os.Mkdir(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve(top, base, "../images/a.jpg"); err != nil || got != filepath.Join(top, "images", "a.jpg") {
		t.Errorf("Resolve interne = %q, %v", got, err)
	}
	for _, ref := range []string{"", "../../x", "/etc/passwd", "a\\b", "x\x00", "../../../etc"} {
		if _, err := Resolve(top, base, ref); err == nil {
			t.Errorf("Resolve(%q) accepté", ref)
		}
	}
	if got, err := Resolve(top, top, "."); err != nil || got != top {
		t.Errorf("Resolve(.) = %q, %v", got, err)
	}
}

func TestWithin(t *testing.T) {
	for _, c := range []struct {
		root, p string
		want    bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/c/d", true},
		{"/a/b", "/a/bc", false},
		{"/a/b", "/a", false},
		{"/a/b", "/x/y", false},
	} {
		if got := Within(c.root, c.p); got != c.want {
			t.Errorf("Within(%q, %q) = %v", c.root, c.p, got)
		}
	}
}

func TestCheckNoSymlinksAndMkdirAll(t *testing.T) {
	base := t.TempDir()
	victim := t.TempDir()
	if err := os.Symlink(victim, filepath.Join(base, "l")); err != nil {
		t.Skip("liens symboliques indisponibles :", err)
	}
	root := openRoot(t, base)
	if err := CheckNoSymlinks(root, "l/x"); !errors.Is(err, ErrSymlink) {
		t.Errorf("CheckNoSymlinks = %v", err)
	}
	if err := MkdirAll(root, "l/sub", 0o755); !errors.Is(err, ErrSymlink) {
		t.Errorf("MkdirAll à travers un lien = %v", err)
	}
	if entries, _ := os.ReadDir(victim); len(entries) != 0 {
		t.Errorf("dossier créé dans la cible : %v", entries)
	}
	if err := MkdirAll(root, "a/b/c", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckNoSymlinks(root, "a/b/c"); err != nil {
		t.Errorf("chemin sain refusé : %v", err)
	}
	if err := MkdirAll(root, "../x", 0o755); err == nil {
		t.Error("MkdirAll hors racine accepté")
	}
}

func TestWriteFileAtomic(t *testing.T) {
	base := t.TempDir()
	root := openRoot(t, base)
	dst := filepath.Join(base, "d", "f.txt")
	if err := WriteFile(root, "d/f.txt", []byte("v1"), 0o640); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "v1" {
		t.Fatalf("contenu = %q", b)
	}
	if st, _ := os.Stat(dst); st.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", st.Mode().Perm())
	}
	// Abort : l'ancien fichier reste, aucun temporaire ne traîne.
	w, err := Create(root, "d/f.txt", 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("v2 partiel"))
	if b, _ := os.ReadFile(dst); string(b) != "v1" {
		t.Errorf("fichier modifié avant Commit : %q", b)
	}
	w.Abort()
	w.Abort() // idempotent
	if b, _ := os.ReadFile(dst); string(b) != "v1" {
		t.Errorf("fichier modifié après Abort : %q", b)
	}
	if err := w.Commit(); err == nil {
		t.Error("Commit après Abort accepté")
	}
	entries, _ := os.ReadDir(filepath.Join(base, "d"))
	if len(entries) != 1 {
		t.Errorf("fichiers résiduels : %v", entries)
	}
	// le fichier final peut être un lien : le renommage le remplace sans écrire dans la cible
	victim := filepath.Join(t.TempDir(), "victime")
	if err := os.WriteFile(victim, []byte("intact"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, dst); err != nil {
		t.Skip("liens symboliques indisponibles :", err)
	}
	if err := WriteFile(root, "d/f.txt", []byte("v3"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "intact" {
		t.Errorf("cible du lien modifiée : %q", b)
	}
	if st, _ := os.Lstat(dst); st.Mode()&fs.ModeSymlink != 0 {
		t.Error("le lien n'a pas été remplacé")
	}
	// noms refusés
	for _, n := range []string{"", ".", "../x", "/abs"} {
		if err := WriteFile(root, n, []byte("x"), 0o644); err == nil {
			t.Errorf("WriteFile(%q) accepté", n)
		}
	}
}

func TestCommitAtAndCopyFrom(t *testing.T) {
	base := t.TempDir()
	root := openRoot(t, base)
	w, err := Create(root, "f", 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("x"))
	at := time.Unix(1_700_000_000, 0)
	ns, err := w.CommitAt(at)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(base, "f"))
	if ns != st.ModTime().UnixNano() || !st.ModTime().Equal(at) {
		t.Errorf("date = %v (ns %d)", st.ModTime(), ns)
	}
	if err := CopyFrom(root, "g/h", strings.NewReader("copie"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(base, "g", "h")); !bytes.Equal(b, []byte("copie")) {
		t.Errorf("contenu = %q", b)
	}
}

func TestReserveNames(t *testing.T) {
	root := openRoot(t, t.TempDir())
	var got []string
	for range 3 {
		n, err := Reserve(root, "images", "photo", ".jpg")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
	}
	want := []string{"images/photo.jpg", "images/photo-2.jpg", "images/photo-3.jpg"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Reserve #%d = %q ; attendu %q", i, got[i], want[i])
		}
	}
}

func TestCheckOutputDir(t *testing.T) {
	top := t.TempDir()
	victim := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckOutputDir(top, filepath.Join(top, "build", "site")); err != nil {
		t.Errorf("dossier absent refusé : %v", err)
	}
	if err := os.Symlink(victim, filepath.Join(top, "lnk")); err != nil {
		t.Skip("liens symboliques indisponibles :", err)
	}
	if err := CheckOutputDir(top, filepath.Join(top, "lnk")); !errors.Is(err, ErrSymlink) {
		t.Errorf("lien accepté : %v", err)
	}
	if err := CheckOutputDir(top, filepath.Join(top, "lnk", "site")); !errors.Is(err, ErrSymlink) {
		t.Errorf("lien parent accepté : %v", err)
	}
	if err := os.WriteFile(filepath.Join(top, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckOutputDir(top, filepath.Join(top, "file")); err == nil {
		t.Error("fichier accepté comme dossier")
	}
}

func TestOpenDir(t *testing.T) {
	base := t.TempDir()
	victim := t.TempDir()
	r, err := OpenDir(filepath.Join(base, "new", "dir"))
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	if err := os.Symlink(victim, filepath.Join(base, "lnk")); err != nil {
		t.Skip("liens symboliques indisponibles :", err)
	}
	if _, err := OpenDir(filepath.Join(base, "lnk")); !errors.Is(err, ErrSymlink) {
		t.Errorf("OpenDir sur un lien = %v", err)
	}
}

func TestResetDirMarker(t *testing.T) {
	base := t.TempDir()
	// dossier neuf : créé avec le marqueur
	out := filepath.Join(base, "out")
	r, err := ResetDir(out)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	if _, err := os.Stat(filepath.Join(out, Marker)); err != nil {
		t.Fatalf("marqueur absent : %v", err)
	}
	// dossier géré : vidé puis recréé
	if err := os.WriteFile(filepath.Join(out, "old"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err = ResetDir(out)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	if _, err := os.Stat(filepath.Join(out, "old")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("ancien contenu conservé")
	}
	// dossier de l'utilisateur non vide, sans marqueur : refusé et intact
	mine := filepath.Join(base, "mine")
	if err := os.Mkdir(mine, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mine, "precieux"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResetDir(mine); !errors.Is(err, ErrNotOwned) {
		t.Errorf("ResetDir = %v ; attendu ErrNotOwned", err)
	}
	if _, err := os.Stat(filepath.Join(mine, "precieux")); err != nil {
		t.Error("fichier de l'utilisateur supprimé")
	}
	// Adopt pose le marqueur, après quoi ResetDir est permis
	if err := Adopt(mine); err != nil {
		t.Fatal(err)
	}
	if err := Adopt(mine); err != nil {
		t.Fatal(err)
	}
	if err := Adopt(filepath.Join(base, "absent")); err != nil {
		t.Errorf("Adopt d'un dossier absent = %v", err)
	}
	if r, err = ResetDir(mine); err != nil {
		t.Errorf("ResetDir après Adopt = %v", err)
	} else {
		_ = r.Close()
	}
	// lien et fichier refusés
	victim := t.TempDir()
	if err := os.Symlink(victim, filepath.Join(base, "lnk")); err == nil {
		if _, err := ResetDir(filepath.Join(base, "lnk")); !errors.Is(err, ErrSymlink) {
			t.Errorf("ResetDir sur un lien = %v", err)
		}
		if _, err := os.Stat(victim); err != nil {
			t.Error("cible du lien supprimée")
		}
	}
	if err := os.WriteFile(filepath.Join(base, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResetDir(filepath.Join(base, "f")); err == nil {
		t.Error("ResetDir sur un fichier accepté")
	}
}

func TestMarkerMustBeRegularFile(t *testing.T) {
	base := t.TempDir()
	d := filepath.Join(base, "d")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// un marqueur qui est un dossier ne compte pas
	if err := os.Mkdir(filepath.Join(d, Marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ResetDir(d); !errors.Is(err, ErrNotOwned) {
		t.Errorf("faux marqueur accepté : %v", err)
	}
}
