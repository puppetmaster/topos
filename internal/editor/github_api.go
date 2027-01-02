package editor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/model"
)

// Compte GitHub de l'éditeur (application de bureau, croquis serve) : connexion par code,
// sans clé SSH ni jeton à copier. L'utilisateur reçoit un code de 8 caractères, le saisit
// sur github.com/login/device et valide ; l'éditeur attend la validation en arrière-plan
// puis range le compte sur la machine (internal/github, Store). Le jeton n'est jamais
// renvoyé au navigateur. Ensuite, « Publier sur GitHub » crée au besoin le dépôt du site,
// le règle dans topo.yaml, publie et active GitHub Pages.
//
//	GET  /api/github                 -> {available, account: {login,name}|null, login: {user_code,verification_uri,expires,state,error}|null}
//	POST /api/github/login {code}    -> idem (connexion commencée : login.state = pending)
//
// Application Android (AppReturn) : au lieu du code, la page « Authorize » de GitHub rouvre l'application, connectée
// (login.web, login.verification_uri ; voir oauth_api.go) ; {code: true} demande quand même un code. La connexion
// commencée est gardée sur le disque : Android peut fermer l'application pendant qu'on est dans le navigateur.
//
//	POST /api/github/login/cancel {} -> idem
//	POST /api/github/logout {}       -> idem (compte oublié sur cette machine)
//	POST /api/publish/github {repo, pdf} -> 202 {job}   (et /api/t/{topo}/publish/github)

// GitHubClientID : identifiant (public) de l'application OAuth de topo sur GitHub, fixé à
// la construction (-ldflags "-X …/internal/editor.GitHubClientID=…") ; la variable
// TOPO_GITHUB_CLIENT_ID le remplace. Vide : connexion GitHub indisponible.
var GitHubClientID = "Ov23liFKm6BKKq43fb1N"

// GitHubClientSecret : secret de cette application, exigé par GitHub pour le retour dans l'application Android ; mis à
// la construction de l'APK (-ldflags, secret CROQUIS_GITHUB_CLIENT_SECRET du dépôt). Il est lisible dans l'APK, comme
// dans toute application installée : il n'ouvre aucun compte, et PKCE lie chaque code à l'appareil qui l'a demandé.
// Vide : connexion par code.
var GitHubClientSecret = ""

// GitHubOptions : application OAuth de GitHub, compte rangé, clients des hébergeurs.
// (Le compte peut être celui d'une autre forge : Forgejo, Gitea, Codeberg, voir internal/forge.)
type GitHubOptions struct {
	ClientID string
	Store    *github.Store
	Client   *github.Client
	// HTTP : client des autres forges (nil : par défaut ; les tests y mettent le leur).
	HTTP *http.Client
	// AllowHTTP : accepter une forge en http (tests seulement : le jeton passerait en clair).
	AllowHTTP bool
	// Remote : adresse git d'un dépôt (défaut : celle de la forge du compte) ; les tests
	// y mettent un dépôt nu local.
	Remote func(owner, name string) string
	// Secret, AppReturn : connexion par la page « Authorize », qui revient à AppReturn (page https qui rouvre
	// l'application, vitrine/connexion) ; vides : connexion par code. AppReturn vaut aussi pour les autres forges.
	Secret, AppReturn string
}

// web : la page « Authorize » de GitHub sait rouvrir l'application.
func (o *GitHubOptions) web() bool { return o.Secret != "" && o.AppReturn != "" }

// forge : l'hébergeur du compte a (nil : GitHub).
func (g *ghState) forge(a *github.Account) forge.Forge {
	if g.cfg == nil {
		return forge.NewGitHub(nil)
	}
	return forge.For(a, g.cfg.Client, g.cfg.HTTP)
}

// remote : adresse git d'un dépôt de la forge f.
func (g *ghState) remote(f forge.Forge, owner, name string) string {
	if g.cfg != nil && g.cfg.Remote != nil {
		return g.cfg.Remote(owner, name)
	}
	return f.Remote(owner, name)
}

// repoOf : compte et dépôt d'une adresse qui désigne un dépôt de la forge du compte
// connecté (ok faux pour un autre hébergeur : la publication garde alors l'accès de git).
func (g *ghState) repoOf(remote string) (owner, name string, ok bool) {
	if g.cfg == nil {
		return "", "", false
	}
	f := g.forge(g.account())
	if g.cfg.Remote == nil {
		return f.RepoOf(remote)
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimRight(remote, "/"), ".git"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	owner, name = parts[len(parts)-2], parts[len(parts)-1]
	return owner, name, forge.ValidRepoName(owner) && forge.ValidRepoName(name) && g.cfg.Remote(owner, name) == remote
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
	o := &GitHubOptions{ClientID: id, Store: st, Client: github.New(), Secret: GitHubClientSecret, AppReturn: os.Getenv("CROQUIS_APP_RETURN")}
	if v := os.Getenv("TOPO_GITHUB_CLIENT_SECRET"); v != "" {
		o.Secret = v
	}
	return o
}

// ghLogin : connexion en cours (code affiché, attente de la validation).
type ghLogin struct {
	UserCode string    `json:"user_code"`
	URI      string    `json:"verification_uri"`
	Expires  time.Time `json:"expires"`
	State    string    `json:"state"` // pending | error
	Error    string    `json:"error,omitempty"`
	Web      bool      `json:"web,omitempty"`   // page « Authorize » ouverte (URI), pas de code à recopier
	Forge    string    `json:"forge,omitempty"` // hébergeur, si ce n'est pas GitHub
	cancel   context.CancelFunc
}

type ghState struct {
	cfg   *GitHubOptions // nil : indisponible
	mu    sync.Mutex
	login *ghLogin
	data  *dataJob  // envoi des données (github_data.go)
	pull  pullState // récupération automatique (autopull.go)
	// smu : une opération sur le dépôt distant à la fois (envoi, résolution de conflit,
	// récupération automatique, qui passe son tour s'il est pris)
	smu   sync.Mutex
	oauth *ghOAuth // connexion OAuth en cours (oauth_api.go)
	// oauthStop arrête les essais d'une connexion OAuth autorisée mais coupée du réseau (nil : aucune)
	oauthStop context.CancelFunc
	rmu       sync.Mutex // un renouvellement de jeton OAuth à la fois
	// refreshErr : échec du dernier renouvellement (verrou rmu) : coupure passagère, ou compte à reconnecter (dead)
	refreshErr error
	// pullFails : coupures passagères à la suite, pour espacer les essais (verrou smu, autopull.go)
	pullFails int
}

// account : compte connecté, nil sinon (ou fichier illisible).
func (g *ghState) account() *github.Account {
	if g.cfg == nil {
		return nil
	}
	g.rmu.Lock()
	defer g.rmu.Unlock()
	a, err := g.cfg.Store.Load()
	if err != nil {
		return nil
	}
	return g.refreshed(a)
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
		f := g.forge(a)
		m["account"] = map[string]any{"login": a.Login, "name": a.Name, "forge": f.Name(), "kind": f.Kind(), "url": a.URL, "pages": f.PagesBranch() != ""}
	}
	g.mu.Lock()
	if l := g.login; l != nil {
		c := *l
		if c.Web && c.State == "pending" && time.Now().After(c.Expires) {
			c.State, c.Error = "error", github.ErrExpired.Error()
		}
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
	var req struct {
		Code bool `json:"code"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
	web := g.cfg.web() && !req.Code
	g.mu.Lock()
	if l := g.login; l != nil && l.State == "pending" && l.Web == web && l.Forge == "" && time.Now().Before(l.Expires) {
		g.mu.Unlock()
		writeJSON(w, 200, g.info()) // déjà commencée : même code
		return
	}
	g.mu.Unlock()
	if web {
		if _, err := s.startOAuth(&ghOAuth{GitHub: true, ClientID: g.cfg.ClientID, Redirect: g.cfg.AppReturn}, g.cfg.Client.AuthorizeURL, ""); err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		writeJSON(w, 200, g.info())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	d, err := g.cfg.Client.StartDevice(ctx, g.cfg.ClientID)
	cancel()
	if err != nil {
		apiError(w, 502, "%v", err)
		return
	}
	exp := time.Now().Add(time.Duration(d.ExpiresIn) * time.Second)
	if d.ExpiresIn <= 0 {
		exp = time.Now().Add(15 * time.Minute)
	}
	s.followDevice(d, exp)
	writeJSON(w, 200, g.info())
}

// followDevice attend en arrière-plan la validation du code d, jusqu'à exp.
func (s *Server) followDevice(d github.DeviceCode, exp time.Time) {
	g := &s.gh
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	pctx, pcancel := context.WithDeadline(bg, exp)
	l := &ghLogin{UserCode: d.UserCode, URI: d.VerificationURI, Expires: exp, State: "pending", cancel: pcancel}
	g.mu.Lock()
	if old := g.login; old != nil && old.cancel != nil {
		old.cancel()
	}
	g.login, g.oauth = l, nil
	g.stopOAuth()
	g.keep(pendingLogin{Device: &d, Expires: exp})
	g.mu.Unlock()
	s.wg.Add(1)
	go func() { defer s.wg.Done(); defer s.recoverTask("waitGitHub"); s.waitGitHub(pctx, l, d) }()
}

// pendingLogin : connexion commencée, gardée sur le disque par l'application Android (AppReturn).
type pendingLogin struct {
	Device  *github.DeviceCode `json:"device,omitempty"`
	OAuth   *ghOAuth           `json:"oauth,omitempty"`
	URI     string             `json:"uri,omitempty"`
	Forge   string             `json:"forge,omitempty"`
	Expires time.Time          `json:"expires"`
}

// keep garde la connexion commencée, forget l'oublie (verrou mu tenu).
func (g *ghState) keep(p pendingLogin) {
	if g.cfg.AppReturn != "" {
		_ = g.cfg.Store.SavePending(p) // au pire, à refaire si l'application est fermée entre-temps
	}
}

func (g *ghState) forget() {
	if g.cfg.AppReturn != "" {
		g.cfg.Store.DeletePending()
	}
}

// resumeLogin reprend la connexion commencée avant la fermeture de l'application (Serve).
func (s *Server) resumeLogin() {
	g := &s.gh
	if g.cfg == nil || g.cfg.AppReturn == "" {
		return
	}
	var p pendingLogin
	if !g.cfg.Store.LoadPending(&p) {
		return
	}
	if a, _ := g.cfg.Store.Load(); a != nil || !time.Now().Before(p.Expires) || (p.Device == nil) == (p.OAuth == nil) {
		g.cfg.Store.DeletePending()
		return
	}
	s.logf("reprise de la connexion commencée avant la fermeture de l'application")
	if p.Device != nil {
		s.followDevice(*p.Device, p.Expires)
		return
	}
	g.mu.Lock()
	g.oauth = p.OAuth
	g.login = &ghLogin{URI: p.URI, Expires: p.Expires, State: "pending", Web: true, Forge: p.Forge}
	g.mu.Unlock()
}

// noNetwork : la requête n'a pas abouti (pas de réseau, nom non résolu, délai dépassé), sans réponse de l'hébergeur.
func noNetwork(err error) bool {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return false
	}
	var ne net.Error // certificat ou redirection refusés : pas une coupure, réessayer n'y changerait rien
	return errors.As(ue.Err, &ne) || errors.Is(ue.Err, io.EOF) || errors.Is(ue.Err, io.ErrUnexpectedEOF)
}

// waitGitHub attend la validation du code (au rythme demandé par GitHub), puis range le compte. Une coupure du réseau
// ne l'arrête pas : Android peut le retirer à l'application pendant que l'utilisateur valide le code dans son
// navigateur ; l'essai suivant reprend, jusqu'à l'expiration du code.
func (s *Server) waitGitHub(ctx context.Context, l *ghLogin, d github.DeviceCode) {
	g := &s.gh
	defer l.cancel()
	fail := func(msg string) {
		g.mu.Lock()
		if g.login == l {
			l.State, l.Error = "error", msg
			g.forget()
		}
		g.mu.Unlock()
		s.broadcast("github")
	}
	every := time.Duration(d.Interval) * time.Second
	tok := ""         // gardé si la lecture du compte est coupée : GitHub ne le donne qu'une fois
	var offline error // dernière coupure, dite à l'expiration si le réseau n'est pas revenu
	cut := func(err error) {
		if offline == nil {
			s.logf("GitHub : réseau coupé pendant la connexion, nouvel essai : %v", err)
		}
		offline = err
	}
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				if offline != nil {
					fail(offline.Error())
				} else {
					fail(github.ErrExpired.Error())
				}
			}
			return
		case <-time.After(every):
		}
		var err error
		if tok == "" {
			tok, err = g.cfg.Client.PollDevice(ctx, g.cfg.ClientID, d.DeviceCode)
		}
		if err != nil && noNetwork(err) {
			if ctx.Err() == nil {
				cut(err)
			}
			continue // contexte terminé : traité en tête de boucle
		}
		offline = nil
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
		if err != nil && noNetwork(err) {
			if ctx.Err() == nil {
				cut(err)
			}
			continue
		}
		if err != nil {
			fail(err.Error())
			return
		}
		// compte enregistré et connexion en cours effacée sous le même verrou : info (qui lit le compte
		// puis la connexion) ne voit jamais les deux à la fois
		g.mu.Lock()
		err = g.cfg.Store.Save(github.Account{Login: u.Login, Name: u.Name, Token: tok})
		if err == nil && g.login == l {
			g.login = nil
			g.forget()
		}
		g.mu.Unlock()
		if err != nil {
			fail("enregistrement du compte : " + scrubPaths(err.Error()))
			return
		}
		s.logf("GitHub : compte %s connecté", u.Login)
		s.accountConnected()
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
		g.login, g.oauth = nil, nil
		g.stopOAuth()
		g.forget()
	}
	g.mu.Unlock()
	writeJSON(w, 200, g.info())
}

func (s *Server) handleGitHubLogout(w http.ResponseWriter, r *http.Request) {
	s.gh.mu.Lock()
	s.gh.stopOAuth()
	s.gh.forget()
	s.gh.mu.Unlock()
	if err := s.gh.cfg.Store.Delete(); err != nil {
		apiError(w, 500, "%v", err)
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
	acct := s.gh.account()
	if acct == nil {
		apiError(w, 400, "connectez d'abord votre compte")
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
	if j := s.pub.get(s.v.key); j != nil && j.State == jobRunning {
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	desc := "Site du topo"
	if t.Title != "" {
		desc += " « " + t.Title + " »"
	}
	repo, _, err := s.ensureRepo(ctx, acct, req.Repo, desc+" (publié par croquis)", false)
	switch {
	case err != nil:
		apiError(w, 400, "%v", err)
		return
	case repo.Private:
		apiError(w, 400, "le dépôt %s est privé : GitHub Pages demande un dépôt public (ou un compte payant) ; choisissez un autre nom", repo.FullName())
		return
	}
	cfg := model.Publish{Git: s.gh.remote(s.gh.forge(acct), repo.Owner, repo.Name), PDF: req.PDF}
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

// Connexion par jeton (Forgejo, Gitea, Codeberg : pas de connexion par code) :
//
//	POST /api/forge/probe {url}        -> {name, url, token_url, token_help, pages}   (instance reconnue)
//	POST /api/forge/token {url, token} -> idem GET /api/github (compte rangé, jeton jamais renvoyé)

func (s *Server) forgeOf(w http.ResponseWriter, r *http.Request, withToken bool) (forge.Forge, string, string, bool) {
	var req struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return nil, "", "", false
	}
	base, err := forge.NormalizeURL(req.URL)
	if err != nil {
		apiError(w, 400, "%v", err)
		return nil, "", "", false
	}
	if u, _ := url.Parse(base); u != nil && strings.EqualFold(u.Hostname(), "github.com") {
		apiError(w, 400, "pour GitHub, utilisez « Se connecter à GitHub »")
		return nil, "", "", false
	}
	if !strings.HasPrefix(base, "https://") && !s.gh.cfg.AllowHTTP {
		apiError(w, 400, "l'adresse de l'hébergeur doit commencer par https://")
		return nil, "", "", false
	}
	tok := strings.TrimSpace(req.Token)
	if withToken && (tok == "" || len(tok) > 200 || strings.ContainsAny(tok, " \t\r\n")) {
		apiError(w, 400, "jeton invalide : collez le jeton affiché par l'hébergeur")
		return nil, "", "", false
	}
	f := forge.NewForgejo(base, s.gh.cfg.HTTP)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := forge.Check(ctx, f); err != nil {
		apiError(w, 400, "%v", err)
		return nil, "", "", false
	}
	return f, base, tok, true
}

func (s *Server) handleForgeProbe(w http.ResponseWriter, r *http.Request) {
	f, base, _, ok := s.forgeOf(w, r, false)
	if !ok {
		return
	}
	tl := f.(forge.TokenLogin)
	_, _, _, oauth := s.oauthOf(f, r)
	writeJSON(w, 200, map[string]any{"name": f.Name(), "url": base, "token_url": tl.TokenURL(), "token_help": tl.TokenHelp(), "pages": f.PagesBranch() != "", "oauth": oauth})
}

func (s *Server) handleForgeToken(w http.ResponseWriter, r *http.Request) {
	f, base, tok, ok := s.forgeOf(w, r, true)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	u, err := f.User(ctx, tok)
	switch {
	case errors.Is(err, forge.ErrAuth):
		apiError(w, 400, "%s refuse ce jeton : vérifiez qu'il est copié en entier et qu'il a les droits demandés", f.Name())
		return
	case err != nil:
		apiError(w, 502, "%v", err)
		return
	}
	s.gh.mu.Lock() // compte et connexion en cours changent ensemble (voir info)
	s.gh.stopOAuth()
	s.gh.forget()
	if err := s.gh.cfg.Store.Save(github.Account{Forge: forge.KindForgejo, URL: base, Login: u.Login, Name: u.Name, Token: tok}); err != nil {
		s.gh.mu.Unlock()
		apiError(w, 500, "enregistrement du compte : %v", err)
		return
	}
	if l := s.gh.login; l != nil && l.cancel != nil { // connexion GitHub commencée : abandonnée
		l.cancel()
	}
	s.gh.login = nil
	s.gh.mu.Unlock()
	s.logf("%s : compte %s connecté", f.Name(), u.Login)
	s.accountConnected()
	writeJSON(w, 200, s.gh.info())
}
