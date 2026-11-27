// Package pages publie un site généré sur une branche dédiée d'un dépôt git (GitHub
// Pages) : un commit unique, d'une identité neutre, poussé en force. Même logique et
// mêmes garde-fous que scripts/publish-pages.sh (tâche publish:pages et workflow de
// publication automatique), pour le bouton « Publier » de l'éditeur.
//
// L'accès au dépôt est celui de git sur la machine (clé SSH, gestionnaire
// d'identifiants) : rien n'est demandé de façon interactive (une invite bloquerait
// l'éditeur) et l'adresse du dépôt n'apparaît jamais dans les messages.
package pages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/model"
)

// Plafonds de GitHub : avertissement au-delà de 50 Mo par fichier, refus à 100 Mo ;
// un site Pages devrait rester sous 1 Go.
const (
	WarnFileBytes = 50 * 1000 * 1000
	MaxFileBytes  = 100 * 1000 * 1000
	WarnSiteBytes = 1000 * 1000 * 1000
)

// Options de publication.
type Options struct {
	URL     string // dépôt cible (voir model.ValidPagesRemote)
	Branch  string // branche dédiée (défaut gh-pages)
	Message string // message du commit (défaut « Publication du topo »)
	// Identité NEUTRE du commit (défaut topo, topo@users.noreply.github.com) : jamais
	// celle de la machine.
	AuthorName, AuthorEmail string
	// Timeout borne le push (défaut 10 minutes).
	Timeout time.Duration
	// WorkDir : où créer la copie de travail (défaut : dossier temporaire du système ;
	// un site avec PDF peut peser des centaines de Mo).
	WorkDir string
}

// Result : ce qui a été publié.
type Result struct {
	Commit   string   `json:"commit"`   // hash court du commit publié
	Files    int      `json:"files"`    // nombre de fichiers
	Bytes    int64    `json:"bytes"`    // taille totale
	Warnings []string `json:"warnings"` // fichiers lourds, site trop gros
}

// Publish pousse le site de siteDir (doit contenir index.html) sur o.Branch de o.URL.
// Le site est copié dans un dossier temporaire : siteDir n'est jamais modifié.
func Publish(ctx context.Context, siteDir string, o Options) (Result, error) {
	var res Result
	if o.Branch == "" {
		o.Branch = model.DefaultPagesBranch
	}
	if err := model.ValidPagesBranch(o.Branch); err != nil {
		return res, err
	}
	if err := model.ValidPagesRemote(o.URL); err != nil {
		return res, err
	}
	if o.Message == "" {
		o.Message = "Publication du topo"
	}
	if o.AuthorName == "" {
		o.AuthorName = "topo"
	}
	if o.AuthorEmail == "" {
		o.AuthorEmail = "topo@users.noreply.github.com"
	}
	if o.Timeout <= 0 {
		o.Timeout = 10 * time.Minute
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return res, errors.New("git est introuvable : installez-le pour publier")
	}
	if err := checkSite(siteDir, &res); err != nil {
		return res, err
	}

	tmp, err := os.MkdirTemp(o.WorkDir, "topo-pages-")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.CopyFS(tmp, os.DirFS(siteDir)); err != nil {
		return res, fmt.Errorf("copie du site : %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".nojekyll"), nil, 0o644); err != nil {
		return res, err
	}

	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	var sshEnv []string
	run := func(args ...string) (string, error) {
		full := append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "commit.gpgsign=false",
			"-c", "user.name=" + o.AuthorName, "-c", "user.email=" + o.AuthorEmail}, args...)
		cmd := exec.CommandContext(ctx, git, full...) //nolint:gosec // arguments contrôlés : adresse et branche validées, après « -- »
		cmd.Dir = tmp
		// La configuration système de git est gardée : Git pour Windows et le git d'Apple y
		// rangent le gestionnaire d'identifiants (credential.helper).
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "LC_ALL=C")
		cmd.Env = append(cmd.Env, sshEnv...)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		return strings.TrimSpace(out.String()), err
	}
	// SSH sans question (phrase de passe, clé d'hôte inconnue) : un échec net plutôt qu'une
	// attente. Seulement si l'utilisateur n'a pas réglé lui-même la commande SSH (clé
	// particulière, etc.) : la sienne est respectée.
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		if v, _ := run("config", "--get", "core.sshCommand"); v == "" {
			sshEnv = []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes"}
		}
	}
	steps := [][]string{
		{"init", "-q", "-b", o.Branch},
		{"add", "-A"},
		{"commit", "-q", "-m", o.Message},
	}
	for _, a := range steps {
		if out, err := run(a...); err != nil {
			return res, fmt.Errorf("git %s : %s", a[0], firstLine(out, err))
		}
	}
	if out, err := run("push", "-f", "--", o.URL, "refs/heads/"+o.Branch+":refs/heads/"+o.Branch); err != nil {
		if ctx.Err() != nil {
			return res, errors.New("envoi trop long, abandonné")
		}
		return res, pushError(mask(out, o.URL))
	}
	h, err := run("rev-parse", "--short", "HEAD")
	if err != nil {
		return res, fmt.Errorf("git rev-parse : %s", firstLine(h, err))
	}
	res.Commit = h
	return res, nil
}

// checkSite : site généré (index.html), sans fichier caché ni lien symbolique, aucun
// fichier de 100 Mo ou plus ; compte fichiers et taille, avertit des fichiers lourds.
func checkSite(dir string, res *Result) error {
	st, err := os.Stat(filepath.Join(dir, "index.html"))
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("index.html absent : %s n'est pas un site généré", filepath.Base(dir))
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(d.Name(), ".") && d.Name() != ".nojekyll" {
			return fmt.Errorf("fichier ou dossier caché dans le site (refusé) : %s", rel)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("lien symbolique dans le site (refusé) : %s", rel)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("fichier spécial dans le site (refusé) : %s", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		n := info.Size()
		switch {
		case n >= MaxFileBytes:
			return fmt.Errorf("%s pèse %d Mo : GitHub refuse les fichiers de 100 Mo et plus", rel, n/1000000)
		case n >= WarnFileBytes:
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s pèse %d Mo (GitHub avertit au-delà de 50 Mo)", rel, n/1000000))
		}
		res.Files++
		res.Bytes += n
		return nil
	})
	if err != nil {
		return err
	}
	if res.Bytes > WarnSiteBytes {
		res.Warnings = append(res.Warnings, fmt.Sprintf("le site pèse %d Mo (GitHub Pages recommande moins de 1 Go)", res.Bytes/1000000))
	}
	return nil
}

var userinfoRe = regexp.MustCompile(`(://)[^/@\s]*@`)

// mask retire de la sortie de git l'adresse du dépôt (avec ou sans schéma) et tout
// identifiant d'URL.
func mask(out, url string) string {
	if url != "" {
		out = strings.ReplaceAll(out, url, "(dépôt)")
		if i := strings.Index(url, "://"); i >= 0 {
			out = strings.ReplaceAll(out, url[i+3:], "(dépôt)")
		}
	}
	return userinfoRe.ReplaceAllString(out, "${1}***@")
}

// pushError : message lisible pour les causes courantes d'échec de l'envoi.
func pushError(out string) error {
	l := strings.ToLower(out)
	switch {
	case strings.Contains(l, "host key verification failed"):
		return fmt.Errorf("clé du serveur SSH inconnue de cette machine : connectez-vous une première fois "+
			"dans un terminal (`ssh -T git@github.com`) pour l'accepter, ou utilisez l'adresse https du dépôt — %s", firstLine(out, nil))
	case strings.Contains(l, "could not read username") || strings.Contains(l, "authentication failed") ||
		strings.Contains(l, "permission denied") || strings.Contains(l, "403") || strings.Contains(l, "terminal prompts disabled"):
		return fmt.Errorf("accès au dépôt refusé : git n'a pas d'identifiants pour ce dépôt sur cette machine "+
			"(GitHub : `gh auth login` puis `gh auth setup-git`, ou une clé SSH) — %s", firstLine(out, nil))
	case strings.Contains(l, "repository not found") || strings.Contains(l, "does not appear to be a git repository") ||
		strings.Contains(l, "not found"):
		return fmt.Errorf("dépôt introuvable (adresse à vérifier, ou accès refusé) — %s", firstLine(out, nil))
	case strings.Contains(l, "could not resolve host") || strings.Contains(l, "unable to access") || strings.Contains(l, "network"):
		return fmt.Errorf("réseau indisponible — %s", firstLine(out, nil))
	}
	return fmt.Errorf("échec de l'envoi : %s", firstLine(out, nil))
}

func firstLine(out string, err error) string {
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "hint:") {
			if len(l) > 300 {
				l = l[:300] + "…"
			}
			return l
		}
	}
	if err != nil {
		return err.Error()
	}
	return "erreur inconnue"
}
