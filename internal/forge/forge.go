// Package forge : les hébergeurs de dépôts git où l'éditeur sauvegarde les données d'un
// topo et publie son site (bouton « Publier »).
//
// Deux familles :
//   - GitHub (github.com) : connexion par code (internal/github), site sur GitHub Pages
//     (branche gh-pages), mise en ligne suivie par l'API, publication automatique par
//     GitHub Actions ;
//   - Forgejo et Gitea (Codeberg, ou toute instance) : connexion par un jeton créé sur
//     l'instance, même API pour les dépôts. Site sur Codeberg Pages (branche pages, envoyée aussi à git-pages : PagesUpload) pour
//     codeberg.org ; une autre instance n'héberge pas de site (données seulement).
//
// L'éditeur ne connaît que l'interface Forge ; le compte connecté (Account) dit laquelle.
package forge

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/puppetmaster/topos/internal/github"
)

// Account : compte connecté (rangé sur la machine par github.Store, jamais envoyé au
// navigateur). Forge vide : GitHub.
type Account = github.Account

// Erreurs communes à toutes les forges.
var (
	ErrAuth     = github.ErrAuth     // jeton refusé : se reconnecter
	ErrNotFound = github.ErrNotFound // dépôt ou compte introuvable
)

// ScopeError : jeton valable, mais sans un droit dont topo a besoin (Forgejo : « token does
// not have at least one of required scope(s): [write:user] »). Remède : un nouveau jeton avec
// les droits indiqués par TokenHelp.
type ScopeError struct{ Forge, Msg string }

func (e *ScopeError) Error() string {
	return "le jeton donné à croquis n'a pas tous les droits nécessaires sur " + e.Forge + " (" + e.Msg + ")"
}

// authError : jeton refusé par une forge nommée (errors.Is(err, ErrAuth) ; le message
// d'ErrAuth parle de GitHub).
type authError struct{ forge string }

func (e *authError) Error() string        { return "accès refusé par " + e.forge + " : reconnectez-vous" }
func (e *authError) Is(target error) bool { return target == ErrAuth }

// User : le compte d'un jeton.
type User struct {
	Login string
	Name  string
}

// Repo : un dépôt.
type Repo struct {
	Owner, Name string
	Private     bool
	CanPush     bool
}

// FullName : « compte/dépôt ».
func (r Repo) FullName() string { return r.Owner + "/" + r.Name }

// Forge : un hébergeur.
type Forge interface {
	Kind() string // "github" | "forgejo"
	Name() string // nom montré à l'utilisateur : GitHub, Codeberg, git.exemple.org
	User(ctx context.Context, token string) (User, error)
	GetRepo(ctx context.Context, token, owner, name string) (Repo, error)
	// ListRepos : dépôts accessibles au compte du jeton (100 au plus).
	ListRepos(ctx context.Context, token string) ([]Repo, error)
	// CreateRepo : dépôt du compte du jeton (org vide) ou d'une organisation.
	CreateRepo(ctx context.Context, token, org, name, description string, private bool) (Repo, error)
	// Remote : adresse git (https) d'un dépôt ; RepoOf : l'inverse (ok faux pour une
	// adresse d'un autre hébergeur).
	Remote(owner, name string) string
	RepoOf(remote string) (owner, name string, ok bool)
	// GitEnv : accès de git aux dépôts de l'hébergeur, le temps d'une commande.
	GitEnv(a Account) []string

	// Site statique. PagesBranch vide : l'hébergeur ne publie pas de site.
	PagesBranch() string
	PagesURL(owner, name string) string
	// EnablePages active le site sur la branche (rien à faire chez certains) et renvoie
	// son adresse.
	EnablePages(ctx context.Context, token, owner, name, branch string) (string, error)
}

// Entry : une entrée d'un dossier de dépôt (Type : file, dir…).
type Entry = github.Entry

// ContentReader : lecture d'un dépôt sur la branche par défaut, sans le copier : le fichier
// (contenu) ou le dossier (entrées) au chemin path ; ErrNotFound s'il n'existe pas.
type ContentReader interface {
	Contents(ctx context.Context, token, owner, name, path string) ([]byte, []Entry, error)
}

// PagesBuilds : l'hébergeur dit quand une version du site est en ligne (GitHub). Sans
// lui, l'éditeur lit un fichier témoin sur le site publié.
type PagesBuilds interface {
	PagesLive(ctx context.Context, token, owner, name, commit string) (live bool, failure string, err error)
}

// PagesUpload : l'hébergeur reçoit le site construit directement, après l'envoi de la
// branche du site (Codeberg : git-pages).
type PagesUpload interface {
	UploadPages(ctx context.Context, token, owner, name, dir string, extra map[string][]byte) error
}

// TokenLogin : l'hébergeur se connecte par un jeton à créer sur sa page TokenURL.
type TokenLogin interface {
	TokenURL() string
	TokenHelp() string // droits à cocher
}

// For : la forge du compte (gh : client GitHub ; h : client HTTP des autres forges ; nil :
// par défaut, les tests y mettent les leurs).
func For(a *Account, gh *github.Client, h *http.Client) Forge {
	if a != nil && a.Forge == KindForgejo {
		return NewForgejo(a.URL, h)
	}
	return NewGitHub(gh)
}

// Noms des familles.
const (
	KindGitHub  = "github"
	KindForgejo = "forgejo"
)

// ValidRepoName : nom de compte ou de dépôt acceptable dans une adresse.
func ValidRepoName(s string) bool { return github.ValidRepoName(s) }

// repoOfHost : compte et dépôt d'une adresse https de l'hôte (ok faux sinon).
func repoOfHost(remote, host, prefix string) (owner, name string, ok bool) {
	u, err := url.Parse(remote)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, host) || u.User != nil {
		return "", "", false
	}
	p := strings.Trim(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), "/")
	if prefix != "" {
		var found bool
		if p, found = strings.CutPrefix(p, strings.Trim(prefix, "/")+"/"); !found {
			return "", "", false
		}
	}
	parts := strings.Split(p, "/")
	if len(parts) != 2 || !ValidRepoName(parts[0]) || !ValidRepoName(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// NormalizeURL : adresse d'une instance (https://hôte[/chemin], sans / final) ; « codeberg.org »
// suffit.
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", i18n.New("adresse de l'hébergeur vide")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", i18n.New("adresse de l'hébergeur invalide (ex. codeberg.org)")
	}
	if u.Scheme == "http" && !loopback(u.Hostname()) {
		return "", i18n.New("adresse de l'hébergeur en http refusée : le jeton circulerait en clair (utilisez https)")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

// loopback : hôte de la machine elle-même (instance de test, http admis).
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// cleartext : adresse en http vers une autre machine (aucun jeton ne doit y partir).
func cleartext(base string) bool {
	u, err := url.Parse(base)
	return err != nil || u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname()))
}

// errCleartext : refus d'envoyer un jeton sans chiffrement.
var errCleartext = i18n.New("hébergeur en http : jeton jamais envoyé en clair (utilisez une adresse https)")
