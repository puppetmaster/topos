package history

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// gitIn lance git dans dir (préparation des tests, hors des garde-fous de run).
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v\n%s", args, err, out)
	}
}

// Une configuration locale qui lance des commandes : dépôt refusé, rien exécuté.
func TestOpenRefusesUnsafeLocalConfig(t *testing.T) {
	for _, kv := range [][2]string{
		{"filter.x.clean", "touch pwned"},
		{"diff.x.textconv", "touch pwned"},
		{"diff.external", "touch pwned"},
		{"credential.helper", "!touch pwned"},
		{"core.sshCommand", "touch pwned"},
		{"protocol.ext.allow", "always"},
		{"remote.origin.uploadpack", "touch pwned"},
		{"merge.x.driver", "touch pwned"},
	} {
		t.Run(kv[0], func(t *testing.T) {
			_, dir := newRepo(t)
			gitIn(t, dir, "config", "--local", kv[0], kv[1])
			_, err := Open(dir)
			if !errors.Is(err, ErrUnsafeConfig) || !strings.Contains(err.Error(), strings.ToLower(kv[0])) {
				t.Fatalf("Open : %v", err)
			}
			if _, err := Init(dir); !errors.Is(err, ErrUnsafeConfig) {
				t.Fatalf("Init : %v", err)
			}
		})
	}
}

// Une clé dangereuse cachée dans un fichier inclus est vue aussi.
func TestOpenRefusesUnsafeInclude(t *testing.T) {
	_, dir := newRepo(t)
	inc := filepath.Join(dir, ".git", "piege")
	if err := os.WriteFile(inc, []byte("[filter \"x\"]\n\tclean = touch pwned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "config", "--local", "include.path", inc)
	if _, err := Open(dir); !errors.Is(err, ErrUnsafeConfig) {
		t.Fatalf("Open : %v", err)
	}
}

// Réglages locaux ordinaires (dépôt distant, branche suivie, identité) : acceptés.
func TestOpenAcceptsOrdinaryLocalConfig(t *testing.T) {
	_, dir := newRepo(t)
	gitIn(t, dir, "config", "--local", "remote.origin.url", "https://example.invalid/a/b.git")
	gitIn(t, dir, "config", "--local", "branch.main.remote", "origin")
	gitIn(t, dir, "config", "--local", "user.name", "Moi")
	gitIn(t, dir, "config", "--local", "core.hooksPath", ".husky")
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
}

// core.fsmonitor du dépôt n'est jamais lancé (neutralisé par -c).
func TestFsmonitorNeverRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script shell")
	}
	r, dir := newRepo(t)
	mark := filepath.Join(t.TempDir(), "pwned")
	script := filepath.Join(t.TempDir(), "mon.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+mark+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "config", "--local", "core.fsmonitor", script)
	write(t, dir, "topo.yaml", "title: T\n")
	r2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r2.Changes(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit("v1", Author{Name: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("fsmonitor exécuté")
	}
}

func TestUnsafeKey(t *testing.T) {
	for k, want := range map[string]bool{
		"filter.lfs.process": true, "diff.Pdf.textconv": true, "core.sshcommand": true, "credential.https://x.helper": true,
		"remote.origin.url": false, "core.hookspath": false, "user.name": false, "branch.main.merge": false, "diff.renames": false,
	} {
		if got := unsafeKey(k); got != want {
			t.Errorf("%s : %v", k, got)
		}
	}
}
