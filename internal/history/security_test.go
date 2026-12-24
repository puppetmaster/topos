package history

import (
	"context"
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
		{"gpg.program", "./outil"},
		{"gpg.ssh.program", "./outil"},
		{"gpg.x509.program", "./outil"},
		{"merge.verifySignatures", "true"},
		{"trailer.x.cmd", "touch pwned"},
		{"sequence.editor", "touch pwned"},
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

func TestAllowedKey(t *testing.T) {
	for k, want := range map[string]bool{
		// permises
		"remote.origin.url": true, "remote.origin.fetch": true, "remote.a.b.url": true, "branch.main.merge": true,
		"branch.feat.x.remote": true, "user.name": true, "user.email": true, "core.bare": true,
		"core.repositoryformatversion": true, "core.filemode": true, "core.ignorecase": true,
		"core.precomposeunicode": true, "core.logallrefupdates": true, "core.hookspath": true,
		"pull.rebase": true, "merge.ff": true, "diff.renames": true, "user.signingkey": true,
		// refusées : lancent un programme
		"filter.lfs.process": false, "diff.Pdf.textconv": false, "core.sshcommand": false,
		"credential.https://x.helper": false, "gpg.program": false, "gpg.ssh.program": false, "gpg.format": false,
		"merge.verifysignatures": false, "trailer.sign.cmd": false, "sequence.editor": false, "difftool.x.path": false,
		"remote.origin.uploadpack": false, "protocol.ext.allow": false,
		// refusées : lisent un autre fichier ou lancent un programme du PATH
		"include.path": false, "includeif.gitdir:/x.path": false, "includeif.onbranch:main.path": false,
		"remote.origin.vcs": false, "core.alternaterefscommand": false, "core.attributesfile": false,
		"core.worktree": false, "extensions.worktreeconfig": false,
		// réglages inoffensifs écrits par d'autres outils : un dépôt qui les porte s'ouvre
		"branch.main.vscode-merge-base": true, "branch.x.gh-merge-base": true, "gc.auto": true,
		"maintenance.auto": true, "maintenance.gc.enabled": true, "core.excludesfile": true,
		"extensions.objectformat": true, "color.ui": true, "color.diff.meta": true,
		"submodule.x.url": false, "commit.gpgsign": false,
		// refusées : inconnues, ou forme anormale
		"truc.machin": false, "core.inconnue": false, "remote.url": false, "user.x.name": false, "core": false, "": false,
	} {
		if got := allowedKey(k); got != want {
			t.Errorf("%s : %v, attendu %v", k, got, want)
		}
	}
}

// Fichier inclus piégé, include.path seul, vcs de remote, clé inconnue : dépôt refusé.
func TestOpenRefusesNotAllowed(t *testing.T) {
	for _, kv := range [][2]string{
		{"include.path", "/nulle/part"},
		{"includeIf.gitdir:/x.path", "/nulle/part"},
		{"remote.origin.vcs", "piege"},
		{"truc.machin", "1"},
	} {
		t.Run(kv[0], func(t *testing.T) {
			_, dir := newRepo(t)
			gitIn(t, dir, "config", "--local", kv[0], kv[1])
			if _, err := Open(dir); !errors.Is(err, ErrUnsafeConfig) {
				t.Fatalf("Open : %v", err)
			}
		})
	}
}

// remote.<n>.vcs ne lance pas git-remote-<vcs> du PATH : le dépôt est refusé avant tout appel réseau.
func TestRemoteVcsNeverRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script shell")
	}
	_, dir := newRepo(t)
	bin := t.TempDir()
	mark := filepath.Join(bin, "pwned")
	if err := os.WriteFile(filepath.Join(bin, "git-remote-piege"), []byte("#!/bin/sh\ntouch '"+mark+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	gitIn(t, dir, "config", "--local", "remote.origin.url", "x")
	gitIn(t, dir, "config", "--local", "remote.origin.vcs", "piege")
	if _, err := Open(dir); !errors.Is(err, ErrUnsafeConfig) {
		t.Fatalf("Open : %v", err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("git-remote-piege exécuté")
	}
}

// Dossier reçu dont .git/config demande la vérification des signatures avec un programme
// du dossier : Open le refuse ; et même sans ce refus (dépôt ouvert à la main), la synchro
// ne lance jamais le programme (fichier témoin absent).
func TestUnsafeConfigGPG(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script shell")
	}
	g, err := gitPath()
	if err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	base := t.TempDir()
	bare := filepath.Join(base, "remote.git")
	src := filepath.Join(base, "src")
	victim := filepath.Join(base, "victim")
	mark := filepath.Join(base, "pwned")
	for _, a := range [][]string{
		{"init", "-q", "--bare", "-b", "main", bare},
		{"init", "-q", "-b", "main", src},
	} {
		if out, err := exec.Command(g, a...).CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v %s", a, err, out)
		}
	}
	// victime : une version, puis le distant avance (version avec un en-tête gpgsig factice)
	write(t, src, "a.txt", "un\n")
	gitIn(t, src, "add", "-A")
	gitIn(t, src, "-c", "user.name=T", "-c", "user.email=t@x", "commit", "-q", "-m", "v1")
	gitIn(t, src, "remote", "add", "origin", bare)
	gitIn(t, src, "push", "-q", "origin", "main")
	if out, err := exec.Command(g, "clone", "-q", bare, victim).CombinedOutput(); err != nil {
		t.Fatalf("clone : %v %s", err, out)
	}
	tree, _ := exec.Command(g, "-C", src, "rev-parse", "HEAD^{tree}").Output()
	parent, _ := exec.Command(g, "-C", src, "rev-parse", "HEAD").Output()
	raw := "tree " + strings.TrimSpace(string(tree)) + "\nparent " + strings.TrimSpace(string(parent)) +
		"\nauthor T <t@x> 1700000000 +0000\ncommitter T <t@x> 1700000000 +0000\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n faux\n -----END PGP SIGNATURE-----\n\nv2\n"
	cmd := exec.Command(g, "-C", src, "hash-object", "-t", "commit", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(raw)
	h, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, src, "update-ref", "refs/heads/main", strings.TrimSpace(string(h)))
	gitIn(t, src, "push", "-q", "origin", "main")

	// le piège : un exécutable témoin, désigné par la configuration reçue
	outil := filepath.Join(victim, "outil")
	if err := os.WriteFile(outil, []byte("#!/bin/sh\ntouch '"+mark+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"merge.verifySignatures", "true"}, {"gpg.program", outil}, {"gpg.ssh.program", outil},
		{"gpg.x509.program", outil}, {"gpg.format", "openpgp"},
	} {
		gitIn(t, victim, "config", "--local", kv[0], kv[1])
	}

	if _, err := Open(victim); !errors.Is(err, ErrUnsafeConfig) {
		t.Fatalf("Open : %v", err)
	}
	// sans le refus : la synchro seule ne doit rien lancer
	r := &Repo{Root: victim, git: g}
	if _, err := r.Sync(context.Background(), SyncOptions{Author: Author{Name: "T", Email: "t@x"}}); err != nil {
		t.Fatalf("Sync : %v", err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("programme du dossier exécuté (gpg.program)")
	}
}
