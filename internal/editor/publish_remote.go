package editor

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/pages"
)

// Éditeur sans construction (Options.Remote : application Android) : un téléphone ou une tablette n'a ni la mémoire
// ni la patience pour construire un site et un PDF. Rien n'y est construit : ni page web d'aperçu, ni PDF, ni mesure
// par Typst. « Publier » envoie les données, et GitHub Actions construit le site et le PDF (github_actions.go) :
//
//  1. dépôts créés au besoin ; publication automatique installée ou mise à jour ; au premier envoi, une page
//     d'attente met GitHub Pages en service (il lui faut une branche) ;
//  2. données envoyées : cet envoi lance la construction ; rien de neuf à envoyer : elle est demandée ;
//  3. l'éditeur suit la construction puis la mise en ligne. Il peut être fermé : GitHub finit seul.
//
// Un autre hébergeur que GitHub ne construit rien : seules les données sont sauvegardées.

const fixBuild = "build" // construction par GitHub échouée : la relancer (clé de publication refaite)

var (
	errRemoteBuild = i18n.New("GitHub n'a pas pu construire le site")
	errRemoteStart = i18n.New("GitHub n'a pas lancé la construction du site : vérifiez que GitHub Actions est permis pour le dépôt des données")

	remoteStart   = 2 * time.Minute  // délai pour que la construction apparaisse
	remoteTimeout = 30 * time.Minute // au-delà, l'éditeur cesse de la suivre
)

// local : route qui construit quelque chose sur cette machine, refusée sans construction.
func (s *Server) local(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.opts.Remote {
			apiError(w, http.StatusNotImplemented, "le site et le PDF ne se construisent pas sur cet appareil : « Publier » les fait construire par GitHub")
			return
		}
		h(w, r)
	}
}

// remoteSite : le site de ce compte peut être construit par GitHub.
func (s *Server) remoteSite(acct *github.Account) bool {
	return s.gh.forge(acct).Kind() == forge.KindGitHub
}

// prepareRemote met en service la publication par GitHub Actions et GitHub Pages, avant l'envoi des données.
func (s *scope) prepareRemote(ctx context.Context, acct *github.Account, cfg model.Publish, owner, name string, repair bool) (warnings []string, err error) {
	t, _, err := s.loadTopo()
	if err != nil {
		return nil, err
	}
	if _, err := s.installAuto(ctx, acct, t, true, repair); err != nil {
		return nil, err
	}
	c := s.gh.cfg.Client
	_, err = c.BranchHead(ctx, acct.Token, owner, name, cfg.BranchName())
	if errors.Is(err, github.ErrNotFound) { // premier envoi : jamais sur une branche qui existe
		err = s.waitingPage(ctx, acct, cfg, t.Lang)
	}
	if err != nil {
		return nil, err
	}
	u, perr := s.gh.forge(acct).EnablePages(ctx, acct.Token, owner, name, cfg.BranchName())
	switch {
	case perr != nil:
		warnings = append(warnings, i18n.Errorf("GitHub n'a pas pu activer le site (%w) : dans le dépôt, Settings › Pages, choisissez la branche %s.", perr, cfg.BranchName()).Error())
	case u != "":
		s.pub.update(s.v.key, func(j *pubJob) { j.PagesURL = u })
	}
	return warnings, nil
}

// waitingPage : page d'attente, remplacée par le site dès sa première construction.
func (s *scope) waitingPage(ctx context.Context, acct *github.Account, cfg model.Publish, lang string) error {
	dir, err := os.MkdirTemp(s.cacheDir, "attente-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	msg := i18n.T(lang, "Le topo arrive ici dans quelques minutes.")
	page := "<!doctype html><meta charset=utf-8><meta name=viewport content=\"width=device-width\"><meta name=robots content=noindex><meta http-equiv=refresh content=30><title>Croquis</title><body style=\"font-family:system-ui;padding:2rem\"><p>" + msg + "</p></body>\n"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil { //nolint:gosec // page publique
		return err
	}
	_, err = pages.Publish(ctx, dir, pages.Options{URL: cfg.Git, Branch: cfg.BranchName(), Message: "Page d'attente du topo",
		WorkDir: s.cacheDir, Env: s.gh.forge(acct).GitEnv(*acct)})
	return err
}

// followRemote suit la construction lancée par l'envoi des données (pushed), ou la demande.
func (s *scope) followRemote(ctx context.Context, acct *github.Account, key, branch string, pushed bool) (done bool, err error) {
	repo, err := s.repo()
	if err != nil {
		return false, err
	}
	owner, name, _ := s.gh.repoOf(repo.Remote())
	head, err := repo.Head()
	if err != nil {
		return false, err
	}
	c, wf := s.gh.cfg.Client, filepath.Base(s.autoNames("").File)
	last := int64(0) // constructions d'avant cette demande
	if !pushed {
		rs, err := c.WorkflowRuns(ctx, acct.Token, owner, name, wf, head)
		if err != nil {
			return false, err
		}
		for _, r := range rs {
			last = max(last, r.ID)
		}
		if err := c.DispatchWorkflow(ctx, acct.Token, owner, name, wf, branch); err != nil {
			return false, err
		}
	}
	started, seen := time.Now(), false
	for {
		rs, err := c.WorkflowRuns(ctx, acct.Token, owner, name, wf, head)
		if errors.Is(err, github.ErrAuth) {
			return false, err
		} // autre erreur : réseau perdu un moment, on continue
		for _, r := range rs { // la plus récente d'abord
			if r.ID <= last {
				continue
			}
			seen = true
			s.pub.update(key, func(j *pubJob) { j.RunURL = r.URL })
			if r.Status != "completed" {
				break
			}
			switch r.Conclusion {
			case "success":
				return true, nil
			case "cancelled", "skipped": // remplacée par celle d'un envoi plus récent
				return false, nil
			}
			return false, errRemoteBuild
		}
		switch wait := time.Since(started); {
		case !seen && err == nil && wait > remoteStart:
			return false, errRemoteStart
		case wait > remoteTimeout:
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(pagesPoll):
		}
	}
}
