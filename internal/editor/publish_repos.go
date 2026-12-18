package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/model"
)

// Dépôts existants : au lieu de laisser topo créer ses dépôts, l'utilisateur en choisit un
// parmi ceux de son compte (Options de l'assistant « Publier »).
//
//	GET  /api/forge/repos                 -> {repos: [{repo, private}]}   (où le compte peut écrire)
//	POST /api/github/data/connect {repo}  -> dépôt des données (github_data.go)
//	POST <topo>/publish/site {repo}       -> réglages de publication (publishInfo)
//
// Les données d'un dépôt déjà rempli sont fusionnées à la publication suivante ; si elles
// contredisent celles du dossier, rien ne change et l'assistant le dit (fixDataRepo).

func (s *Server) handleForgeRepos(w http.ResponseWriter, r *http.Request) {
	acct := s.gh.account()
	if acct == nil {
		apiFix(w, 400, fixConnect, "connectez d'abord votre compte")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rs, err := s.gh.forge(acct).ListRepos(ctx, acct.Token)
	if err != nil {
		apiFix(w, 502, fixOf(err), err.Error())
		return
	}
	type item struct {
		Repo    string `json:"repo"`
		Private bool   `json:"private"`
	}
	out := []item{}
	for _, x := range rs {
		if x.CanPush {
			out = append(out, item{x.FullName(), x.Private})
		}
	}
	writeJSON(w, 200, map[string]any{"repos": out})
}

// handlePublishSite : le site est publié dans un dépôt existant du compte (public, où il
// peut écrire), sur la branche du site de l'hébergeur. Le contenu de cette branche est
// remplacé à chaque publication.
func (s *scope) handlePublishSite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo string `json:"repo"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	acct := s.gh.account()
	if acct == nil {
		apiFix(w, 400, fixConnect, "connectez d'abord votre compte")
		return
	}
	f := s.gh.forge(acct)
	if f.PagesBranch() == "" {
		apiError(w, 400, "%s n'héberge pas de site web", f.Name())
		return
	}
	owner, name, ok := strings.Cut(strings.TrimSuffix(strings.TrimSpace(req.Repo), ".git"), "/")
	if !ok || !forge.ValidRepoName(owner) || !forge.ValidRepoName(name) {
		apiError(w, 400, "dépôt attendu sous la forme compte/nom")
		return
	}
	if j := s.pub.get(s.v.key); j != nil && j.State == jobRunning {
		apiError(w, 409, "une publication est en cours")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	repo, err := f.GetRepo(ctx, acct.Token, owner, name)
	switch {
	case errors.Is(err, forge.ErrNotFound):
		apiError(w, 400, "le dépôt %s/%s n'existe pas sur %s", owner, name, f.Name())
		return
	case err != nil:
		apiFix(w, 502, fixOf(err), err.Error())
		return
	case !repo.CanPush:
		apiError(w, 400, "le compte %s ne peut pas écrire dans %s", acct.Login, repo.FullName())
		return
	case repo.Private:
		apiError(w, 400, "le dépôt %s est privé : le site n'y serait pas visible. Choisissez un dépôt public", repo.FullName())
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	cfg := model.Publish{Git: s.gh.remote(f, repo.Owner, repo.Name)}
	if t.Publish != nil {
		cfg.PDF = t.Publish.PDF
	}
	if b := f.PagesBranch(); b != model.DefaultPagesBranch {
		cfg.Branch = b
	}
	if err := s.savePublish(&cfg, s.v.key); err != nil {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	s.logf("%s : site de %s publié dans %s", f.Name(), s.v.key, repo.FullName())
	s.broadcast("publish:" + s.v.key)
	m, err := s.publishInfo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	writeJSON(w, 200, m)
}
