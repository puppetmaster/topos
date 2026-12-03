package editor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/model"
)

// Compte GitHub de l'éditeur (application de bureau, topo serve) : connexion par code,
// sans clé SSH ni jeton à copier. L'utilisateur reçoit un code de 8 caractères, le saisit
// sur github.com/login/device et valide ; l'éditeur attend la validation en arrière-plan
// puis range le compte sur la machine (internal/github, Store). Le jeton n'est jamais
// renvoyé au navigateur. Ensuite, « Publier sur GitHub » crée au besoin le dépôt du site,
// le règle dans topo.yaml, publie et active GitHub Pages.
//
//	GET  /api/github                 -> {available, account: {login,name}|null, login: {user_code,verification_uri,expires,state,error}|null}
//	POST /api/github/login {}        -> idem (connexion commencée : login.state = pending)
//	POST /api/github/login/cancel {} -> idem
//	POST /api/github/logout {}       -> idem (compte oublié sur cette machine)
//	POST /api/publish/github {repo, pdf} -> 202 {job}   (et /api/t/{topo}/publish/github)

// GitHubClientID : identifiant (public) de l'application OAuth de topo sur GitHub, fixé à
// la construction (-ldflags "-X …/internal/editor.GitHubClientID=…") ; la variable
// TOPO_GITHUB_CLIENT_ID le remplace. Vide : connexion GitHub indisponible.
var GitHubClientID = "Ov23liFKm6BKKq43fb1N"

// GitHubOptions : application OAuth, compte rangé, client de l'API.
type GitHubOptions struct {
	ClientID string
	Store    *github.Store
	Client   *github.Client
	// Remote : adresse git d'un dépôt (défaut https://github.com/<compte>/<dépôt>.git) ;
	// les tests y mettent un dépôt nu local.
	Remote func(owner, name string) string
}

func (g *GitHubOptions) remote(owner, name string) string {
	if g.Remote != nil {
		return g.Remote(owner, name)
	}
	return "https://github.com/" + owner + "/" + name + ".git"
}

// repoOf : compte et dépôt d'une adresse de publication qui désigne un dépôt GitHub
// (ok faux pour un autre hébergeur : la publication garde alors l'accès de git).
func (g *ghState) repoOf(remote string) (owner, name string, ok bool) {
	if g.cfg == nil {
		return "", "", false
	}
	if g.cfg.Remote == nil {
		return github.RepoOf(remote)
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimRight(remote, "/"), ".git"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	owner, name = parts[len(parts)-2], parts[len(parts)-1]
	return owner, name, github.ValidRepoName(owner) && github.ValidRepoName(name) && g.cfg.remote(owner, name) == remote
}

// githubConfig : réglage de la connexion GitHub, nil si indisponible (mode hébergé,
// aucun identifiant d'application).
func githubConfig(opts Options, logf func(string, ...any)) *GitHubOptions {
	if opts.Authorizer != nil || opts.Hosted != nil || opts.Publisher != nil {
		return nil
	}
	if g := opts.GitHub; g != nil {
		if g.ClientID == "" || g.Store == nil {
			return nil
		}
		if g.Client == nil {
			c := *g
			c.Client = github.New()
			return &c
		}
		return g
	}
	id := strings.TrimSpace(os.Getenv("TOPO_GITHUB_CLIENT_ID"))
	if id == "" {
		id = GitHubClientID
	}
	if id == "" {
		return nil
	}
	st, err := github.DefaultStore()
	if err != nil {
		logf("connexion GitHub indisponible : %v", err)
		return nil
	}
	return &GitHubOptions{ClientID: id, Store: st, Client: github.New()}
}

// ghLogin : connexion en cours (code affiché, attente de la validation).
type ghLogin struct {
	UserCode string    `json:"user_code"`
	URI      string    `json:"verification_uri"`
	Expires  time.Time `json:"expires"`
	State    string    `json:"state"` // pending | error
	Error    string    `json:"error,omitempty"`
	cancel   context.CancelFunc
}

type ghState struct {
	cfg   *GitHubOptions // nil : indisponible
	mu    sync.Mutex
	login *ghLogin
}

// account : compte connecté, nil sinon (ou fichier illisible).
func (g *ghState) account() *github.Account {
	if g.cfg == nil {
		return nil
	}
	a, err := g.cfg.Store.Load()
	if err != nil {
		return nil
	}
	return a
}

// info : état public (jamais le jeton).
func (g *ghState) info() map[string]any {
	m := map[string]any{"available": g.cfg != nil, "account": nil, "login": nil}
	if g.cfg == nil {
		return m
	}
	a, err := g.cfg.Store.Load()
	switch {
	case err != nil:
		m["error"] = scrubPaths(err.Error())
	case a != nil:
		m["account"] = map[string]string{"login": a.Login, "name": a.Name}
	}
	g.mu.Lock()
	if l := g.login; l != nil {
		c := *l
		m["login"] = &c
	}
	g.mu.Unlock()
	return m
}

func (s *Server) handleGitHubGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.gh.info())
}

func (s *Server) handleGitHubLogin(w http.ResponseWriter, r *http.Request) {
	g := &s.gh
	g.mu.Lock()
	if l := g.login; l != nil && l.State == "pending" && time.Now().Before(l.Expires) {
		g.mu.Unlock()
		writeJSON(w, 200, g.info()) // déjà commencée : même code
		return
	}
	g.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	d, err := g.cfg.Client.StartDevice(ctx, g.cfg.ClientID)
	cancel()
	if err != nil {
		apiError(w, 502, "%v", err)
		return
	}
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	exp := time.Now().Add(time.Duration(d.ExpiresIn) * time.Second)
	if d.ExpiresIn <= 0 {
		exp = time.Now().Add(15 * time.Minute)
	}
	pctx, pcancel := context.WithDeadline(bg, exp)
	l := &ghLogin{UserCode: d.UserCode, URI: d.VerificationURI, Expires: exp, State: "pending", cancel: pcancel}
	g.mu.Lock()
	if old := g.login; old != nil && old.cancel != nil {
		old.cancel()
	}
	g.login = l
	g.mu.Unlock()
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.waitGitHub(pctx, l, d) }()
	writeJSON(w, 200, g.info())
}

// waitGitHub attend la validation du code (au rythme demandé par GitHub), puis range le compte.
func (s *Server) waitGitHub(ctx context.Context, l *ghLogin, d github.DeviceCode) {
	g := &s.gh
	defer l.cancel()
	fail := func(msg string) {
		g.mu.Lock()
		if g.login == l {
			l.State, l.Error = "error", msg
		}
		g.mu.Unlock()
		s.broadcast("github")
	}
	every := time.Duration(d.Interval) * time.Second
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fail(github.ErrExpired.Error())
			}
			return
		case <-time.After(every):
		}
		tok, err := g.cfg.Client.PollDevice(ctx, g.cfg.ClientID, d.DeviceCode)
		switch {
		case errors.Is(err, github.ErrPending):
			continue
		case errors.Is(err, github.ErrSlowDown):
			every += 5 * time.Second
			continue
		case err != nil:
			if ctx.Err() != nil {
				return
			}
			fail(err.Error())
			return
		}
		u, err := g.cfg.Client.User(ctx, tok)
		if err != nil {
			fail(err.Error())
			return
		}
		if err := g.cfg.Store.Save(github.Account{Login: u.Login, Name: u.Name, Token: tok}); err != nil {
			fail("enregistrement du compte : " + scrubPaths(err.Error()))
			return
		}
		g.mu.Lock()
		if g.login == l {
			g.login = nil
		}
		g.mu.Unlock()
		s.logf("GitHub : compte %s connecté", u.Login)
		s.broadcast("github")
		return
	}
}

func (s *Server) handleGitHubCancel(w http.ResponseWriter, r *http.Request) {
	g := &s.gh
	g.mu.Lock()
	if l := g.login; l != nil {
		if l.cancel != nil {
			l.cancel()
		}
		g.login = nil
	}
	g.mu.Unlock()
	writeJSON(w, 200, g.info())
}

func (s *Server) handleGitHubLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.gh.cfg.Store.Delete(); err != nil {
		apiError(w, 500, "%s", scrubPaths(err.Error()))
		return
	}
	s.broadcast("github")
	writeJSON(w, 200, s.gh.info())
}

// handlePublishGitHub : publication en un geste avec le compte connecté. Le dépôt
// <compte>/<repo> est créé (public) s'il n'existe pas, réglé dans topo.yaml, puis le site
// est publié sur gh-pages et GitHub Pages activé.
func (s *scope) handlePublishGitHub(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo string `json:"repo"`
		PDF  bool   `json:"pdf"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	req.Repo = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(req.Repo), ".git"))
	if !github.ValidRepoName(req.Repo) {
		apiError(w, 400, "nom de dépôt invalide : lettres, chiffres, . _ - seulement")
		return
	}
	acct := s.gh.account()
	if acct == nil {
		apiError(w, 400, "connectez d'abord votre compte GitHub")
		return
	}
	if !gitAvailable() {
		apiError(w, 400, "git est introuvable : installez-le pour publier")
		return
	}
	if req.PDF && !typstAvailable() {
		apiError(w, 400, "typst est introuvable : nécessaire pour joindre le PDF (ou décochez « Joindre le PDF »)")
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	if j := s.pub.get(s.v.key); j != nil && j.State == "running" {
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c := s.gh.cfg.Client
	repo, err := c.GetRepo(ctx, acct.Token, acct.Login, req.Repo)
	switch {
	case errors.Is(err, github.ErrNotFound):
		desc := "Site du topo"
		if t.Title != "" {
			desc += " « " + t.Title + " »"
		}
		repo, err = c.CreateRepo(ctx, acct.Token, req.Repo, desc+" (publié par topo)", false)
		if err != nil {
			apiError(w, 502, "création du dépôt : %v", err)
			return
		}
		s.logf("GitHub : dépôt %s créé", repo.FullName)
	case err != nil:
		apiError(w, 502, "%v", err)
		return
	case !repo.Permissions.Push:
		apiError(w, 403, "le compte %s ne peut pas écrire dans %s", acct.Login, repo.FullName)
		return
	case repo.Private:
		apiError(w, 400, "le dépôt %s est privé : GitHub Pages demande un dépôt public (ou un compte payant) ; choisissez un autre nom", repo.FullName)
		return
	}
	cfg := model.Publish{Git: s.gh.cfg.remote(repo.Owner.Login, repo.Name), PDF: req.PDF}
	if t.Publish != nil && t.Publish.Git == cfg.Git {
		cfg.Branch = t.Publish.Branch
	}
	unlock := s.topoLock()
	mt, err := model.SaveTopoPublish(s.dir, &cfg, 0)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	s.startPublish(w, cfg, mt)
}
