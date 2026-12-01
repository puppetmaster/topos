package fsstore_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/fsstore"
	"github.com/puppetmaster/topos/internal/store/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (store.Store, func(string)) {
		dir := t.TempDir()
		return fsstore.New(dir), func(d string) {
			if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// Propre au disque : sauvegarde .bak de l'état d'avant la première écriture de la
// session, version = date de modification, lien remplacé sans être suivi.
func TestDiskRules(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := fsstore.New(dir)
	p := filepath.Join(dir, "a.yaml")
	if err := os.WriteFile(p, []byte("x: 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, v, err := s.Read(ctx, "a.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); fsstore.VersionOf(st.ModTime().UnixNano()) != v {
		t.Errorf("version %q ≠ date du fichier", v)
	}
	v, err = s.Write(ctx, "a.yaml", []byte("x: 1\n"), v)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(ctx, "a.yaml", []byte("x: 2\n"), v); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p + ".bak"); string(b) != "x: 0\n" {
		t.Errorf(".bak : %q (attendu l'état d'avant la session)", b)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Errorf("mode perdu : %v", st.Mode())
	}
	// lien vers l'extérieur : lu à travers, remplacé (jamais suivi) à l'écriture
	out := filepath.Join(t.TempDir(), "cible.yaml")
	if err := os.WriteFile(out, []byte("c: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(dir, "lien.yaml")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	b, lv, err := s.Read(ctx, "lien.yaml")
	if err != nil || string(b) != "c: 1\n" {
		t.Fatalf("lecture à travers le lien : %q %v", b, err)
	}
	if _, err := s.Write(ctx, "lien.yaml", []byte("c: 2\n"), lv); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "c: 1\n" {
		t.Errorf("cible du lien modifiée : %q", b)
	}
	if fsstore.VersionOf(0) != store.Any || fsstore.Nano(fsstore.VersionOf(42)) != 42 || fsstore.Nano("*") != 0 {
		t.Error("conversions de version")
	}
}
