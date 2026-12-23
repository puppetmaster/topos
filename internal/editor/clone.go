package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/sysdns"
)

// Ouvrir un topo depuis un hébergeur : copie locale (git clone) du dépôt des données d'un
// topo ou d'une bibliothèque, faite avec l'accès du compte connecté (celui de « Publier »),
// pour l'ouvrir ensuite comme n'importe quel dossier. « Publier » y reprend les mêmes
// dépôts : origin est l'adresse du dépôt copié, publish: est dans topo.yaml.
//
// Utilisé par `croquis clone` et par l'accueil de l'application de bureau.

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
	// Server : copie faite par un serveur (service hébergé) : aucun compte de la machine,
	// adresse https d'un hôte public seulement (ni fichier local, ni réseau interne, ni
	// redirection), Token facultatif pour un dépôt privé (utilisé le temps de la copie,
	// jamais écrit).
	Server bool
	Token  string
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
		return "", i18n.New("git est introuvable : installez-le pour copier un dépôt")
	}
	dest, err := filepath.Abs(o.Dest)
	if err != nil {
		return "", err
	}
	if ents, err := os.ReadDir(dest); err == nil && len(ents) > 0 {
		return "", i18n.Errorf("%s existe déjà et n'est pas vide : choisissez un autre dossier", dest)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var a *github.Account
	var f forge.Forge
	var remote string
	var env []string
	if o.Server {
		u, ips, err := publicRepo(ctx, o.Repo)
		if err != nil {
			return "", err
		}
		remote = u.String()
		env = serverCloneEnv(u, ips, o.Token)
	} else {
		if a, f, err = Account(o.Store, o.Client, o.HTTP); err != nil {
			return "", err
		}
		if remote, env, err = cloneSource(o.Repo, a, f); err != nil {
			return "", err
		}
	}
	_, statErr := os.Stat(dest)
	created := errors.Is(statErr, os.ErrNotExist)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// git fixe, arguments séparés par « -- » : remote est validée par cloneSource (jamais une option)
	cmd := exec.CommandContext(ctx, "git", "clone", "-q", "--no-tags", "--", remote, dest) //nolint:gosec // G204 : voir ci-dessus
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"), env...)
	if !o.Server { // copie par un serveur : adresses déjà figées (serverCloneEnv)
		cmd.Env = append(cmd.Env, sysdns.GitEnv(ctx, remote)...) // Android : git ne résout pas les noms lui-même
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", cloneError(strings.TrimSpace(string(out)), f)
	}
	if kind, _, err := model.Classify(dest); err != nil || kind == model.KindUnknown {
		if created {
			_ = os.RemoveAll(dest)
		}
		return "", i18n.Errorf("%s n'est pas un dépôt de données de croquis (ni topo.yaml ni library.yaml) : rien n'a été gardé", cleanRemote(remote))
	}
	return dest, nil
}

// PublicRepoURL : adresse https d'un dépôt sur un hôte public (copie faite par un serveur) :
// ni identifiant dans l'adresse, ni port exotique, ni hôte qui résout vers une adresse
// locale, privée ou réservée.
func PublicRepoURL(ctx context.Context, raw string) (*url.URL, error) {
	u, _, err := publicRepo(ctx, raw)
	return u, err
}

// publicRepo : PublicRepoURL, plus les adresses vérifiées de l'hôte. git doit se connecter à
// ces adresses-là (serverCloneEnv) : une seconde résolution par git pourrait répondre
// autrement (DNS rebinding) et viser le réseau interne.
func publicRepo(ctx context.Context, raw string) (*url.URL, []net.IP, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, nil, i18n.New("adresse du dépôt : https://hôte/compte/dépôt(.git) attendue")
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, nil, i18n.New("adresse du dépôt : port 443 seulement")
	}
	if strings.ContainsAny(u.Hostname(), ":,' \\") && net.ParseIP(u.Hostname()) == nil {
		return nil, nil, i18n.New("adresse du dépôt : nom d'hôte invalide")
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(addrs) == 0 {
		return nil, nil, errors.New("hôte du dépôt introuvable : " + u.Hostname())
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, ip := range addrs {
		a := ip.IP
		if !publicIP(a) {
			return nil, nil, i18n.New("hôte du dépôt refusé : adresse non publique")
		}
		ips = append(ips, a)
	}
	return u, ips, nil
}

// publicIP : adresse joignable sur Internet (ni locale, ni privée, ni réservée).
func publicIP(a net.IP) bool {
	return !a.IsLoopback() && !a.IsPrivate() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() && !a.IsUnspecified() && !a.IsMulticast() &&
		!a.IsInterfaceLocalMulticast() && !isReserved(a)
}

// serverCloneEnv : environnement de git pour une copie faite par un serveur : https seul,
// aucune configuration de la machine, pas de redirection, et connexion aux seules adresses
// vérifiées par publicRepo (http.curloptResolve fige la résolution de l'hôte, toutes
// plateformes). token : accès à un dépôt privé (en-tête, jamais écrit).
func serverCloneEnv(u *url.URL, ips []net.IP, token string) []string {
	addrs := make([]string, 0, len(ips))
	for _, ip := range ips {
		if ip.To4() != nil {
			addrs = append(addrs, ip.String())
		} else {
			addrs = append(addrs, "["+ip.String()+"]")
		}
	}
	env := []string{"GIT_ALLOW_PROTOCOL=https", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_PARAMETERS=", // aucun « git -c » hérité (une autre résolution, par exemple)
		"GIT_CONFIG_KEY_0=http.followRedirects", "GIT_CONFIG_VALUE_0=false"}
	if net.ParseIP(u.Hostname()) == nil { // une adresse littérale ne se résout pas
		env = append(env, "GIT_CONFIG_COUNT=3",
			"GIT_CONFIG_KEY_2=http.curloptResolve", "GIT_CONFIG_VALUE_2="+u.Hostname()+":443:"+strings.Join(addrs, ","))
	} else {
		env = append(env, "GIT_CONFIG_COUNT=2")
	}
	if token != "" {
		env = append(env, "GIT_CONFIG_KEY_1=http.https://"+u.Host+"/.extraheader",
			"GIT_CONFIG_VALUE_1=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	} else {
		env = append(env, "GIT_CONFIG_KEY_1=http.lowSpeedTime", "GIT_CONFIG_VALUE_1=60")
	}
	return env
}

// isReserved : plages ni privées ni publiques (partage d'opérateur, documentation…).
func isReserved(ip net.IP) bool {
	for _, c := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "2001:db8::/32"} {
		if _, n, err := net.ParseCIDR(c); err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// cloneSource : adresse à copier et accès de git. « compte/dépôt » et les adresses https de
// l'hébergeur du compte passent par le compte ; le reste, par git sur la machine.
func cloneSource(repo string, a *github.Account, f forge.Forge) (string, []string, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return "", nil, i18n.New("dépôt à copier vide")
	}
	if !strings.Contains(repo, ":") && strings.Count(repo, "/") == 1 { // compte/dépôt
		if a == nil {
			return "", nil, i18n.New("aucun compte connecté : donnez l'adresse complète du dépôt, ou connectez un compte depuis « Publier »")
		}
		owner, name, _ := strings.Cut(strings.TrimSuffix(repo, ".git"), "/")
		if !forge.ValidRepoName(owner) || !forge.ValidRepoName(name) {
			return "", nil, i18n.New("dépôt attendu sous la forme compte/nom")
		}
		return f.Remote(owner, name), f.GitEnv(*a), nil
	}
	if strings.HasPrefix(repo, "-") || strings.ContainsAny(repo, " \t\n") {
		return "", nil, i18n.New("adresse de dépôt invalide")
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
		return i18n.New("dépôt introuvable (ou ce compte n'y a pas accès)")
	case strings.Contains(low, "authentication") || strings.Contains(low, "could not read username") || strings.Contains(low, "permission denied") || strings.Contains(low, "403"):
		return i18n.Errorf("accès refusé par %s : reconnectez votre compte depuis « Publier », ou vérifiez l'accès de git sur cette machine", name)
	case strings.Contains(low, "could not resolve host") || strings.Contains(low, "unable to access"):
		return i18n.New("dépôt injoignable : vérifiez la connexion à Internet")
	}
	if out == "" {
		out = "échec de git clone"
	}
	return errors.New("copie impossible : " + scrubPaths(out))
}
