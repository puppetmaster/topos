package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Récupération seule : avance rapide, attente tant qu'un fichier suivi est modifié, fusion
// de versions indépendantes sans rien envoyer, conflit annulé sans rien toucher.
func TestPull(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "data.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(dir, name string) string {
		t.Helper()
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	commit := func(r *Repo, msg string) {
		t.Helper()
		if _, err := r.Commit(msg, Author{Name: "Test"}); err != nil {
			t.Fatal(err)
		}
	}
	a := t.TempDir()
	ra, err := Init(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ra.Pull(ctx, SyncOptions{}); err == nil {
		t.Fatal("récupération sans dépôt distant acceptée")
	}
	if err := ra.SetRemote(bare); err != nil {
		t.Fatal(err)
	}
	write(a, "x.yaml", "un\n")
	write(a, "y.yaml", "deux\n")
	commit(ra, "v1")
	// branche jamais envoyée : rien à récupérer, rien d'envoyé
	if res, err := ra.Pull(ctx, SyncOptions{}); err != nil || res.Behind != 0 || res.Merged != 0 || res.Busy || res.Authors != nil {
		t.Fatalf("avant envoi : %+v %v", res, err)
	}
	if n := ra.Ahead(); n != -1 {
		t.Fatalf("Pull a envoyé : Ahead = %d", n)
	}
	if _, err := ra.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(t.TempDir(), "b")
	if out, err := exec.Command("git", "clone", "-q", bare, b).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rb, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	write(b, "x.yaml", "un (b)\n")
	commit(rb, "b1")
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	// modification non versionnée d'un fichier suivi : rien n'est fusionné
	write(a, "y.yaml", "deux (a, en cours)\n")
	locked := 0
	lock := func() func() { locked++; return func() {} }
	res, err := ra.Pull(ctx, SyncOptions{Lock: lock})
	if err != nil || !res.Busy || res.Behind != 1 || res.Merged != 0 || locked != 1 || len(res.Authors) != 1 {
		t.Fatalf("modifications en cours : %+v %v (verrou %d)", res, err, locked)
	}
	if read(a, "x.yaml") != "un\n" {
		t.Error("x.yaml fusionné malgré des modifications en cours")
	}
	// une fois versionnée : fusion (versions des deux côtés), sans envoi
	commit(ra, "a1")
	res, err = ra.Pull(ctx, SyncOptions{Author: Author{Name: "Test"}})
	if err != nil || res.Merged != 1 || res.Behind != 0 || res.Busy {
		t.Fatalf("fusion : %+v %v", res, err)
	}
	if read(a, "x.yaml") != "un (b)\n" || read(a, "y.yaml") != "deux (a, en cours)\n" {
		t.Errorf("après fusion : x=%q y=%q", read(a, "x.yaml"), read(a, "y.yaml"))
	}
	if n := ra.Ahead(); n != 2 { // a1 et la version de fusion, pas envoyées
		t.Errorf("Ahead après fusion = %d", n)
	}
	if out, _ := exec.Command("git", "-C", bare, "log", "--format=%s", "main").Output(); strings.Contains(string(out), "a1") {
		t.Error("Pull a envoyé des versions")
	}
	if _, err := ra.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	// avance rapide côté b
	if res, err := rb.Pull(ctx, SyncOptions{}); err != nil || res.Merged != 2 {
		t.Fatalf("avance rapide : %+v %v", res, err)
	}
	if read(b, "y.yaml") != "deux (a, en cours)\n" {
		t.Errorf("b/y.yaml = %q", read(b, "y.yaml"))
	}
	// rien de neuf
	if res, err := rb.Pull(ctx, SyncOptions{}); err != nil || res.Behind != 0 || res.Merged != 0 || res.Busy || res.Authors != nil {
		t.Fatalf("rien de neuf : %+v %v", res, err)
	}

	// conflit : mêmes lignes des deux côtés, rien ne change
	write(b, "x.yaml", "conflit b\n")
	commit(rb, "b2")
	if _, err := rb.Sync(ctx, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	write(a, "x.yaml", "conflit a\n")
	commit(ra, "a2")
	res, err = ra.Pull(ctx, SyncOptions{Author: Author{Name: "Test"}})
	if !errors.Is(err, ErrConflict) || res.Merged != 0 {
		t.Fatalf("conflit : %+v %v", res, err)
	}
	if read(a, "x.yaml") != "conflit a\n" {
		t.Errorf("x.yaml après conflit = %q", read(a, "x.yaml"))
	}
	if st, _ := exec.Command("git", "-C", a, "status", "--porcelain").Output(); len(st) != 0 {
		t.Errorf("fusion pas annulée : %s", st)
	}
}
