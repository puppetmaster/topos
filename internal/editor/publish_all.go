package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/model"
)

// Publication en un geste (bouton « Publier » de l'en-tête, compte GitHub connecté) :
//
//  1. dépôts, puis sauvegarde des données : le dossier ouvert (bibliothèque ou topo) est relié au besoin
//     à un dépôt privé nommé d'après lui (« <nom>-donnees », un nom libre est choisi s'il
//     est pris), une version des modifications est créée, celles faites ailleurs sont
//     récupérées, puis tout est envoyé ;
//  2. site : le topo est relié au besoin à un dépôt public nommé d'après son titre
//     (adresse https://<compte>.github.io/<nom>/), construit puis publié ;
//  3. mise en ligne : l'éditeur attend que GitHub Pages ait construit la nouvelle version.
//
// L'utilisateur n'a aucun nom à choisir ; un échec dit quoi faire (Fix, voir fixOf).
//
//	POST /api/publish/all {pdf} -> 202 {job}   (et /api/t/{topo}/publish/all)
//	   400 {error, fix} si quelque chose manque avant de commencer

// remèdes proposés à l'interface (fixOf, apiFix)
const (
	fixConnect   = "connect"  // compte GitHub à connecter, ou jeton refusé : se reconnecter
	fixGit       = "git"      // git à installer
	fixTypst     = "typst"    // typst absent : publier sans le PDF
	fixTopo      = "topo"     // erreurs du topo à corriger (page de vérification)
	fixConflict  = "conflict" // modifications faites ailleurs sur les mêmes fichiers
	fixNetwork   = "network"  // GitHub injoignable : vérifier la connexion
	fixRetry     = "retry"    // autre échec : réessayer
	pagesTimeout = 5 * time.Minute
)

func apiFix(w http.ResponseWriter, code int, fix, msg string) {
	writeJSON(w, code, map[string]string{"error": msg, "fix": fix})
}

// fixOf : remède d'un échec de la publication.
func fixOf(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, github.ErrAuth), strings.Contains(msg, "authentication failed"), strings.Contains(msg, "could not read username"),
		strings.Contains(msg, "invalid username or password"), strings.Contains(msg, "permission to") && strings.Contains(msg, "denied"):
		return fixConnect
	case errors.Is(err, history.ErrConflict):
		return fixConflict
	case errors.Is(err, errTopoInvalid):
		return fixTopo
	case strings.Contains(msg, "injoignable"), strings.Contains(msg, "could not resolve host"), strings.Contains(msg, "unable to access"),
		strings.Contains(msg, "timeout"), strings.Contains(msg, "connection refused"), strings.Contains(msg, "network is unreachable"):
		return fixNetwork
	}
	return fixRetry
}

var errTopoInvalid = errors.New("le topo a des erreurs à corriger avant de publier")

// topoErrors : erreurs bloquantes du topo (jamais les avertissements).
func topoErrors(t *model.Topo) []string {
	var out []string
	for _, is := range t.Check() {
		if !is.Warning {
			out = append(out, is.String())
		}
	}
	return out
}

// repoBase : nom de dépôt tiré d'un titre (« Topo du Beaunois » -> topo-du-beaunois).
func repoBase(title, fallback string) string {
	b := model.Slugify(title)
	if len(b) > 80 {
		b = strings.TrimRight(b[:80], "-")
	}
	if b == "" || !github.ValidRepoName(b) {
		return fallback
	}
	return b
}

// freeRepo crée un dépôt du compte nommé base, ou base-2… base-20 si le nom est pris
// (jamais un dépôt existant : il pourrait contenir autre chose).
func (s *Server) freeRepo(ctx context.Context, acct *github.Account, base, desc string, private bool) (github.Repo, error) {
	c := s.gh.cfg.Client
	for i := 1; i <= 20; i++ {
		name := base
		if i > 1 {
			name = base + "-" + strconv.Itoa(i)
		}
		_, err := c.GetRepo(ctx, acct.Token, acct.Login, name)
		if err == nil {
			continue // pris
		}
		if !errors.Is(err, github.ErrNotFound) {
			return github.Repo{}, err
		}
		repo, err := c.CreateRepo(ctx, acct.Token, "", name, desc, private)
		if err != nil {
			return repo, fmt.Errorf("création du dépôt %s : %w", name, err)
		}
		s.logf("GitHub : dépôt %s créé", repo.FullName)
		return repo, nil
	}
	return github.Repo{}, fmt.Errorf("aucun nom libre pour le dépôt %s", base)
}

func (s *scope) handlePublishAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PDF bool `json:"pdf"`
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
	if s.gh.account() == nil {
		apiFix(w, 400, fixConnect, "connectez d'abord votre compte GitHub")
		return
	}
	if !gitAvailable() {
		apiFix(w, 400, fixGit, "git est introuvable sur cette machine")
		return
	}
	if req.PDF && !typstAvailable() {
		apiFix(w, 400, fixTypst, "typst est introuvable : le PDF ne peut pas être joint")
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	if errs := topoErrors(t); len(errs) > 0 {
		msg := errTopoInvalid.Error() + " : " + errs[0]
		if len(errs) > 1 {
			msg += fmt.Sprintf(" (et %d autres)", len(errs)-1)
		}
		apiFix(w, 400, fixTopo, msg)
		return
	}
	if s.dataRunning() {
		apiError(w, 409, "un envoi des données est déjà en cours")
		return
	}
	key := s.v.key
	s.pub.mu.Lock()
	if j := s.pub.jobs[key]; j != nil && j.State == "running" {
		s.pub.mu.Unlock()
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	if s.pub.jobs == nil {
		s.pub.jobs = map[string]*pubJob{}
	}
	job := &pubJob{State: "running", Step: "Préparation", Started: time.Now(), All: true}
	s.pub.jobs[key] = job
	s.pub.mu.Unlock()
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.runPublishAll(bg, key, req.PDF) }()
	writeJSON(w, 202, map[string]any{"job": s.pub.get(key)})
}

func (s *scope) runPublishAll(ctx context.Context, key string, withPDF bool) {
	step := func(txt string) {
		s.pub.update(key, func(j *pubJob) { j.Step = txt })
		s.broadcast("publish:" + key)
	}
	err := s.publishAll(ctx, key, withPDF, step)
	now := time.Now()
	s.pub.update(key, func(j *pubJob) {
		j.Finished, j.Step = &now, ""
		if err != nil {
			j.State, j.Error, j.Fix = "error", scrubPaths(err.Error()), fixOf(err)
			return
		}
		j.State = "done"
	})
	if err != nil {
		s.logf("publication de %s : %v", key, err)
	}
	s.broadcast("publish:" + key)
	s.broadcast("github:data")
	s.broadcast("history")
}

func (s *scope) publishAll(ctx context.Context, key string, withPDF bool, step func(string)) error {
	acct := s.gh.account()
	if acct == nil {
		return github.ErrAuth
	}
	t, _, err := s.loadTopo()
	if err != nil {
		return err
	}

	// 1. dépôts : données (privé) et site (public) reliés au besoin ; les réglages du site
	// sont écrits dans topo.yaml avant la sauvegarde, qui les emporte
	step("Préparation des dépôts")
	dataRepo, err := s.ensureDataRepo(ctx, acct, t)
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.DataRepo = dataRepo })
	cfg, err := s.ensureSiteRepo(ctx, acct, t, withPDF, key)
	if err != nil {
		return err
	}
	owner, name, _ := s.gh.repoOf(cfg.Git)
	s.pub.update(key, func(j *pubJob) {
		j.SiteRepo, j.Branch, j.PagesURL = owner+"/"+name, cfg.BranchName(), cfg.PagesURL()
	})

	// 2. sauvegarde des données
	step("Sauvegarde des données")
	s.gh.mu.Lock()
	running := s.gh.data != nil && s.gh.data.State == "running"
	djob := &dataJob{State: "running", Step: "Enregistrement d'une version", Started: time.Now()}
	if !running {
		s.gh.data = djob
	}
	s.gh.mu.Unlock()
	if running {
		return errors.New("un envoi des données est déjà en cours")
	}
	res, err := s.syncData(ctx, func(t string) { step("Sauvegarde des données · " + t) })
	now := time.Now()
	s.gh.mu.Lock()
	djob.Finished, djob.Step = &now, ""
	if err != nil {
		djob.State, djob.Error = "error", scrubPaths(err.Error())
	} else {
		djob.State, djob.Result = "done", &res
	}
	s.gh.mu.Unlock()
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.Data = &res })

	// 3. site, construit après la récupération des modifications faites ailleurs
	t, _, err = s.loadTopo()
	if err != nil {
		return err
	}
	if errs := topoErrors(t); len(errs) > 0 {
		return fmt.Errorf("%w : %s", errTopoInvalid, errs[0])
	}
	if t.Publish != nil && t.Publish.Git == cfg.Git { // réglages éventuellement venus d'ailleurs (branche)
		cfg.Branch = t.Publish.Branch
	}
	pres, err := s.buildAndPublish(ctx, cfg, step)
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.Result = &pres })

	// 4. mise en ligne par GitHub Pages (une à deux minutes) : jamais un échec de la publication
	step("Mise en ligne par GitHub Pages")
	s.waitPages(ctx, acct, owner, name, pres.Commit, key)
	return nil
}

// ensureDataRepo : dépôt des données (compte/nom), relié au besoin.
func (s *scope) ensureDataRepo(ctx context.Context, acct *github.Account, t *model.Topo) (string, error) {
	if lr, err := s.repo(); err == nil {
		if rem := lr.Remote(); rem != "" {
			if o, n, ok := s.gh.repoOf(rem); ok {
				return o + "/" + n, nil
			}
			return cleanRemote(rem), nil // autre hébergeur : l'accès de git sur la machine
		}
	}
	title := t.Title
	if !s.standalone {
		if ws, err := s.workspace(); err == nil && ws.Library.Name != "" {
			title = ws.Library.Name
		} else {
			title = "bibliotheque-topos"
		}
	}
	desc := "Données du topo"
	if !s.standalone {
		desc = "Données de la bibliothèque de topos"
	}
	repo, err := s.freeRepo(ctx, acct, repoBase(title, "topo")+"-donnees", desc+" (topo)", true)
	if err != nil {
		return "", err
	}
	lr, err := history.Init(s.dir)
	if err != nil {
		return "", errors.New(scrubPaths(err.Error()))
	}
	if err := lr.SetRemote(s.gh.cfg.remote(repo.Owner.Login, repo.Name)); err != nil {
		return "", errors.New(scrubPaths(err.Error()))
	}
	s.broadcast("history")
	return repo.FullName, nil
}

// ensureSiteRepo : réglages de publication du topo, dépôt public créé au besoin. Le PDF
// suit la case de la publication.
func (s *scope) ensureSiteRepo(ctx context.Context, acct *github.Account, t *model.Topo, withPDF bool, key string) (model.Publish, error) {
	if p := t.Publish; p != nil && p.Git != "" {
		if _, _, ok := s.gh.repoOf(p.Git); ok {
			cfg := *p
			if cfg.PDF == withPDF {
				return cfg, nil
			}
			cfg.PDF = withPDF
			return cfg, s.savePublish(&cfg, key)
		}
	}
	desc := "Site du topo"
	if t.Title != "" {
		desc += " « " + t.Title + " »"
	}
	repo, err := s.freeRepo(ctx, acct, repoBase(t.Title, "topo"), desc+" (publié par topo)", false)
	if err != nil {
		return model.Publish{}, err
	}
	cfg := model.Publish{Git: s.gh.cfg.remote(repo.Owner.Login, repo.Name), PDF: withPDF}
	return cfg, s.savePublish(&cfg, key)
}

func (s *scope) savePublish(cfg *model.Publish, key string) error {
	unlock := s.topoLock()
	mt, err := model.SaveTopoPublish(s.dir, cfg, 0)
	unlock()
	s.invalidateLoad()
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.TopoMTime = strconv.FormatInt(mt, 10) })
	return nil
}

// waitPages attend que GitHub Pages ait construit le commit publié (Live), au plus
// pagesTimeout ; sinon un avertissement, la publication elle-même est faite.
func (s *scope) waitPages(ctx context.Context, acct *github.Account, owner, name, commit, key string) {
	ctx, cancel := context.WithTimeout(ctx, pagesTimeout)
	defer cancel()
	warn := func(w string) {
		s.pub.update(key, func(j *pubJob) {
			if j.Result != nil {
				j.Result.Warnings = append(j.Result.Warnings, w)
			}
		})
	}
	for {
		b, err := s.gh.cfg.Client.LatestPagesBuild(ctx, acct.Token, owner, name)
		if err == nil && commit != "" && strings.HasPrefix(b.Commit, commit) {
			switch b.Status {
			case "built":
				s.pub.update(key, func(j *pubJob) { j.Live = true })
				return
			case "errored":
				warn("GitHub Pages n'a pas pu mettre le site en ligne : " + b.Error.Message)
				return
			}
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				warn("GitHub Pages n'a pas encore mis la nouvelle version en ligne : elle le sera dans quelques minutes.")
			}
			return
		case <-time.After(pagesPoll):
		}
	}
}

// pagesPoll : rythme du suivi de GitHub Pages (les tests le raccourcissent).
var pagesPoll = 5 * time.Second
