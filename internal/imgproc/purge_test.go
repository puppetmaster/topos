package imgproc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeVariant(t *testing.T, dir, name string, size int, age time.Duration) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

const (
	nOld   = "aaaaaaaaaaaaaaaaaaaaaaaa-800.jpg"
	nNew   = "bbbbbbbbbbbbbbbbbbbbbbbb-800.jpg"
	nMid   = "cccccccccccccccccccccccc-800.jpg"
	nOther = "notes.txt"
)

func TestPurgeByAge(t *testing.T) {
	dir := t.TempDir()
	fakeVariant(t, dir, nOld, 10, 90*24*time.Hour)
	fakeVariant(t, dir, nNew, 10, time.Hour)
	fakeVariant(t, dir, nOther, 10, 400*24*time.Hour) // pas une variante : jamais touché
	fakeVariant(t, dir, ".topo-0123456789abcdef.tmp", 10, 3*time.Hour)
	fakeVariant(t, dir, ".topo-fedcba9876543210.tmp", 10, time.Minute) // écriture en cours
	c := &Cache{Dir: dir}
	defer func() { _ = c.Close() }()
	res, err := c.Purge(DefaultMaxAge, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 2 || res.Kept != 1 {
		t.Errorf("bilan %+v", res)
	}
	for name, want := range map[string]bool{nOld: false, nNew: true, nOther: true,
		".topo-0123456789abcdef.tmp": false, ".topo-fedcba9876543210.tmp": true} {
		_, err := os.Stat(filepath.Join(dir, name))
		if (err == nil) != want {
			t.Errorf("%s : présent=%v ; attendu %v", name, err == nil, want)
		}
	}
}

func TestPurgeBySize(t *testing.T) {
	dir := t.TempDir()
	fakeVariant(t, dir, nOld, 100, 30*24*time.Hour)
	fakeVariant(t, dir, nMid, 100, 10*24*time.Hour)
	fakeVariant(t, dir, nNew, 100, time.Hour)
	c := &Cache{Dir: dir}
	defer func() { _ = c.Close() }()
	res, err := c.Purge(DefaultMaxAge, 250)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 || res.KeptBytes != 200 {
		t.Errorf("bilan %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, nOld)); err == nil {
		t.Error("la plus ancienne devait partir")
	}
}

// La purge ne suit ni ne supprime un lien, un sous-dossier, ni rien hors du cache.
func TestPurgeStaysInside(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "cache")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(base, "victim.jpg")
	if err := os.WriteFile(victim, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-400 * 24 * time.Hour)
	_ = os.Chtimes(victim, old, old)
	if err := os.Symlink(victim, filepath.Join(dir, nOld)); err != nil {
		t.Skip("liens non disponibles")
	}
	sub := filepath.Join(dir, strings.Replace(nMid, "-800.jpg", "-900.jpg", 1))
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(sub, "k"), []byte("x"), 0o644)
	_ = os.Chtimes(sub, old, old)
	c := &Cache{Dir: dir}
	defer func() { _ = c.Close() }()
	if _, err := c.Purge(time.Hour, 1); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{victim, filepath.Join(dir, nOld), sub, filepath.Join(sub, "k")} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s supprimé : %v", p, err)
		}
	}
}

func TestAutoPurgeOncePerDay(t *testing.T) {
	dir := t.TempDir()
	fakeVariant(t, dir, nOld, 10, 90*24*time.Hour)
	c := &Cache{Dir: dir}
	defer func() { _ = c.Close() }()
	res, ran, err := c.AutoPurge()
	if err != nil || !ran || res.Removed != 1 {
		t.Fatalf("première purge : %+v %v %v", res, ran, err)
	}
	fakeVariant(t, dir, nOld, 10, 90*24*time.Hour)
	if _, ran, _ := c.AutoPurge(); ran {
		t.Error("deuxième purge le même jour")
	}
	if _, err := os.Stat(filepath.Join(dir, nOld)); err != nil {
		t.Error("fichier supprimé par une purge qui n'aurait pas dû avoir lieu")
	}
	// le lendemain
	if _, ran, _ := c.autoPurgeAt(time.Now().Add(25*time.Hour), DefaultMaxAge, DefaultMaxBytes); !ran {
		t.Error("pas de purge après 25 h")
	}
}

// Un usage « touche » la variante (au-delà d'un mois), donc elle survit à la purge.
func TestUseKeepsVariantAlive(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 100, 80, 1)
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	v, err := c.Resize(src, 50, 80)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-59 * 24 * time.Hour)
	if err := os.Chtimes(v.Path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Resize(src, 50, 80); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(v.Path); time.Since(st.ModTime()) > time.Hour {
		t.Error("date non rafraîchie à l'usage")
	}
}

func TestDefaultDir(t *testing.T) {
	t.Setenv(EnvCacheDir, "")
	t.Setenv("XDG_CACHE_HOME", "/xdg")
	if d, err := DefaultDir(); err != nil || d != filepath.FromSlash("/xdg/topo/img") {
		t.Errorf("défaut : %q %v", d, err)
	}
	t.Setenv(EnvCacheDir, t.TempDir())
	if d, _ := DefaultDir(); d != os.Getenv(EnvCacheDir) {
		t.Errorf("TOPO_CACHE_DIR ignoré : %q", d)
	}
}

// TestPurgeCutouts : les PNG détourés et les marqueurs -nocut sont purgés comme les variantes JPEG, et comptés
// dans le plafond de taille.
func TestPurgeCutouts(t *testing.T) {
	const (
		cutOld = "dddddddddddddddddddddddd-400.png"
		cutNew = "eeeeeeeeeeeeeeeeeeeeeeee-400.png"
		noCut  = "ffffffffffffffffffffffff-nocut"
	)
	dir := t.TempDir()
	fakeVariant(t, dir, cutOld, 10, 90*24*time.Hour)
	fakeVariant(t, dir, noCut, 1, 90*24*time.Hour)
	fakeVariant(t, dir, cutNew, 100, time.Hour)
	fakeVariant(t, dir, nOther, 10, 400*24*time.Hour)
	c := &Cache{Dir: dir}
	defer func() { _ = c.Close() }()
	res, err := c.Purge(DefaultMaxAge, 0)
	if err != nil || res.Removed != 2 || res.Kept != 1 {
		t.Fatalf("par âge : %+v %v", res, err)
	}
	for name, want := range map[string]bool{cutOld: false, noCut: false, cutNew: true, nOther: true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s : présent=%v ; attendu %v", name, err == nil, want)
		}
	}
	// par taille : le PNG détouré compte dans le total
	fakeVariant(t, dir, nOld, 100, 10*24*time.Hour)
	res, err = c.Purge(0, 150)
	if err != nil || res.Removed != 1 || res.KeptBytes != 100 {
		t.Fatalf("par taille : %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, nOld)); err == nil {
		t.Error("le plus ancien (jpg) devait partir")
	}
}
