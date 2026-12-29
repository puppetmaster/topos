package history

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/sysdns"
)

// Dépôt distant des données (« origin ») : envoyer les versions locales et récupérer
// celles faites ailleurs (une autre machine, un autre membre de l'équipe). Les commandes
// réseau ne posent jamais de question : l'accès vient de env (github.GitEnv) ou de git
// sur la machine (clé SSH sans phrase de passe à saisir, gestionnaire d'identifiants).

// netTimeout borne une commande réseau (photos d'un premier envoi : plusieurs centaines de Mo).
const netTimeout = 15 * time.Minute

// ErrConflict : les versions locales et distantes touchent les mêmes lignes ; rien n'a
// été modifié (la fusion est annulée).
var ErrConflict = i18n.New("des modifications faites ailleurs touchent les mêmes fichiers que les vôtres : rien n'a été fusionné")

// ErrUnrelated : le dépôt distant a ses propres versions, sans lien avec celles de ce
// dossier, et elles se contredisent ; rien n'a été modifié. Pour reprendre ce dépôt,
// l'ouvrir dans un dossier vide (clone).
var ErrUnrelated = i18n.New("le dépôt contient déjà d'autres données que celles de ce dossier (mêmes fichiers, contenus différents) : rien n'a été fusionné")

// ErrAccess : le dépôt distant refuse l'accès (jeton expiré ou retiré, compte déconnecté, clé SSH absente) : se
// reconnecter.
var ErrAccess = i18n.New("accès au dépôt refusé : reconnectez votre compte GitHub (ou vérifiez la clé SSH de cette machine)")

// ErrOffline : le dépôt distant ne répond pas (réseau coupé).
var ErrOffline = i18n.New("dépôt injoignable : vérifiez la connexion à Internet")

// NoBranchError : le dépôt distant a des versions, mais pas sur la branche locale.
// Related : celles de ses branches qui partagent l'historique du dossier (même topo, le
// dossier est seulement sur une autre branche, ex. une copie d'essai) ; vide : d'autres
// données.
type NoBranchError struct {
	Branch   string
	Branches []string
	Related  []string
}

func (e *NoBranchError) Error() string {
	if len(e.Related) > 0 {
		return fmt.Sprintf("ce dossier est sur la branche %s, mais le dépôt n'a que la branche %s, du même topo : rien n'a été envoyé ; "+
			"repassez ce dossier sur la branche %s (git switch %s, puis git merge %s), ou publiez depuis le dossier du topo qui est sur %s",
			e.Branch, strings.Join(e.Branches, ", "), e.Related[0], e.Related[0], e.Branch, e.Related[0])
	}
	return fmt.Sprintf("le dépôt contient déjà d'autres données (branche %s), mais pas de branche %s : choisissez un dépôt vide ou un dépôt de données de topo",
		strings.Join(e.Branches, ", "), e.Branch)
}

// Remote : adresse du dépôt distant origin ("" s'il n'y en a pas).
func (r *Repo) Remote() string {
	out, err := r.run(context.Background(), nil, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// SetRemote règle l'adresse d'origin (créé s'il n'existe pas).
func (r *Repo) SetRemote(url string) error {
	if url == "" || strings.HasPrefix(url, "-") || strings.ContainsAny(url, " \t\r\n") {
		return i18n.New("adresse de dépôt invalide")
	}
	ctx := context.Background()
	if r.Remote() == "" {
		_, err := r.run(ctx, nil, "remote", "add", "origin", url)
		return err
	}
	_, err := r.run(ctx, nil, "remote", "set-url", "origin", url)
	return err
}

var branchRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)

// Branch : la branche courante (main pour un dépôt neuf).
func (r *Repo) Branch() (string, error) {
	out, err := r.run(context.Background(), nil, "symbolic-ref", "--short", "-q", "HEAD")
	b := strings.TrimSpace(string(out))
	if err != nil || !branchRe.MatchString(b) || strings.HasPrefix(b, "-") {
		return "", i18n.New("aucune branche courante (HEAD détaché) : envoi impossible")
	}
	return b, nil
}

// Head : la version courante (hash complet).
func (r *Repo) Head() (string, error) {
	out, err := r.run(context.Background(), nil, "rev-parse", "-q", "--verify", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// hasCommit : le dépôt a au moins une version.
func (r *Repo) hasCommit() bool {
	_, err := r.run(context.Background(), nil, "rev-parse", "-q", "--verify", "HEAD")
	return err == nil
}

// Ahead : versions locales pas encore envoyées, d'après le dernier état connu du dépôt
// distant (sans réseau) ; -1 si la branche n'y a jamais été envoyée.
func (r *Repo) Ahead() int {
	b, err := r.Branch()
	if err != nil || !r.hasCommit() {
		return 0
	}
	if _, err := r.run(context.Background(), nil, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+b); err != nil {
		return -1
	}
	out, err := r.run(context.Background(), nil, "rev-list", "--count", "refs/remotes/origin/"+b+"..HEAD")
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// SyncResult : bilan d'un envoi.
type SyncResult struct {
	Branch string `json:"branch"`
	Pulled int    `json:"pulled"` // versions récupérées du dépôt distant
	Pushed int    `json:"pushed"` // versions envoyées
}

// SyncOptions : accès réseau, auteur de la fusion, et verrou pris pendant la
// modification des fichiers (fusion) : l'éditeur y suspend les écritures.
type SyncOptions struct {
	Env    []string
	Author Author
	Lock   func() (unlock func())
	Step   func(string)
	// Phase : étapes de Pull (PhaseDownload, PhaseMerge), avec ce qui est déjà connu ; peut être nil. Appelée sous Lock
	// pour la fusion : elle ne doit pas le reprendre.
	Phase func(phase string, known PullResult)
}

// Sync récupère les versions du dépôt distant (fusion, annulée en cas de conflit) puis
// envoie les versions locales. Les modifications non versionnées doivent l'avoir été
// avant (l'éditeur crée une version juste avant).
func (r *Repo) Sync(ctx context.Context, o SyncOptions) (SyncResult, error) {
	var res SyncResult
	if o.Step == nil {
		o.Step = func(string) {}
	}
	if o.Lock == nil {
		o.Lock = func() func() { return func() {} }
	}
	if r.Remote() == "" {
		return res, i18n.New("aucun dépôt distant réglé")
	}
	b, err := r.Branch()
	if err != nil {
		return res, err
	}
	res.Branch = b
	if !r.hasCommit() {
		return res, i18n.New("rien à envoyer : aucune version")
	}
	env := r.netEnv(ctx, o)
	net := func(args ...string) ([]byte, error) {
		c, cancel := context.WithTimeout(ctx, netTimeout)
		defer cancel()
		return r.runT(c, env, args...)
	}

	o.Step("Récupération des modifications faites ailleurs")
	if _, err := net("fetch", "-q", "--no-tags", "origin"); err != nil {
		return res, netError(err)
	}
	remoteRef := "refs/remotes/origin/" + b
	if _, err := r.run(ctx, nil, "rev-parse", "-q", "--verify", remoteRef); err == nil {
		out, err := r.run(ctx, nil, "rev-list", "--left-right", "--count", "HEAD..."+remoteRef)
		if err != nil {
			return res, err
		}
		var ahead, behind int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d %d", &ahead, &behind); err != nil {
			return res, i18n.Errorf("git rev-list : %q", out)
		}
		if behind > 0 {
			o.Step("Fusion des modifications faites ailleurs")
			// historiques sans lien (dépôt existant choisi pour ce dossier) : fusionnés s'ils
			// ne se contredisent pas, sinon rien ne change
			_, mbErr := r.run(ctx, nil, "merge-base", "HEAD", remoteRef)
			unrelated := mbErr != nil && ahead > 0
			unlock := o.Lock()
			err := r.merge(ctx, remoteRef, ahead == 0, o.Author, unrelated)
			unlock()
			if unrelated && errors.Is(err, ErrConflict) {
				err = ErrUnrelated
			}
			if err != nil {
				return res, err
			}
			res.Pulled = behind
		}
		res.Pushed = ahead
	} else {
		// pas de branche locale là-bas : un dépôt vide, ou d'autres données
		if out, err := r.run(ctx, nil, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/origin/"); err == nil {
			var bs []string
			for _, l := range strings.Fields(string(out)) {
				if l != "HEAD" {
					bs = append(bs, l)
				}
			}
			if len(bs) > 0 {
				nb := &NoBranchError{Branch: b, Branches: bs}
				for _, x := range bs {
					if _, err := r.run(ctx, nil, "merge-base", "HEAD", "refs/remotes/origin/"+x); err == nil {
						nb.Related = append(nb.Related, x)
					}
				}
				return res, nb
			}
		}
		out, err := r.run(ctx, nil, "rev-list", "--count", "HEAD")
		if err == nil {
			res.Pushed, _ = strconv.Atoi(strings.TrimSpace(string(out)))
		}
	}
	if res.Pushed > 0 || res.Pulled > 0 {
		o.Step("Envoi des versions")
		if _, err := net("push", "-q", "--no-verify", "-u", "origin", "HEAD:refs/heads/"+b); err != nil {
			return res, netError(err)
		}
	}
	return res, nil
}

// netEnv : accès de git pour les commandes réseau (o.Env, et SSH sans question).
func (r *Repo) netEnv(ctx context.Context, o SyncOptions) []string {
	env := append([]string{}, o.Env...)
	if sysdns.Active() { // Android : git ne résout pas les noms lui-même
		env = append(env, sysdns.GitEnv(ctx, r.Remote())...)
	}
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		if v, _ := r.run(ctx, nil, "config", "--get", "core.sshCommand"); strings.TrimSpace(string(v)) == "" {
			env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
		}
	}
	return env
}

// merge fusionne ref : en avance rapide si possible, sinon par une version de fusion ;
// en cas de conflit, la fusion est annulée (ErrConflict) et rien ne change.
func (r *Repo) merge(ctx context.Context, ref string, ff bool, a Author, unrelated bool) error {
	if ff {
		_, err := r.run(ctx, nil, "merge", "-q", "--ff-only", "--no-verify-signatures", ref)
		return err
	}
	name, email := a.Name, a.Email
	if !r.hasIdentity() || name != "" {
		if name == "" {
			name = "topo"
		}
		if email == "" {
			email = "topo@localhost"
		}
	} else {
		name, email = "", ""
	}
	var env []string
	if name != "" {
		env = []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email, "GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email}
	}
	args := []string{"merge", "-q", "--no-edit", "--no-verify", "--no-verify-signatures", "-m", "Fusion des modifications faites ailleurs"}
	if unrelated {
		args = append(args, "--allow-unrelated-histories")
	}
	if _, err := r.run(ctx, env, append(args, ref)...); err != nil {
		// fusion commencée puis arrêtée (MERGE_HEAD) : conflit ; elle est annulée
		if _, herr := r.run(ctx, nil, "rev-parse", "-q", "--verify", "MERGE_HEAD"); herr == nil {
			_, _ = r.run(ctx, nil, "merge", "--abort")
			return ErrConflict
		}
		return err
	}
	return nil
}

// http403 : le code 403 rendu par l'hébergeur (« The requested URL returned error: 403 », « HTTP 403 »). Un « 403 » seul
// ne dit rien : le message de git cite aussi l'adresse du dépôt, qui peut le contenir (topo-403).
var http403 = regexp.MustCompile(`\b(?:error|http):? 403\b`)

// AccessRefused : le message de git dit que l'hébergeur a refusé l'accès.
func AccessRefused(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "authentication failed") || strings.Contains(low, "could not read username") ||
		strings.Contains(low, "permission denied") || http403.MatchString(low)
}

// netError : message compréhensible pour les échecs d'accès courants.
func netError(err error) error {
	m := err.Error()
	switch {
	case AccessRefused(m):
		return ErrAccess
	case strings.Contains(m, "Could not resolve host") || strings.Contains(m, "unable to access"):
		return ErrOffline
	case strings.Contains(m, "rejected"):
		return i18n.New("envoi refusé : le dépôt a changé pendant l'envoi, recommencez")
	case strings.Contains(m, "not found") || strings.Contains(m, "does not appear to be a git repository"):
		return i18n.New("dépôt introuvable : vérifiez son nom et vos droits")
	}
	return err
}
