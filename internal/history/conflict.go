package history

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"context"
	"strings"
)

// Résoudre un conflit sans quitter l'éditeur : quand des modifications faites ailleurs
// touchent les mêmes lignes (ErrConflict), Conflicts liste les fichiers en cause avec
// les deux versions, puis Resolve fusionne en gardant, fichier par fichier, la version
// choisie (« mine » : celle de ce dossier ; « theirs » : celle du dépôt), et envoie.

// ConflictFile : un fichier modifié des deux côtés.
type ConflictFile struct {
	Path   string `json:"path"`
	Mine   string `json:"mine"`   // contenu de ce dossier (texte ; vide : fichier supprimé ou binaire)
	Theirs string `json:"theirs"` // contenu du dépôt
	Binary bool   `json:"binary"` // image… : pas de texte à montrer
}

// Choix de Resolve.
const (
	KeepMine   = "mine"
	KeepTheirs = "theirs"
)

// maxShown : taille au-delà de laquelle le texte d'une version n'est pas montré.
const maxShown = 256 << 10

// Conflicts récupère les versions du dépôt et liste les fichiers en conflit avec la
// version locale (vide : plus de conflit, une synchronisation suffit). Rien n'est modifié.
func (r *Repo) Conflicts(ctx context.Context, o SyncOptions) ([]ConflictFile, error) {
	ref, err := r.fetchRemote(ctx, o)
	if err != nil {
		return nil, err
	}
	// -z : noms bruts, séparés par NUL (sans -z, git cite les noms avec « " », « \\ », tabulation…)
	out, err := r.run(ctx, nil, "merge-tree", "-z", "--write-tree", "--name-only", "--no-messages", "--allow-unrelated-histories", "HEAD", ref)
	lines := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if err == nil || len(lines) < 2 { // fusion propre
		return nil, nil
	}
	var files []ConflictFile
	seen := map[string]bool{}
	for _, p := range lines[1:] {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		c := ConflictFile{Path: p}
		mine, _ := r.run(ctx, nil, "show", "HEAD:"+p)
		theirs, _ := r.run(ctx, nil, "show", ref+":"+p)
		if isBinary(mine) || isBinary(theirs) {
			c.Binary = true
		} else {
			c.Mine, c.Theirs = clip(mine), clip(theirs)
		}
		files = append(files, c)
	}
	return files, nil
}

// Resolve fusionne les versions du dépôt en gardant, pour chaque fichier en conflit, la
// version choisie ; un fichier sans choix annule tout (rien n'est modifié). Puis envoie.
func (r *Repo) Resolve(ctx context.Context, o SyncOptions, choices map[string]string) (SyncResult, error) {
	ref, err := r.fetchRemote(ctx, o)
	if err != nil {
		return SyncResult{}, err
	}
	if o.Lock == nil {
		o.Lock = func() func() { return func() {} }
	}
	unlock := o.Lock()
	err = r.resolveMerge(ctx, ref, choices, o.Author)
	unlock()
	if err != nil {
		return SyncResult{}, err
	}
	return r.Sync(ctx, o)
}

func (r *Repo) resolveMerge(ctx context.Context, ref string, choices map[string]string, a Author) error {
	env := authorEnv(r, a)
	_, mergeErr := r.run(ctx, env, "merge", "-q", "--no-commit", "--no-ff", "--allow-unrelated-histories", "--no-verify", "--no-verify-signatures", ref)
	if mergeErr == nil {
		_, err := r.run(ctx, env, "commit", "-q", "--no-verify", "-m", "Fusion des modifications faites ailleurs")
		return err
	}
	if _, herr := r.run(ctx, nil, "rev-parse", "-q", "--verify", "MERGE_HEAD"); herr != nil {
		return mergeErr // échec avant toute fusion
	}
	abort := func(e error) error {
		_, _ = r.run(ctx, nil, "merge", "--abort")
		return e
	}
	out, err := r.run(ctx, nil, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return abort(err)
	}
	for _, p := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if p == "" {
			continue
		}
		side := map[string]string{KeepMine: "--ours", KeepTheirs: "--theirs"}[choices[p]]
		if side == "" {
			return abort(i18n.Errorf("aucun choix pour %s : rien n'a été fusionné", p))
		}
		if _, err := r.run(ctx, nil, "checkout", side, "--", p); err != nil {
			// supprimé d'un côté : garder la suppression ou le fichier
			if _, rerr := r.run(ctx, nil, "rm", "-q", "--", p); rerr != nil {
				return abort(err)
			}
			continue
		}
		if _, err := r.run(ctx, nil, "add", "--", p); err != nil {
			return abort(err)
		}
	}
	if _, err := r.run(ctx, env, "commit", "-q", "--no-verify", "-m", "Fusion : conflits résolus"); err != nil {
		return abort(err)
	}
	return nil
}

// fetchRemote récupère les versions du dépôt ; renvoie la référence de la branche distante.
func (r *Repo) fetchRemote(ctx context.Context, o SyncOptions) (string, error) {
	if r.Remote() == "" {
		return "", i18n.New("aucun dépôt distant réglé")
	}
	b, err := r.Branch()
	if err != nil {
		return "", err
	}
	c, cancel := context.WithTimeout(ctx, netTimeout)
	defer cancel()
	if _, err := r.runT(c, r.netEnv(ctx, o), "fetch", "-q", "--no-tags", "origin"); err != nil {
		return "", netError(err)
	}
	ref := "refs/remotes/origin/" + b
	if _, err := r.run(ctx, nil, "rev-parse", "-q", "--verify", ref); err != nil {
		return "", i18n.New("le dépôt n'a pas encore de versions : rien à fusionner")
	}
	return ref, nil
}

// authorEnv : identité des versions de fusion (celle de git sur la machine, sinon a, sinon topo).
func authorEnv(r *Repo, a Author) []string {
	name, email := a.Name, a.Email
	if r.hasIdentity() && name == "" {
		return nil
	}
	if name == "" {
		name = "topo"
	}
	if email == "" {
		email = "topo@localhost"
	}
	return []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email, "GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email}
}

func isBinary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 }

func clip(b []byte) string {
	if len(b) > maxShown {
		return string(b[:maxShown]) + "\n…"
	}
	return string(b)
}
