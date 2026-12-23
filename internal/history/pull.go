package history

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"fmt"
	"strings"
)

// PullResult : bilan d'une récupération (Pull).
type PullResult struct {
	Behind int  // versions du dépôt distant pas encore ici (après la récupération : 0 si fusionnées)
	Merged int  // versions fusionnées
	Busy   bool // des modifications non versionnées : rien n'a été fusionné, à refaire plus tard
	// Authors : auteurs des versions faites ailleurs (Behind ou Merged), sans doublon, du plus récent au plus ancien
	Authors []string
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
	c, cancel := context.WithTimeout(ctx, netTimeout)
	defer cancel()
	if _, err := r.runT(c, r.netEnv(ctx, o), "fetch", "-q", "--no-tags", "origin"); err != nil {
		return res, netError(err)
	}
	remoteRef := "refs/remotes/origin/" + b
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
	if err := r.merge(ctx, remoteRef, ahead == 0, o.Author, false); err != nil {
		return res, err
	}
	res.Merged, res.Behind = res.Behind, 0
	return res, nil
}
