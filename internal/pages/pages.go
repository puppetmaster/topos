// Package pages publie un site généré sur une branche dédiée d'un dépôt git (GitHub
// Pages) : le contenu de la branche est remplacé par le site, mais son historique est
// conservé (le commit distant en devient le parent) et ses fichiers que le site ne
// produit pas sont repris (CNAME : domaine personnalisé). La publication ajoute un
// commit à la branche (jamais un push en force) : si elle bouge pendant l'opération (autre
// publication), la publication repart de son nouvel état, quelques fois au plus,
// plutôt que de l'écraser. Mêmes garde-fous que
// scripts/publish-pages.sh (tâche publish:pages et workflow de publication
// automatique), pour le bouton « Publier » de l'éditeur.
//
// L'accès au dépôt est celui de git sur la machine (clé SSH, gestionnaire
// d'identifiants), ou celui que l'appelant passe par Options.Env : rien n'est demandé de façon interactive (une invite bloquerait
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

// PreservedFiles : fichiers de la branche du site repris à chaque publication, parce que
// le site généré ne les produit pas. À la racine seulement. CNAME est celui où GitHub
// Pages range le domaine personnalisé : le perdre désactive le domaine du projet.
var PreservedFiles = []string{"CNAME"}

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
	// Env : variables ajoutées à chaque commande git (accès au dépôt donné par
	// github.GitEnv quand un compte GitHub est connecté).
	Env []string
	// Extra : fichiers ajoutés à la racine du site publié (nom simple, sans dossier ni
	// point initial) ; sert à reconnaître la version en ligne (internal/editor).
	Extra map[string][]byte
}

// Result : ce qui a été publié.
type Result struct {
	Commit   string   `json:"commit"`   // hash court du commit publié
	Files    int      `json:"files"`    // nombre de fichiers
	Bytes    int64    `json:"bytes"`    // taille totale
	Warnings []string `json:"warnings"` // fichiers lourds, site trop gros
}

// Publish pousse le site de siteDir (doit contenir index.html) sur o.Branch de o.URL :
// le contenu de la branche est remplacé, son historique conservé, ses fichiers non générés
// (CNAME) repris, et le push n'est jamais forcé. Le site est copié dans un dossier
// temporaire : siteDir n'est jamais modifié.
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
	for name, b := range o.Extra {
		if name == "" || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") || name != filepath.Base(name) {
			return res, fmt.Errorf("fichier ajouté au site : nom %q refusé", name)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0o644); err != nil {
			return res, err
		}
	}

	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	var sshEnv []string
	// stdout et stderr sont séparés : un avertissement de git sur stderr (chemin local,
	// clone partiel) ne doit jamais passer pour un contenu modifié.
	var stdout, stderr bytes.Buffer
	run := func(args ...string) (string, string, error) {
		full := append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "commit.gpgsign=false",
			"-c", "user.name=" + o.AuthorName, "-c", "user.email=" + o.AuthorEmail}, args...)
		cmd := exec.CommandContext(ctx, git, full...) //nolint:gosec // arguments contrôlés : adresse et branche validées, après « -- »
		cmd.Dir = tmp
		// La configuration système de git est gardée : Git pour Windows et le git d'Apple y
		// rangent le gestionnaire d'identifiants (credential.helper).
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "LC_ALL=C")
		cmd.Env = append(cmd.Env, sshEnv...)
		cmd.Env = append(cmd.Env, o.Env...)
		stdout.Reset()
		stderr.Reset()
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String()), err
	}
	// SSH sans question (phrase de passe, clé d'hôte inconnue) : un échec net plutôt qu'une
	// attente. Seulement si l'utilisateur n'a pas réglé lui-même la commande SSH (clé
	// particulière, etc.) : la sienne est respectée.
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		if v, _, _ := run("config", "--get", "core.sshCommand"); v == "" {
			sshEnv = []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes"}
		}
	}
	if _, eout, err := run("init", "-q", "-b", o.Branch); err != nil {
		return res, fmt.Errorf("git init : %s", firstLine(eout, err))
	}
	// Une autre publication peut faire avancer la branche entre la lecture et l'envoi : le
	// push est alors refusé (jamais forcé). La publication repart de la branche telle
	// qu'elle est devenue, quelques fois au plus ; toute autre erreur arrête tout.
	base := res
	base.Warnings = append([]string(nil), res.Warnings...)
	var fromRemote []string // fichiers repris du dépôt au dernier essai
	for attempt := 1; ; attempt++ {
		res = base
		res.Warnings = append([]string(nil), base.Warnings...)
		for _, f := range fromRemote {
			if err := os.Remove(filepath.Join(tmp, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return res, err
			}
		}
		fromRemote = nil
		// Base : la branche du site telle qu'elle est sur le dépôt. Son historique devient
		// celui du nouveau commit (aucun écrasement) et ses fichiers que le site ne produit
		// pas sont repris. Branche absente : première publication, la branche naît ici.
		hasRemote, err := remoteBranch(run, o)
		if err != nil {
			return res, err
		}
		if hasRemote {
			if err := fetchBranch(run, o); err != nil {
				return res, err
			}
			// HEAD devient le commit distant : celui qui va suivre en sera l'enfant, et
			// `add -A` alignera ensuite l'index sur le site.
			if _, eout, err := run("reset", "-q", "--soft", "FETCH_HEAD"); err != nil {
				return res, fmt.Errorf("git reset : %s", firstLine(eout, err))
			}
			if fromRemote, err = keepPreserved(run, tmp, &res); err != nil {
				return res, err
			}
		} else if attempt > 1 {
			// branche supprimée entre deux essais : le commit repart sans parent
			if _, eout, err := run("update-ref", "-d", "refs/heads/"+o.Branch); err != nil {
				return res, fmt.Errorf("git update-ref : %s", firstLine(eout, err))
			}
		}
		if _, eout, err := run("add", "-A"); err != nil {
			return res, fmt.Errorf("git add : %s", firstLine(eout, err))
		}
		// Publication déjà en place : rien à envoyer (pas de commit vide). L'index vient d'être
		// aligné sur le site, il se compare donc au commit distant.
		if out, eout, err := run("status", "--porcelain"); err != nil {
			return res, fmt.Errorf("git status : %s", firstLine(eout, err))
		} else if out == "" {
			if res.Commit, err = shortHead(run); err != nil {
				return res, err
			}
			return res, nil
		}
		if _, eout, err := run("commit", "-q", "-m", o.Message); err != nil {
			return res, fmt.Errorf("git commit : %s", firstLine(eout, err))
		}
		if beforePush != nil {
			beforePush(attempt)
		}
		// Jamais de force : le commit est un enfant du head distant, la branche avance. Si
		// elle a bougé entre-temps, git refuse : on recommence depuis son nouvel état.
		_, eout, err := run("push", "--", o.URL, "refs/heads/"+o.Branch+":refs/heads/"+o.Branch)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return res, errors.New("envoi trop long, abandonné")
		}
		if !concurrentUpdate(eout) {
			return res, remoteErr(eout, o.URL, "de l'envoi", err)
		}
		if attempt >= pushAttempts {
			return res, fmt.Errorf("%w (%d essais)", remoteErr(eout, o.URL, "de l'envoi", err), attempt)
		}
	}
	h, _, err := run("rev-parse", "--short", "HEAD")
	if err != nil {
		return res, fmt.Errorf("git rev-parse : %s", firstLine(h, err))
	}
	res.Commit = h
	return res, nil
}

// pushAttempts : essais d'envoi quand la branche avance pendant la publication.
const pushAttempts = 3

// beforePush : appelé juste avant chaque envoi (tests : faire avancer la branche).
var beforePush func(attempt int)

// concurrentUpdate : l'envoi est refusé parce que la branche distante a avancé (autre
// publication en même temps) ; repartir de son nouvel état a un sens.
func concurrentUpdate(out string) bool {
	l := strings.ToLower(out)
	return strings.Contains(l, "fetch first") || strings.Contains(l, "non-fast-forward") ||
		strings.Contains(l, "cannot lock ref")
}

// runFunc : une commande git exécutée dans le dossier de publication. Renvoie la sortie
// utile (stdout : seule fiable pour lire un résultat) et la sortie d'erreur (git y met ses
// messages) : un avertissement sur stderr n'est jamais un contenu modifié.
type runFunc func(args ...string) (stdout, errOut string, err error)

// scpUserRe : adresse de dépôt en forme courte ssh (utilisateur@hôte:chemin).
var scpUserRe = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:`)

// networkRemote : adresse de dépôt sur le réseau. Le filtre blob:none n'a d'effet que là :
// sur un chemin local git l'ignore et enregistre un remote promisor au nom invalide.
func networkRemote(u string) bool {
	return strings.Contains(u, "://") || scpUserRe.MatchString(u)
}

// remoteBranch : la branche du site existe-t-elle déjà sur le dépôt ? Une erreur signifie
// que le dépôt est injoignable : la publication est refusée (on ne pousse jamais « à
// l'aveugle » sur une branche qu'on n'a pas pu lire).
func remoteBranch(run runFunc, o Options) (bool, error) {
	out, eout, err := run("ls-remote", "--refs", o.URL, "refs/heads/"+o.Branch)
	if err != nil {
		return false, remoteErr(eout, o.URL, "de lecture du dépôt", err)
	}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[1] == "refs/heads/"+o.Branch && len(f[0]) == 40 {
			return true, nil
		}
	}
	return false, nil
}

// fetchBranch : récupère la branche distante, profondeur 1 et sans les blobs si le serveur
// sait filtrer : seuls les objets nécessaires (arbres, CNAME) sont téléchargés, pas le site
// précédent. Tout échec refuse la publication : la branche n'est jamais réécrite.
func fetchBranch(run runFunc, o Options) error {
	ref := "refs/heads/" + o.Branch
	attempts := [][]string{
		{"fetch", "-q", "--depth=1", "--no-tags", o.URL, ref},
		{"fetch", "-q", "--no-tags", o.URL, ref},
	}
	if networkRemote(o.URL) {
		attempts = append([][]string{{"fetch", "-q", "--depth=1", "--filter=blob:none", "--no-tags", o.URL, ref}}, attempts...)
	}
	var eout string
	var err error
	for _, args := range attempts {
		if _, eout, err = run(args...); err == nil {
			return nil
		}
		if fatalRemote(eout) {
			break // réseau ou identifiants : inutile de retenter
		}
	}
	return fmt.Errorf("branche %q présente sur le dépôt mais injoignable : publication refusée "+
		"(pour ne pas effacer son contenu) — %s", o.Branch, remoteErr(eout, o.URL, "de la récupération", err))
}

// keepPreserved : reprend de la branche distante les fichiers que le site ne produit pas, et
// les nomme. Un fichier déjà présent dans le site gagne (le site ne peut pas être amputé).
func keepPreserved(run runFunc, dir string, res *Result) ([]string, error) {
	out, eout, err := run("ls-tree", "--name-only", "FETCH_HEAD")
	if err != nil {
		return nil, fmt.Errorf("git ls-tree : %s", firstLine(eout, err))
	}
	var kept []string
	root := map[string]bool{}
	for _, n := range strings.Split(out, "\n") {
		if n = strings.TrimSpace(n); n != "" {
			root[n] = true
		}
	}
	for _, f := range PreservedFiles {
		if !root[f] {
			continue
		}
		abs := filepath.Join(dir, f)
		if _, err := os.Stat(abs); err == nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s : le fichier du dépôt est ignoré, le site fournit le sien", f))
			continue
		}
		if _, eout, err := run("checkout", "FETCH_HEAD", "--", f); err != nil {
			return kept, fmt.Errorf("reprise de %s depuis le dépôt : %s", f, firstLine(eout, err))
		}
		kept = append(kept, f)
		if st, err := os.Stat(abs); err == nil {
			res.Files++
			res.Bytes += st.Size()
		}
	}
	return kept, nil
}

// shortHead : hash court du commit récupéré du dépôt.
func shortHead(run runFunc) (string, error) {
	h, eout, err := run("rev-parse", "--short", "FETCH_HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse : %s", firstLine(eout, err))
	}
	return h, nil
}

// fatalRemote : échec d'accès au dépôt (réseau, identifiants) : retenter ne sert à rien.
func fatalRemote(out string) bool {
	l := strings.ToLower(out)
	for _, m := range []string{
		"could not resolve host", "unable to access", "network is unreachable",
		"could not read username", "authentication failed", "permission denied", "403",
		"terminal prompts disabled", "repository not found",
		"does not appear to be a git repository",
	} {
		if strings.Contains(l, m) {
			return true
		}
	}
	return false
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

// remoteErr : échec d'un accès au dépôt (lecture, récupération, envoi), adresse masquée.
func remoteErr(out, url, action string, err error) error {
	if strings.TrimSpace(out) == "" && err != nil {
		out = err.Error()
	}
	return pushError(mask(out, url), action)
}

// pushError : message lisible pour les causes courantes d'échec d'un accès au dépôt.
// action : la fin de « échec … » (« de l'envoi », « de lecture du dépôt »).
func pushError(out, action string) error {
	l := strings.ToLower(out)
	switch {
	case strings.Contains(l, "host key verification failed"):
		return fmt.Errorf("clé du serveur SSH inconnue de cette machine : connectez-vous une première fois "+
			"dans un terminal (`ssh -T git@github.com`) pour l'accepter, ou utilisez l'adresse https du dépôt — %s", firstLine(out, nil))
	case strings.Contains(l, "could not read username") || strings.Contains(l, "authentication failed") ||
		strings.Contains(l, "permission denied") || strings.Contains(l, "403") || strings.Contains(l, "terminal prompts disabled"):
		return fmt.Errorf("accès au dépôt refusé : git n'a pas d'identifiants pour ce dépôt sur cette machine "+
			"(GitHub : `gh auth login` puis `gh auth setup-git`, ou une clé SSH) — %s", firstLine(out, nil))
	case strings.Contains(l, "fetch first") || strings.Contains(l, "non-fast-forward") ||
		strings.Contains(l, "stale info") || strings.Contains(l, "cannot force-update"):
		return fmt.Errorf("la branche du dépôt a changé pendant la publication : relancez-la, "+
			"aucun commit n'a été écrasé — %s", firstLine(out, nil))
	case strings.Contains(l, "repository not found") || strings.Contains(l, "does not appear to be a git repository") ||
		strings.Contains(l, "not found"):
		return fmt.Errorf("dépôt introuvable (adresse à vérifier, ou accès refusé) — %s", firstLine(out, nil))
	case strings.Contains(l, "could not resolve host") || strings.Contains(l, "unable to access") || strings.Contains(l, "network"):
		return fmt.Errorf("réseau indisponible — %s", firstLine(out, nil))
	}
	return fmt.Errorf("échec %s : %s", action, firstLine(out, nil))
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
