package pages

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v : %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func site(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Publication vers un dépôt nu local : un commit d'identité neutre sur la branche,
// .nojekyll ajouté ; une deuxième publication ajoute un commit au lieu d'écraser la
// branche, et remplace tout le contenu.
func TestPublish(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	gitOut(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	s := site(t, map[string]string{"index.html": "<h1>v1</h1>", "assets/a.css": "x"})
	res, err := Publish(context.Background(), s, Options{URL: remote, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 || res.Commit == "" {
		t.Errorf("résultat : %+v", res)
	}
	if got := gitOut(t, remote, "log", "--format=%an <%ae>|%s", "gh-pages"); got != "topo <topo@users.noreply.github.com>|Publication du topo" {
		t.Errorf("commit : %q", got)
	}
	if got := gitOut(t, remote, "ls-tree", "-r", "--name-only", "gh-pages"); got != ".nojekyll\nassets/a.css\nindex.html" {
		t.Errorf("fichiers : %q", got)
	}
	if _, err := os.Stat(filepath.Join(s, ".nojekyll")); err == nil {
		t.Error("le dossier du site a été modifié")
	}
	s2 := site(t, map[string]string{"index.html": "<h1>v2</h1>"})
	if _, err := Publish(context.Background(), s2, Options{URL: remote, Message: "v2", WorkDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, remote, "rev-list", "--count", "gh-pages"); got != "2" {
		t.Errorf("historique : %s commits (attendu 2 : le premier conservé)", got)
	}
	if got := gitOut(t, remote, "ls-tree", "-r", "--name-only", "gh-pages"); got != ".nojekyll\nindex.html" {
		t.Errorf("fichiers de la deuxième publication : %q", got)
	}
	// Republier sans rien changer : pas de commit vide, le même hash est renvoyé.
	res3, err := Publish(context.Background(), s2, Options{URL: remote, Message: "v3", WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, remote, "rev-list", "--count", "gh-pages"); got != "2" {
		t.Errorf("historique après republication identique : %s commits (attendu 2)", got)
	}
	if res3.Commit == "" {
		t.Errorf("résultat sans changement : %+v", res3)
	}
}

// seedRemote : dépôt nu avec une branche gh-pages déjà écrite (site antérieur).
func seedRemote(t *testing.T, remote string, files map[string]string) {
	t.Helper()
	w := t.TempDir()
	gitOut(t, w, "init", "-q", "-b", "gh-pages")
	for name, body := range files {
		p := filepath.Join(w, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitOut(t, w, "add", "-A")
	gitOut(t, w, "-c", "user.name=site", "-c", "user.email=site@users.noreply.github.com",
		"-c", "commit.gpgsign=false", "commit", "-q", "-m", "site antérieur")
	gitOut(t, w, "push", "-q", remote, "gh-pages")
}

// La branche du site porte un CNAME (domaine personnalisé GitHub Pages) : la publication
// le garde, garde son historique, et ne laisse que le site.
func TestPublishPreservesCNAME(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	gitOut(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	seedRemote(t, remote, map[string]string{"index.html": "<h1>v1</h1>", "ancien.html": "x",
		"CNAME": "topos.example.org"})
	res, err := Publish(context.Background(), site(t, map[string]string{"index.html": "<h1>v2</h1>"}),
		Options{URL: remote, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, remote, "show", "gh-pages:CNAME"); got != "topos.example.org" {
		t.Errorf("CNAME : %q", got)
	}
	if got := gitOut(t, remote, "ls-tree", "-r", "--name-only", "gh-pages"); got != ".nojekyll\nCNAME\nindex.html" {
		t.Errorf("fichiers : %q (ancien.html doit avoir disparu)", got)
	}
	if got := gitOut(t, remote, "rev-list", "--count", "gh-pages"); got != "2" {
		t.Errorf("historique : %s commits (attendu 2)", got)
	}
	if res.Files != 2 {
		t.Errorf("fichiers publiés : %+v (le CNAME doit y compter)", res)
	}
}

// Un site qui produit son CNAME l'emporte sur celui du dépôt (avertissement).
func TestPublishSiteCNAMEWins(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	gitOut(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	seedRemote(t, remote, map[string]string{"index.html": "<h1>v1</h1>", "CNAME": "du-depot.example.org"})
	res, err := Publish(context.Background(),
		site(t, map[string]string{"index.html": "<h1>v2</h1>", "CNAME": "du-site.example.org"}),
		Options{URL: remote, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, remote, "show", "gh-pages:CNAME"); got != "du-site.example.org" {
		t.Errorf("CNAME : %q", got)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "CNAME") {
		t.Errorf("avertissement : %v", res.Warnings)
	}
}

// Branche présente sur le dépôt mais injoignable : la publication est refusée, la branche
// n'est pas réécrite.
func TestPublishRefusesUnreachableBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	gitOut(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	// Ref pointant vers un objet absent : ls-remote la voit, fetch échoue.
	if err := os.WriteFile(filepath.Join(remote, "refs", "heads", "gh-pages"),
		[]byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Publish(context.Background(), site(t, map[string]string{"index.html": "x"}),
		Options{URL: remote, WorkDir: t.TempDir()})
	if err == nil {
		t.Fatal("publication acceptée vers une branche injoignable")
	}
	if !strings.Contains(err.Error(), "publication refusée") {
		t.Errorf("message : %v", err)
	}
	got, err := os.ReadFile(filepath.Join(remote, "refs", "heads", "gh-pages"))
	if err != nil || strings.TrimSpace(string(got)) != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Errorf("la branche a été modifiée : %q (%v)", got, err)
	}
}

func TestPublishRefuses(t *testing.T) {
	remote := filepath.Join(t.TempDir(), "r.git")
	ok := site(t, map[string]string{"index.html": "x"})
	for name, c := range map[string]struct {
		dir string
		o   Options
	}{
		"branche main":   {ok, Options{URL: remote, Branch: "main"}},
		"jeton dans URL": {ok, Options{URL: "https://u:tok@github.com/a/b.git"}},
		"pas un site":    {site(t, map[string]string{"a.html": "x"}), Options{URL: remote}},
		"fichier caché":  {site(t, map[string]string{"index.html": "x", ".env": "SECRET"}), Options{URL: remote}},
		"dossier caché":  {site(t, map[string]string{"index.html": "x", ".git/config": "x"}), Options{URL: remote}},
	} {
		if _, err := Publish(context.Background(), c.dir, c.o); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	link := site(t, map[string]string{"index.html": "x"})
	if err := os.Symlink("/etc/passwd", filepath.Join(link, "p")); err == nil {
		if _, err := Publish(context.Background(), link, Options{URL: remote}); err == nil || !strings.Contains(err.Error(), "lien symbolique") {
			t.Errorf("lien symbolique : %v", err)
		}
	}
}

// L'adresse du dépôt n'apparaît jamais dans un message d'erreur.
func TestPublishMasksURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	missing := filepath.Join(t.TempDir(), "secret-name", "absent.git")
	_, err := Publish(context.Background(), site(t, map[string]string{"index.html": "x"}), Options{URL: missing, WorkDir: t.TempDir()})
	if err == nil {
		t.Fatal("publication vers un dépôt absent acceptée")
	}
	if strings.Contains(err.Error(), "secret-name") {
		t.Errorf("adresse affichée : %v", err)
	}
	if got := mask("fatal: unable to access 'https://user:pw@h.example/x.git/'", "https://h.example/x.git"); strings.Contains(got, "pw") {
		t.Errorf("identifiant affiché : %q", got)
	}
}

// Une commande SSH réglée dans git (core.sshCommand : clé particulière…) est respectée ;
// une clé d'hôte inconnue donne un message qui explique quoi faire.
func TestPublishKeepsUserSSHCommand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "appel")
	fake := filepath.Join(dir, "fake-ssh")
	script := "#!/bin/sh\ntouch '" + marker + "'\necho 'Host key verification failed.' >&2\nexit 255\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[core]\n\tsshCommand = "+fake+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	for _, k := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		t.Setenv(k, "") // rétabli à la fin du test
		_ = os.Unsetenv(k)
	}
	_, err := Publish(context.Background(), site(t, map[string]string{"index.html": "x"}), Options{URL: "git@example.invalid:moi/topo.git", WorkDir: t.TempDir()})
	if err == nil {
		t.Fatal("envoi réussi vers un faux serveur")
	}
	if _, statErr := os.Stat(marker); statErr != nil {
		t.Errorf("commande SSH de l'utilisateur ignorée : %v", err)
	}
	if !strings.Contains(err.Error(), "clé du serveur SSH inconnue") {
		t.Errorf("message : %v", err)
	}
}

// Les échecs d'accès au dépôt sont traduits (et l'adresse reste masquée). Le cas le plus
// important : git refuse un push non avance-rapide parce que la branche a bougé pendant
// l'opération — l'utilisateur doit relancer, aucun contenu n'a été écrasé.
func TestPublishErrorMessages(t *testing.T) {
	for _, c := range []struct{ out, want string }{
		{"! [rejected]   gh-pages -> gh-pages (fetch first)", "branche du dépôt a changé pendant la publication"},
		{"error: failed to push some refs to 'x' (non-fast-forward)", "branche du dépôt a changé pendant la publication"},
		{"ERROR: Repository not found.", "dépôt introuvable"},
		{"fatal: could not read Username for 'https://github.com': terminal prompts disabled", "accès au dépôt refusé"},
		{"fatal: Could not resolve host: github.com", "réseau indisponible"},
		{"Host key verification failed.", "clé du serveur SSH inconnue"},
		{"! [rejected] gh-pages -> gh-pages", "échec de l'envoi"},
	} {
		err := pushError(c.out, "de l'envoi")
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q → %v, attendu %q", c.out, err, c.want)
		}
	}
	// sortie vide sur stderr : c'est le message de la commande git qui sert
	if got := remoteErr("", "https://h.example/x.git", "de l'envoi", errors.New("boom")); !strings.Contains(got.Error(), "boom") {
		t.Errorf("erreur ignorée : %v", got)
	}
	for _, got := range []error{
		remoteErr("unable to access 'https://u:pw@h.example/x.git/': boom", "https://u:pw@h.example/x.git", "de l'envoi", nil),
		remoteErr("", "https://u:pw@h.example/x.git", "de l'envoi", errors.New("boom https://u:pw@h.example/x.git")),
	} {
		if s := got.Error(); strings.Contains(s, "pw") || strings.Contains(s, "h.example") {
			t.Errorf("adresse affichée : %q", s)
		}
	}
}
