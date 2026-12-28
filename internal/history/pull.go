package history

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"fmt"
	"strings"
	"time"
)

// PullResult : bilan d'une récupération (Pull).
type PullResult struct {
	Behind int  // versions du dépôt distant pas encore ici (après la récupération : 0 si fusionnées)
	Merged int  // versions fusionnées
	Busy   bool // des modifications non versionnées : rien n'a été fusionné, à refaire plus tard
	// Authors : auteurs des versions faites ailleurs (Behind ou Merged), sans doublon, du plus récent au plus ancien
	Authors []string
	Latest  time.Time // date de la version la plus récente du dépôt distant (nulle si Behind et Merged valent 0)
}

// Étapes d'une récupération (SyncOptions.Phase).
const (
	PhaseDownload = "download" // des versions faites ailleurs existent : téléchargement
	PhaseMerge    = "merge"    // téléchargées : fusion
)

// SyncedAt : date de la dernière version commune avec le dépôt distant, telle que connue ici (sans réseau) ; nulle si
// rien n'a encore été échangé.
func (r *Repo) SyncedAt(ctx context.Context) time.Time {
	b, err := r.Branch()
	if err != nil || !r.hasCommit() {
		return time.Time{}
	}
	out, err := r.run(ctx, nil, "merge-base", "HEAD", "refs/remotes/origin/"+b)
	if err != nil {
		return time.Time{}
	}
	return r.commitDate(ctx, strings.TrimSpace(string(out)))
}

func (r *Repo) commitDate(ctx context.Context, rev string) time.Time {
	out, err := r.run(ctx, nil, "log", "-1", "--format=%cI", rev)
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(out)))
	return t
}

// Pull récupère les versions faites ailleurs et les fusionne, sans rien envoyer. Rien
// n'est fusionné tant que des fichiers suivis ont des modifications non versionnées
// (Busy) : la fusion attend la prochaine version. Conflit : ErrConflict, rien ne change ;
// historiques sans lien : ErrUnrelated, rien ne change (Sync, avec l'utilisateur, s'en
// occupe). Le test des modifications et la fusion se font sous o.Lock.
func (r *Repo) Pull(ctx context.Context, o SyncOptions) (PullResult, error) {
	var res PullResult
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
	if !r.hasCommit() {
		return res, nil
	}
	if o.Phase == nil {
		o.Phase = func(string, PullResult) {}
	}
	c, cancel := context.WithTimeout(ctx, netTimeout)
	defer cancel()
	env := r.netEnv(ctx, o)
	remoteRef := "refs/remotes/origin/" + b
	// d'abord une simple question (quelle est la dernière version ?) : rien à télécharger la plupart du temps
	head, err := r.runT(c, env, "ls-remote", "origin", "refs/heads/"+b)
	if err != nil {
		return res, netError(err)
	}
	hash, _, _ := strings.Cut(strings.TrimSpace(string(head)), "\t")
	if have, err := r.run(ctx, nil, "rev-parse", "-q", "--verify", remoteRef); hash != "" && (err != nil || strings.TrimSpace(string(have)) != hash) {
		o.Phase(PhaseDownload, res)
		if _, err := r.runT(c, env, "fetch", "-q", "--no-tags", "origin"); err != nil {
			return res, netError(err)
		}
	}
	if _, err := r.run(ctx, nil, "rev-parse", "-q", "--verify", remoteRef); err != nil {
		return res, nil // branche jamais envoyée : rien à récupérer
	}
	out, err := r.run(ctx, nil, "rev-list", "--left-right", "--count", "HEAD..."+remoteRef)
	if err != nil {
		return res, err
	}
	var ahead int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d %d", &ahead, &res.Behind); err != nil {
		return res, i18n.Errorf("git rev-list : %q", out)
	}
	if res.Behind == 0 {
		return res, nil
	}
	res.Latest = r.commitDate(ctx, remoteRef)
	if _, err := r.run(ctx, nil, "merge-base", "HEAD", remoteRef); err != nil {
		return res, ErrUnrelated
	}
	if out, err := r.run(ctx, nil, "log", "--format=%an", "HEAD.."+remoteRef); err == nil {
		seen := map[string]bool{}
		for _, a := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if a = strings.TrimSpace(a); a != "" && !seen[a] {
				seen[a] = true
				res.Authors = append(res.Authors, a)
			}
		}
	}
	unlock := o.Lock()
	defer unlock()
	st, err := r.run(ctx, nil, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return res, err
	}
	if strings.TrimSpace(string(st)) != "" {
		res.Busy = true
		return res, nil
	}
	o.Phase(PhaseMerge, res)
	if err := r.merge(ctx, remoteRef, ahead == 0, o.Author, false); err != nil {
		return res, err
	}
	res.Merged, res.Behind = res.Behind, 0
	return res, nil
}
