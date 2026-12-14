package editor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/model"
)

// Ouvrir un topo depuis un hébergeur : copie locale (git clone) du dépôt des données d'un
// topo ou d'une bibliothèque, faite avec l'accès du compte connecté (celui de « Publier »),
// pour l'ouvrir ensuite comme n'importe quel dossier. « Publier » y reprend les mêmes
// dépôts : origin est l'adresse du dépôt copié, publish: est dans topo.yaml.
//
// Utilisé par `topo clone` et par l'accueil de l'application de bureau.

// CloneOptions : un dépôt à copier dans Dest.
type CloneOptions struct {
	// Repo : « compte/dépôt » (sur l'hébergeur du compte connecté) ou adresse git complète
	// (https, ssh ; hors de l'hébergeur du compte : accès de git sur la machine).
	Repo string
	// Dest : dossier à créer (absent ou vide).
	Dest string
	// Store : compte connecté (nil : celui de l'utilisateur) ; Client, HTTP : pour les tests.
	Store  *github.Store
	Client *github.Client
	HTTP   *http.Client
}

// Account : le compte connecté sur cette machine (nil sans compte) et son hébergeur.
func Account(st *github.Store, gh *github.Client, h *http.Client) (*github.Account, forge.Forge, error) {
	if st == nil {
		var err error
		if st, err = github.DefaultStore(); err != nil {
			return nil, nil, err
		}
	}
	a, err := st.Load()
	if err != nil || a == nil {
		return nil, nil, err
	}
	return a, forge.For(a, gh, h), nil
}

// AccountRepos : dépôts où le compte connecté peut écrire (nil, nil sans compte).
func AccountRepos(ctx context.Context, st *github.Store, gh *github.Client, h *http.Client) (*github.Account, []forge.Repo, error) {
	a, f, err := Account(st, gh, h)
	if err != nil || a == nil {
		return nil, nil, err
	}
	rs, err := f.ListRepos(ctx, a.Token)
	var out []forge.Repo
	for _, r := range rs {
		if r.CanPush {
			out = append(out, r)
		}
	}
	return a, out, err
}

// CloneName : nom de dossier proposé pour un dépôt (« compte/topo-donnees » : « topo »).
func CloneName(repo string) string {
	n := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(repo), "/"), ".git")
	if i := strings.LastIndexAny(n, "/:"); i >= 0 {
		n = n[i+1:]
	}
	if b := strings.TrimSuffix(n, "-donnees"); b != "" {
		n = b
	}
	if n == "" || n == "." || n == ".." {
		return "topo"
	}
	return n
}

// Clone copie le dépôt dans o.Dest et vérifie que c'est un topo ou une bibliothèque ; sinon
// la copie est retirée. Renvoie le dossier (absolu).
func Clone(ctx context.Context, o CloneOptions) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git est introuvable : installez-le pour copier un dépôt")
	}
	dest, err := filepath.Abs(o.Dest)
	if err != nil {
		return "", err
	}
	if ents, err := os.ReadDir(dest); err == nil && len(ents) > 0 {
		return "", fmt.Errorf("%s existe déjà et n'est pas vide : choisissez un autre dossier", dest)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	a, f, err := Account(o.Store, o.Client, o.HTTP)
	if err != nil {
		return "", err
	}
	remote, env, err := cloneSource(o.Repo, a, f)
	if err != nil {
		return "", err
	}
	_, statErr := os.Stat(dest)
	created := errors.Is(statErr, os.ErrNotExist)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// git fixe, arguments séparés par « -- » : remote est validée par cloneSource (jamais une option)
	cmd := exec.CommandContext(ctx, "git", "clone", "-q", "--no-tags", "--", remote, dest) //nolint:gosec // G204 : voir ci-dessus
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", cloneError(strings.TrimSpace(string(out)), f)
	}
	if kind, _, err := model.Classify(dest); err != nil || kind == model.KindUnknown {
		if created {
			_ = os.RemoveAll(dest)
		}
		return "", fmt.Errorf("%s n'est pas un dépôt de données de topo (ni topo.yaml ni library.yaml) : rien n'a été gardé", cleanRemote(remote))
	}
	return dest, nil
}

// cloneSource : adresse à copier et accès de git. « compte/dépôt » et les adresses https de
// l'hébergeur du compte passent par le compte ; le reste, par git sur la machine.
func cloneSource(repo string, a *github.Account, f forge.Forge) (string, []string, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return "", nil, errors.New("dépôt à copier vide")
	}
	if !strings.Contains(repo, ":") && strings.Count(repo, "/") == 1 { // compte/dépôt
		if a == nil {
			return "", nil, errors.New("aucun compte connecté : donnez l'adresse complète du dépôt, ou connectez un compte depuis « Publier »")
		}
		owner, name, _ := strings.Cut(strings.TrimSuffix(repo, ".git"), "/")
		if !forge.ValidRepoName(owner) || !forge.ValidRepoName(name) {
			return "", nil, errors.New("dépôt attendu sous la forme compte/nom")
		}
		return f.Remote(owner, name), f.GitEnv(*a), nil
	}
	if strings.HasPrefix(repo, "-") || strings.ContainsAny(repo, " \t\n") {
		return "", nil, errors.New("adresse de dépôt invalide")
	}
	if a != nil {
		if _, _, ok := f.RepoOf(repo); ok {
			return repo, f.GitEnv(*a), nil
		}
	}
	return repo, nil, nil
}

func cloneError(out string, f forge.Forge) error {
	low := strings.ToLower(out)
	name := "l'hébergeur"
	if f != nil {
		name = f.Name()
	}
	switch {
	case strings.Contains(low, "not found") || strings.Contains(low, "does not exist"):
		return errors.New("dépôt introuvable (ou ce compte n'y a pas accès)")
	case strings.Contains(low, "authentication") || strings.Contains(low, "could not read username") || strings.Contains(low, "permission denied") || strings.Contains(low, "403"):
		return fmt.Errorf("accès refusé par %s : reconnectez votre compte depuis « Publier », ou vérifiez l'accès de git sur cette machine", name)
	case strings.Contains(low, "could not resolve host") || strings.Contains(low, "unable to access"):
		return errors.New("dépôt injoignable : vérifiez la connexion à Internet")
	}
	if out == "" {
		out = "échec de git clone"
	}
	return errors.New("copie impossible : " + scrubPaths(out))
}
