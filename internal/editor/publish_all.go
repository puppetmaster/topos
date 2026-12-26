package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/pages"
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
	fixTypst     = "typst"    // PDF impossible (typst absent, délai dépassé) : publier sans le PDF
	fixScope     = "scope"    // jeton sans un droit nécessaire : en créer un nouveau
	fixDataRepo  = "datarepo" // dépôt des données choisi : d'autres données, sans lien avec le dossier
	fixBranch    = "branch"   // même topo dans le dépôt, mais le dossier est sur une autre branche
	fixForge     = "forge"    // topo relié à un autre hébergeur que celui du compte : changer de compte
	fixTopo      = "topo"     // erreurs du topo à corriger (page de vérification)
	fixConflict  = "conflict" // modifications faites ailleurs sur les mêmes fichiers
	fixNetwork   = "network"  // hébergeur injoignable : vérifier la connexion
	fixRetry     = "retry"    // autre échec : réessayer
	pagesTimeout = 5 * time.Minute
)

func apiFix(w http.ResponseWriter, code int, fix, format string, a ...any) {
	writeJSON(w, code, map[string]string{"error": scrubPaths(i18n.T(i18n.WriterLang(w), format, a...)), "fix": fix})
}

// fixOf : remède d'un échec de la publication.
func fixOf(err error) string {
	msg := strings.ToLower(err.Error())
	var of *otherForgeError
	var se *forge.ScopeError
	var nb *history.NoBranchError
	switch {
	case errors.As(err, &nb) && len(nb.Related) > 0:
		return fixBranch
	case errors.As(err, &of):
		return fixForge
	case errors.As(err, &se):
		return fixScope
	case errors.Is(err, history.ErrUnrelated), errors.As(err, &nb):
		return fixDataRepo
	case errors.Is(err, forge.ErrAuth), containsAny(msg, "authentication failed", "could not read username", "invalid username or password",
		"returned error: 401", "returned error: 403"), strings.Contains(msg, "permission to") && strings.Contains(msg, "denied"):
		return fixConnect // (403 : jeton sans droit d'écriture)
	case errors.Is(err, errRemoteBuild), errors.Is(err, errRemoteStart):
		return fixBuild
	case errors.Is(err, history.ErrConflict):
		return fixConflict
	case errors.Is(err, errTopoInvalid):
		return fixTopo
	case strings.Contains(msg, "typst"):
		return fixTypst // PDF : délai dépassé, échec de typst
	case containsAny(msg, "injoignable", "could not resolve host", "failed to connect", "connection timed out", "operation timed out",
		"connection refused", "network is unreachable", "no route to host"):
		return fixNetwork
	}
	return fixRetry
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// otherForgeError : le topo est relié (données ou site) à un dépôt d'un autre hébergeur
// que celui du compte connecté ; topo n'y a aucun accès.
type otherForgeError struct{ What, Host, Account string }

func (e *otherForgeError) Error() string {
	return e.What + " de ce topo sont sur " + e.Host + ", mais le compte connecté est sur " + e.Account +
		" : connectez-vous à " + e.Host + " pour continuer"
}

// foreignHost : hôte d'une adresse https d'un dépôt que la forge du compte ne reconnaît
// pas (vide : adresse de la forge du compte, ou ssh / chemin local, publiés avec l'accès de
// git sur la machine).
func (s *Server) foreignHost(remote string) string {
	if _, _, ok := s.gh.repoOf(remote); ok {
		return ""
	}
	u, err := url.Parse(remote)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.Host
}

var errTopoInvalid = i18n.New("le topo a des erreurs à corriger avant de publier")

// topoErrors : erreurs bloquantes du topo (jamais les avertissements).
func topoErrors(t *model.Topo, lang string) []string {
	var out []string
	for _, is := range t.Check() {
		if !is.Warning {
			out = append(out, is.Line(lang))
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
	if b == "" || !forge.ValidRepoName(b) {
		return fallback
	}
	return b
}

// freeRepo crée un dépôt du compte nommé base, ou base-2… base-20 si le nom est pris
// (jamais un dépôt existant : il pourrait contenir autre chose).
func (s *Server) freeRepo(ctx context.Context, acct *github.Account, base, desc string, private bool) (forge.Repo, error) {
	c := s.gh.forge(acct)
	for i := 1; i <= 20; i++ {
		name := base
		if i > 1 {
			name = base + "-" + strconv.Itoa(i)
		}
		_, err := c.GetRepo(ctx, acct.Token, acct.Login, name)
		if err == nil {
			continue // pris
		}
		if !errors.Is(err, forge.ErrNotFound) {
			return forge.Repo{}, err
		}
		repo, err := c.CreateRepo(ctx, acct.Token, "", name, desc, private)
		if err != nil {
			return repo, i18n.Errorf("création du dépôt %s : %w", name, err)
		}
		s.logf("%s : dépôt %s créé", c.Name(), repo.FullName())
		return repo, nil
	}
	return forge.Repo{}, i18n.Errorf("aucun nom libre pour le dépôt %s", base)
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
	acct := s.gh.account()
	if acct == nil {
		apiFix(w, 400, fixConnect, "connectez d'abord votre compte")
		return
	}
	if !gitAvailable() {
		apiFix(w, 400, fixGit, "git est introuvable sur cette machine")
		return
	}
	// site à construire : hébergeur avec site, ou réglage déjà présent ; sinon la sauvegarde
	// des données seulement, jamais bloquée par les erreurs du topo ni par typst
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	site := s.gh.forge(acct).PagesBranch() != "" || (t.Publish != nil && t.Publish.Git != "")
	if s.opts.Remote {
		site = s.remoteSite(acct)
	}
	if site && req.PDF && !s.opts.Remote && !typstAvailable() {
		apiFix(w, 400, fixTypst, "typst est introuvable : le PDF ne peut pas être joint")
		return
	}
	if errs := topoErrors(t, s.lang); site && len(errs) > 0 {
		if n := len(errs) - 1; n > 0 {
			apiFix(w, 400, fixTopo, "%v : %s%s", errTopoInvalid, errs[0], i18n.N(i18n.WriterLang(w), n, " (et %d autre)", " (et %d autres)", n))
		} else {
			apiFix(w, 400, fixTopo, "%v : %s", errTopoInvalid, errs[0])
		}
		return
	}
	if s.dataRunning() {
		apiError(w, 409, "un envoi des données est déjà en cours")
		return
	}
	key := s.v.key
	s.pub.mu.Lock()
	if j := s.pub.jobs[key]; j != nil && j.State == jobRunning {
		s.pub.mu.Unlock()
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	last := s.pub.jobs[key]
	repair := last != nil && last.Fix == fixBuild
	if s.pub.jobs == nil {
		s.pub.jobs = map[string]*pubJob{}
	}
	job := &pubJob{State: jobRunning, Step: "Préparation", Started: time.Now(), All: true}
	s.pub.jobs[key] = job
	s.pub.mu.Unlock()
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.recoverTask("runPublishAll")
		s.runPublishAll(bg, key, req.PDF, repair)
	}()
	writeJSON(w, 202, map[string]any{"job": s.pub.get(key)})
}

func (s *scope) runPublishAll(ctx context.Context, key string, withPDF, repair bool) {
	step := func(txt string) {
		s.pub.update(key, func(j *pubJob) { j.Step = txt })
		s.broadcast("publish:" + key)
	}
	err := s.safely("la publication", func() error { return s.publishAll(ctx, key, withPDF, repair, step) })
	now := time.Now()
	s.pub.update(key, func(j *pubJob) {
		j.Finished, j.Step = &now, ""
		if err != nil {
			j.State, j.Error, j.Fix = jobError, scrubPaths(err.Error()), fixOf(err)
			return
		}
		j.State = jobDone
	})
	if err != nil {
		s.logf("publication de %s : %v", key, err)
	}
	s.broadcast("publish:" + key)
	s.broadcast("github:data")
	s.broadcast("history")
}

func (s *scope) publishAll(ctx context.Context, key string, withPDF, repair bool, step func(string)) error {
	acct := s.gh.account()
	if acct == nil {
		return forge.ErrAuth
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
	f := s.gh.forge(acct)
	var cfg model.Publish
	if s.opts.Remote && !s.remoteSite(acct) {
		err = errNoPages // seul GitHub construit le site à la place de l'appareil
	} else {
		cfg, err = s.ensureSiteRepo(ctx, acct, t, withPDF, key)
	}
	noSite := errors.Is(err, errNoPages) // hébergeur sans site : les données seulement
	if err != nil && !noSite {
		return err
	}
	owner, name, onForge := s.gh.repoOf(cfg.Git) // faux : dépôt ssh ou local, hors de la forge
	siteURL := ""
	if onForge {
		siteURL = f.PagesURL(owner, name)
	}
	s.pub.update(key, func(j *pubJob) {
		j.Forge, j.NoSite = f.Name(), noSite
		if !noSite {
			j.Branch, j.PagesURL = cfg.BranchName(), siteURL
			if onForge {
				j.SiteRepo = owner + "/" + name
			}
		}
	})

	var warnings []string
	if s.opts.Remote && !noSite {
		if warnings, err = s.prepareRemote(ctx, acct, cfg, owner, name, repair); err != nil {
			return err
		}
	}

	// 2. sauvegarde des données
	step("Sauvegarde des données")
	s.gh.mu.Lock()
	running := s.gh.data != nil && s.gh.data.State == jobRunning
	djob := &dataJob{State: jobRunning, Step: "Enregistrement d'une version", Started: time.Now()}
	if !running {
		s.gh.data = djob
	}
	s.gh.mu.Unlock()
	if running {
		return i18n.New("un envoi des données est déjà en cours")
	}
	res, err := s.syncData(ctx, func(t string) { step("Sauvegarde des données · " + t) })
	now := time.Now()
	s.gh.mu.Lock()
	djob.Finished, djob.Step = &now, ""
	if err != nil {
		djob.State, djob.Error = jobError, scrubPaths(err.Error())
	} else {
		djob.State, djob.Result = jobDone, &res
	}
	s.gh.mu.Unlock()
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.Data = &res })

	if noSite {
		return nil
	}

	// 3. site, construit après la récupération des modifications faites ailleurs
	t, _, err = s.loadTopo()
	if err != nil {
		return err
	}
	if errs := topoErrors(t, s.lang); len(errs) > 0 {
		return fmt.Errorf("%w : %s", errTopoInvalid, errs[0])
	}
	if t.Publish != nil && t.Publish.Git == cfg.Git { // réglages éventuellement venus d'ailleurs (branche)
		cfg.Branch = t.Publish.Branch
	}
	if s.opts.Remote {
		s.pub.update(key, func(j *pubJob) { j.Result = &pages.Result{Warnings: warnings} })
		step("Construction par GitHub")
		done, err := s.followRemote(ctx, acct, key, res.Branch, res.Pushed > 0)
		if err != nil || !done {
			return err // pas finie ou remplacée par une plus récente : GitHub continue seul
		}
		commit, err := s.gh.cfg.Client.BranchHead(ctx, acct.Token, owner, name, cfg.BranchName())
		if err != nil {
			return err
		}
		step("Mise en ligne par " + f.Name())
		s.waitPages(ctx, acct, owner, name, commit, siteURL, "", key)
		return nil
	}
	// témoin de cette version, lu sur le site quand l'hébergeur ne dit pas lui-même où en
	// est la mise en ligne
	var extra map[string][]byte
	marker := ""
	if _, builds := f.(forge.PagesBuilds); !builds && siteURL != "" {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		marker = hex.EncodeToString(b)
		extra = map[string][]byte{pagesMarker: []byte(marker + "\n")}
	}
	pres, err := s.buildAndPublish(ctx, cfg, step, extra)
	if err != nil {
		return err
	}
	s.pub.update(key, func(j *pubJob) { j.Result = &pres })

	// 4. mise en ligne (une à deux minutes) : jamais un échec de la publication
	if onForge {
		step("Mise en ligne par " + f.Name())
		s.waitPages(ctx, acct, owner, name, pres.Commit, siteURL, marker, key)
	}
	return nil
}

// ensureDataRepo : dépôt des données (compte/nom), relié au besoin.
func (s *scope) ensureDataRepo(ctx context.Context, acct *github.Account, t *model.Topo) (string, error) {
	if lr, err := s.repo(); err == nil {
		if rem := lr.Remote(); rem != "" {
			if o, n, ok := s.gh.repoOf(rem); ok {
				return o + "/" + n, nil
			}
			if h := s.foreignHost(rem); h != "" {
				return "", &otherForgeError{What: "Les données", Host: h, Account: s.gh.forge(acct).Name()}
			}
			return cleanRemote(rem), nil // ssh, chemin local : l'accès de git sur la machine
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
	if err := lr.SetRemote(s.gh.remote(s.gh.forge(acct), repo.Owner, repo.Name)); err != nil {
		return "", errors.New(scrubPaths(err.Error()))
	}
	s.broadcast("history")
	return repo.FullName(), nil
}

// ensureSiteRepo : réglages de publication du topo, dépôt public créé au besoin. Le PDF
// suit la case de la publication.
func (s *scope) ensureSiteRepo(ctx context.Context, acct *github.Account, t *model.Topo, withPDF bool, key string) (model.Publish, error) {
	if p := t.Publish; p != nil && p.Git != "" {
		// réglage existant : jamais remplacé (un dépôt d'un autre hébergeur est signalé,
		// ssh ou chemin local publiés avec l'accès de git sur la machine)
		if h := s.foreignHost(p.Git); h != "" {
			return model.Publish{}, &otherForgeError{What: "Le site", Host: h, Account: s.gh.forge(acct).Name()}
		}
		cfg := *p
		if cfg.PDF == withPDF {
			return cfg, nil
		}
		cfg.PDF = withPDF
		return cfg, s.savePublish(&cfg, key)
	}
	desc := "Site du topo"
	if t.Title != "" {
		desc += " « " + t.Title + " »"
	}
	f := s.gh.forge(acct)
	if f.PagesBranch() == "" {
		return model.Publish{}, errNoPages
	}
	repo, err := s.freeRepo(ctx, acct, repoBase(t.Title, "topo"), desc+" (publié par croquis)", false)
	if err != nil {
		return model.Publish{}, err
	}
	cfg := model.Publish{Git: s.gh.remote(f, repo.Owner, repo.Name), PDF: withPDF}
	if b := f.PagesBranch(); b != model.DefaultPagesBranch {
		cfg.Branch = b
	}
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

// waitPages attend que la nouvelle version du site soit en ligne (Live), au plus
// pagesTimeout ; sinon un avertissement, la publication elle-même est faite. GitHub le dit
// (forge.PagesBuilds) ; ailleurs, l'éditeur lit sur le site le fichier témoin publié avec
// cette version (marker).
func (s *scope) waitPages(ctx context.Context, acct *github.Account, owner, name, commit, siteURL, marker, key string) {
	ctx, cancel := context.WithTimeout(ctx, pagesTimeout)
	defer cancel()
	warn := func(w string) {
		s.pub.update(key, func(j *pubJob) {
			if j.Result != nil {
				j.Result.Warnings = append(j.Result.Warnings, w)
			}
		})
	}
	f := s.gh.forge(acct)
	builds, _ := f.(forge.PagesBuilds)
	for {
		var live bool
		var failure string
		if builds != nil {
			live, failure, _ = builds.PagesLive(ctx, acct.Token, owner, name, commit)
		} else if siteURL != "" && marker != "" {
			live = s.markerOnline(ctx, siteURL+pagesMarker, marker)
		}
		switch {
		case live:
			s.pub.update(key, func(j *pubJob) { j.Live = true })
			return
		case failure != "":
			warn(f.Name() + " n'a pas pu mettre le site en ligne : " + failure)
			return
		}
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				warn(f.Name() + " n'a pas encore mis la nouvelle version en ligne : elle le sera dans quelques minutes.")
			}
			return
		case <-time.After(pagesPoll):
		}
	}
}

// pagesMarker : fichier témoin publié à la racine du site (contenu : marqueur de la version).
const pagesMarker = "topo-publication.txt"

// markerOnline : le site sert-il le témoin de cette version ?
func (s *scope) markerOnline(ctx context.Context, u, marker string) bool {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second) // une tentative bloquée ne prend pas toute l'attente
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u+"?v="+marker, nil)
	if err != nil {
		return false
	}
	h := http.DefaultClient
	if s.gh.cfg != nil && s.gh.cfg.HTTP != nil {
		h = s.gh.cfg.HTTP
	}
	resp, err := h.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return resp.StatusCode == 200 && strings.TrimSpace(string(b)) == marker
}

var errNoPages = i18n.New("cet hébergeur ne publie pas de site web")

// pagesPoll : rythme du suivi de la mise en ligne (les tests le raccourcissent).
var pagesPoll = 5 * time.Second
