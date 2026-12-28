package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Données de l'espace de travail sur GitHub (le dossier ouvert : bibliothèque ou topo
// autonome, tel qu'il est versionné par l'historique) : un dépôt privé, réglé comme
// « origin » du dépôt Git local. « Envoyer » crée une version des modifications en cours,
// récupère celles faites ailleurs (fusion, annulée en cas de conflit) puis envoie.
//
//	GET  /api/github/data                -> {git, versioned, remote, repo, ahead, changes, job}
//	POST /api/github/data/connect {repo} -> idem   (dépôt « nom » ou « compte/nom », créé privé au besoin)
//	POST /api/github/data/sync {}        -> 202 {job}
//	POST /api/github/data/pull {save?}   -> 202 (récupère sans rien envoyer, voir autopull.go)

// dataJob : envoi en cours ou dernier envoi des données (en mémoire).
type dataJob struct {
	State    jobState            `json:"state"`
	Step     string              `json:"step,omitempty"`
	Started  time.Time           `json:"started"`
	Finished *time.Time          `json:"finished,omitempty"`
	Error    string              `json:"error,omitempty"`
	Result   *history.SyncResult `json:"result,omitempty"`
}

// ensureRepo : le dépôt nommé par l'utilisateur (« nom » : celui du compte connecté,
// « compte/nom » : d'un autre compte ou d'une organisation), créé s'il n'existe pas.
func (s *Server) ensureRepo(ctx context.Context, acct *github.Account, input, desc string, private bool) (forge.Repo, bool, error) {
	owner, name := acct.Login, strings.TrimSuffix(strings.TrimSpace(input), ".git")
	if i := strings.IndexByte(name, '/'); i >= 0 {
		owner, name = name[:i], name[i+1:]
	}
	if !forge.ValidRepoName(owner) || !forge.ValidRepoName(name) {
		return forge.Repo{}, false, i18n.New("nom de dépôt invalide : lettres, chiffres, . _ - seulement (ou compte/nom)")
	}
	c := s.gh.forge(acct)
	repo, err := c.GetRepo(ctx, acct.Token, owner, name)
	if errors.Is(err, forge.ErrNotFound) {
		org := ""
		if !strings.EqualFold(owner, acct.Login) {
			org = owner
		}
		repo, err = c.CreateRepo(ctx, acct.Token, org, name, desc, private)
		if err != nil {
			return repo, false, errors.New("création du dépôt : " + err.Error())
		}
		s.logf("%s : dépôt %s créé", c.Name(), repo.FullName())
		return repo, true, nil
	}
	if err != nil {
		return repo, false, err
	}
	if !repo.CanPush {
		return repo, false, errors.New("le compte " + acct.Login + " ne peut pas écrire dans " + repo.FullName())
	}
	return repo, false, nil
}

// cleanRemote : adresse affichable (sans identifiant éventuel).
func cleanRemote(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return raw
}

func (s *Server) dataInfo() map[string]any {
	m := map[string]any{"git": gitAvailable(), "versioned": false}
	g := &s.gh
	g.mu.Lock()
	if j := g.data; j != nil {
		c := *j
		m["job"] = &c
	}
	g.mu.Unlock()
	repo, err := s.repo()
	if err != nil {
		return m
	}
	m["versioned"] = true
	rem := repo.Remote()
	m["remote"] = cleanRemote(rem)
	if o, n, ok := g.repoOf(rem); ok {
		m["repo"] = o + "/" + n
	}
	m["ahead"] = repo.Ahead()
	if p := g.getPull(); !p.At.IsZero() || p.Phase != "" {
		m["pull"] = p
	}
	if ch, err := repo.Changes(s.dir); err == nil {
		m["changes"] = len(ch)
	}
	return m
}

func (s *Server) handleDataGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.dataInfo())
}

func (s *Server) handleDataConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo string `json:"repo"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	acct := s.gh.account()
	if acct == nil {
		apiError(w, 400, "connectez d'abord votre compte")
		return
	}
	if !gitAvailable() {
		apiError(w, 400, "git est introuvable : installez-le pour envoyer les données")
		return
	}
	if s.dataRunning() {
		apiError(w, 409, "un envoi est en cours")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	repo, _, err := s.ensureRepo(ctx, acct, req.Repo, "Données du topo (topo)", true)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	lr, err := history.Init(s.dir)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := lr.SetRemote(s.gh.remote(s.gh.forge(acct), repo.Owner, repo.Name)); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	s.broadcast("history")
	m := s.dataInfo()
	m["public"] = !repo.Private
	writeJSON(w, 200, m)
}

func (s *Server) dataRunning() bool {
	s.gh.mu.Lock()
	defer s.gh.mu.Unlock()
	return s.gh.data != nil && s.gh.data.State == jobRunning
}

func (s *Server) handleDataSync(w http.ResponseWriter, r *http.Request) {
	if !gitAvailable() {
		apiError(w, 400, "git est introuvable : installez-le pour envoyer les données")
		return
	}
	repo, err := s.repo()
	if err != nil {
		apiError(w, 400, "réglez d'abord le dépôt des données")
		return
	}
	if repo.Remote() == "" {
		apiError(w, 400, "réglez d'abord le dépôt des données")
		return
	}
	g := &s.gh
	g.mu.Lock()
	if g.data != nil && g.data.State == jobRunning {
		g.mu.Unlock()
		apiError(w, 409, "un envoi est déjà en cours")
		return
	}
	job := &dataJob{State: jobRunning, Step: "Enregistrement d'une version", Started: time.Now()}
	g.data = job
	g.mu.Unlock()
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); defer s.recoverTask("runDataSync"); s.runDataSync(bg, job) }()
	writeJSON(w, 202, map[string]any{"job": s.dataInfo()["job"]})
}

func (s *Server) runDataSync(ctx context.Context, job *dataJob) {
	step := func(t string) { s.gh.mu.Lock(); job.Step = t; s.gh.mu.Unlock(); s.notifyData() }
	res, err := s.syncData(ctx, step)
	now := time.Now()
	s.gh.mu.Lock()
	job.Finished, job.Step = &now, ""
	if err != nil {
		job.State, job.Error = jobError, scrubPaths(err.Error())
	} else {
		job.State, job.Result = jobDone, &res
	}
	s.gh.mu.Unlock()
	if err != nil {
		s.logf("envoi des données : %v", err)
	} else {
		s.logf("envoi des données : %d versions envoyées, %d récupérées (%s)", res.Pushed, res.Pulled, res.Branch)
	}
	s.notifyData()
	s.broadcast("history")
}

func (s *Server) syncData(ctx context.Context, step func(string)) (history.SyncResult, error) {
	// version des modifications en cours (écritures de l'éditeur suspendues le temps du commit)
	s.migMu.RLock()
	_, err := s.versionAll("")
	s.migMu.RUnlock()
	if err != nil {
		return history.SyncResult{}, err
	}
	repo, err := s.repo()
	if err != nil {
		return history.SyncResult{}, err
	}
	s.gh.smu.Lock()
	defer s.gh.smu.Unlock()
	if err := s.refreshWorkflows(ctx, repo); err != nil {
		s.logf("publication automatique : version de croquis non mise à jour : %v", err)
	}
	res, err := repo.Sync(ctx, s.syncOptions(repo, step))
	if err == nil {
		s.gh.setPull(pullState{At: time.Now(), Version: repo.SyncedAt(ctx)}) // à jour avec le dépôt
	}
	return res, err
}

// syncOptions : accès de git (compte connecté pour un dépôt de son hébergeur), auteur des
// fusions, et verrou des écritures de l'éditeur pendant qu'une fusion réécrit des fichiers.
func (s *Server) syncOptions(repo *history.Repo, step func(string)) history.SyncOptions {
	var env []string
	if _, _, ok := s.gh.repoOf(repo.Remote()); ok {
		if a := s.gh.account(); a != nil {
			env = s.gh.forge(a).GitEnv(*a)
		}
	}
	return history.SyncOptions{Env: env, Author: s.author(), Step: step,
		Lock: func() func() { s.migMu.Lock(); return s.migMu.Unlock }}
}

// GET /api/github/data/conflicts -> {files: [{path, mine, theirs, binary}]}   (rien n'est modifié)
func (s *Server) handleDataConflicts(w http.ResponseWriter, r *http.Request) {
	repo, err := s.repo()
	if err != nil || repo.Remote() == "" {
		apiError(w, 400, "réglez d'abord le dépôt des données")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	files, err := repo.Conflicts(ctx, s.syncOptions(repo, nil))
	if err != nil {
		apiError(w, 502, "%v", err)
		return
	}
	if files == nil {
		files = []history.ConflictFile{}
	}
	writeJSON(w, 200, map[string]any{"files": files})
}

// POST /api/github/data/resolve {choices: {chemin: mine|theirs}} -> {result}
func (s *Server) handleDataResolve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Choices map[string]string `json:"choices"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	for p, c := range req.Choices {
		if c != history.KeepMine && c != history.KeepTheirs {
			apiError(w, 400, "choix invalide pour %s", p)
			return
		}
	}
	repo, err := s.repo()
	if err != nil || repo.Remote() == "" {
		apiError(w, 400, "réglez d'abord le dépôt des données")
		return
	}
	if s.dataRunning() {
		apiError(w, 409, "un envoi est en cours")
		return
	}
	s.migMu.RLock()
	_, err = s.versionAll("")
	s.migMu.RUnlock()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	s.gh.smu.Lock()
	res, err := repo.Resolve(ctx, s.syncOptions(repo, nil), req.Choices)
	s.gh.smu.Unlock()
	if err == nil {
		s.gh.setPull(pullState{At: time.Now(), Version: repo.SyncedAt(ctx)})
	}
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	s.broadcast("history")
	s.logf("conflit résolu : %d versions envoyées", res.Pushed)
	writeJSON(w, 200, map[string]any{"result": res})
}
