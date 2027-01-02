package editor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"html"
	"net"
	"net/http"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/i18n"
)

// Connexion OAuth à Codeberg (Forgejo), sans jeton à coller (voir internal/forge/oauth.go) :
//
//	POST /api/forge/oauth/start {url} -> {url}   (page « Autoriser topo » de l'hébergeur)
//	GET  /oauth/callback?code&state   -> page « Connecté »  (retour de l'hébergeur)
//
// Le retour arrive dans le navigateur du système (application de bureau : sans le cookie de
// l'éditeur) : il est exempté du jeton d'accès et n'est accepté qu'avec le state tiré au
// départ (une seule fois, 10 minutes). L'éditeur doit écouter sur 127.0.0.1 : c'est l'adresse
// de retour enregistrée sur l'hébergeur (port quelconque).
//
// Application Android (AppReturn) : l'hébergeur, GitHub compris, renvoie à une page du site de croquis
// (vitrine/connexion), qui rouvre l'application ; MainActivity passe alors l'adresse de retour à /oauth/callback. Une
// page https, car les hébergeurs n'acceptent pas tous l'adresse propre à une application, et le port de l'éditeur
// change à chaque lancement. Android peut avoir fermé l'application entre-temps : voir pendingLogin (github_api.go).

// ghOAuth : connexion OAuth en cours.
type ghOAuth struct {
	State, Verifier, ClientID, Redirect, Base string // Base : adresse de l'instance (Forgejo)
	GitHub                                    bool
	Until                                     time.Time
}

// oauthCallbackPath : adresse de retour (enregistrée sur l'hébergeur avec http://127.0.0.1).
const oauthCallbackPath = "/oauth/callback"

// oauthRedirect : adresse de retour pour cette requête (vide : l'éditeur n'écoute pas sur
// 127.0.0.1, la connexion OAuth n'est pas possible).
func oauthRedirect(r *http.Request) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || port == "" {
		return ""
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return ""
	}
	return "http://127.0.0.1:" + port + oauthCallbackPath
}

// oauthOf : la forge sait se connecter par OAuth ici (identifiant client, adresse de retour).
func (s *Server) oauthOf(f forge.Forge, r *http.Request) (forge.OAuthLogin, string, string, bool) {
	o, ok := f.(forge.OAuthLogin)
	if !ok || o.OAuthClientID() == "" {
		return nil, "", "", false
	}
	red := s.gh.cfg.AppReturn
	if red == "" {
		red = oauthRedirect(r)
	}
	return o, o.OAuthClientID(), red, red != ""
}

func (s *Server) handleOAuthStart(w http.ResponseWriter, r *http.Request) {
	f, base, _, ok := s.forgeOf(w, r, false)
	if !ok {
		return
	}
	o, clientID, redirect, ok := s.oauthOf(f, r)
	if !ok {
		apiError(w, 400, "%s : connexion directe indisponible ici, utilisez un jeton", f.Name())
		return
	}
	u, err := s.startOAuth(&ghOAuth{ClientID: clientID, Redirect: redirect, Base: base}, o.AuthorizeURL, f.Name())
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"url": u})
}

// startOAuth commence la connexion st et rend la page « Autoriser » de l'hébergeur (name : vide pour GitHub).
func (s *Server) startOAuth(st *ghOAuth, authorize func(clientID, redirect, state, challenge string) string, name string) (string, error) {
	verifier, challenge, err := forge.PKCE()
	if err != nil {
		return "", err
	}
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	st.State, st.Verifier, st.Until = base64.RawURLEncoding.EncodeToString(b[:]), verifier, time.Now().Add(10*time.Minute)
	u := authorize(st.ClientID, st.Redirect, st.State, challenge)
	g := &s.gh
	g.mu.Lock()
	defer g.mu.Unlock()
	g.oauth = st
	g.stopOAuth()
	if g.cfg.AppReturn != "" {
		if l := g.login; l != nil && l.cancel != nil {
			l.cancel()
		}
		g.login = &ghLogin{URI: u, Expires: st.Until, State: "pending", Web: true, Forge: name}
		g.keep(pendingLogin{OAuth: st, URI: u, Forge: name, Expires: st.Until})
	} else if l := g.login; l != nil && l.State == "error" {
		g.login = nil // échec d'un essai précédent
	}
	return u, nil
}

func (s *Server) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	page := func(code int, title, msg string) {
		if r.Header.Get("Accept") == "text/plain" { // application Android : le titre, en bref message
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(code)
			_, _ = w.Write([]byte(title))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`<!doctype html><html lang="fr"><meta charset="utf-8"><title>Topo</title>` +
			`<body style="font:1.1rem/1.5 system-ui,sans-serif;max-width:34rem;margin:15vh auto;padding:0 1rem">` +
			`<h1 style="font-size:1.6rem">` + html.EscapeString(title) + `</h1><p>` + html.EscapeString(msg) + `</p></body></html>`))
	}
	q := r.URL.Query()
	s.gh.mu.Lock()
	st := s.gh.oauth
	valid := st != nil && time.Now().Before(st.Until) && q.Get("state") != "" &&
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.State)) == 1
	if valid {
		s.gh.oauth = nil // une seule fois
		s.gh.forget()
	}
	s.gh.mu.Unlock()
	if !valid {
		page(400, "Lien expiré", "Cette connexion n'est plus valable. Revenez à croquis et cliquez à nouveau sur « Se connecter ».")
		return
	}
	// l'application n'a pas d'onglet où lire l'échec : l'éditeur le dit
	failed := func(msg string) {
		if s.gh.cfg.AppReturn == "" {
			return
		}
		s.gh.mu.Lock()
		s.gh.login = &ghLogin{State: "error", Error: msg}
		s.gh.mu.Unlock()
		s.broadcast("github")
	}
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		failed(i18n.T(i18n.WriterLang(w), "l'autorisation n'a pas été donnée"))
		page(400, "Connexion annulée", "L'autorisation n'a pas été donnée. Revenez à croquis pour réessayer.")
		return
	}
	f := forge.NewForgejo(st.Base, s.gh.cfg.HTTP)
	if st.GitHub {
		f = forge.NewGitHub(s.gh.cfg.Client)
	}
	var tok forge.OAuthToken
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	login, err := s.finishOAuth(ctx, st, f, q.Get("code"), &tok)
	if err != nil && noNetwork(err) {
		s.retryOAuth(st, f, q.Get("code"), tok, err)
		page(202, "Presque fini", "Revenez à croquis : la connexion à "+f.Name()+" s'y termine toute seule, dès que le réseau répond.")
		return
	}
	if err != nil {
		failed(err.Error())
		page(502, "Connexion impossible", err.Error())
		return
	}
	page(200, "Connecté à "+f.Name(), "Compte "+login+" connecté. Vous pouvez fermer cet onglet et revenir à croquis.")
}

// finishOAuth échange le code contre un jeton, lit le compte et le range. tok garde le jeton d'un essai à l'autre : le
// code ne sert qu'une fois.
func (s *Server) finishOAuth(ctx context.Context, st *ghOAuth, f forge.Forge, code string, tok *forge.OAuthToken) (string, error) {
	if tok.Access == "" {
		var t forge.OAuthToken
		var err error
		if st.GitHub {
			t.Access, err = s.gh.cfg.Client.ExchangeCode(ctx, st.ClientID, s.gh.cfg.Secret, code, st.Redirect, st.Verifier)
		} else {
			t, err = f.(forge.OAuthLogin).ExchangeCode(ctx, st.ClientID, code, st.Redirect, st.Verifier)
		}
		if err != nil {
			return "", err
		}
		*tok = t
	}
	u, err := f.User(ctx, tok.Access)
	if err != nil {
		return "", err
	}
	a := github.Account{Forge: forge.KindForgejo, URL: st.Base, Login: u.Login, Name: u.Name, Token: tok.Access,
		Refresh: tok.Refresh, ClientID: st.ClientID}
	if !tok.Expires.IsZero() {
		a.Expires = tok.Expires.Unix()
	}
	if st.GitHub {
		a = github.Account{Login: u.Login, Name: u.Name, Token: tok.Access}
	}
	s.gh.mu.Lock()
	if err = ctx.Err(); err == nil { // sinon, remplacée entre-temps par une autre connexion
		if err = s.gh.cfg.Store.Save(a); err != nil {
			err = errors.New("enregistrement du compte : " + scrubPaths(err.Error()))
		}
	}
	if err == nil {
		if l := s.gh.login; l != nil && l.cancel != nil {
			l.cancel()
		}
		s.gh.login = nil
	}
	s.gh.mu.Unlock()
	if err != nil {
		return "", err
	}
	s.logf("%s : compte %s connecté", f.Name(), u.Login)
	s.accountConnected()
	return u.Login, nil
}

// oauthRetry : délai entre deux essais après une coupure (variable : tests).
var oauthRetry = 2 * time.Second

// retryOAuth termine en arrière-plan une connexion autorisée mais coupée du réseau. L'hébergeur renvoie ici depuis le
// navigateur, donc quand croquis est en arrière-plan : Android peut alors lui refuser le réseau jusqu'à son retour.
func (s *Server) retryOAuth(st *ghOAuth, f forge.Forge, code string, tok forge.OAuthToken, last error) {
	s.logf("%s : réseau coupé pendant la connexion, nouvel essai : %v", f.Name(), last)
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	ctx, cancel := context.WithDeadline(bg, st.Until)
	s.gh.mu.Lock()
	s.gh.stopOAuth()
	s.gh.oauthStop = cancel
	s.gh.mu.Unlock()
	every := oauthRetry
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.recoverTask("retryOAuth")
		defer cancel()
		for last != nil && noNetwork(last) {
			select {
			case <-ctx.Done():
			case <-time.After(every):
				if _, err := s.finishOAuth(ctx, st, f, code, &tok); err == nil {
					return
				} else if ctx.Err() == nil {
					last = err
				}
			}
			if ctx.Err() != nil {
				break
			}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return // remplacée par une autre connexion, ou arrêt de l'éditeur
		}
		s.gh.mu.Lock()
		s.gh.login = &ghLogin{State: "error", Error: last.Error()}
		s.gh.mu.Unlock()
		s.broadcast("github")
	}()
}

// stopOAuth abandonne ces essais (verrou mu tenu) : une autre connexion, ou une déconnexion, les remplace.
func (g *ghState) stopOAuth() {
	if g.oauthStop != nil {
		g.oauthStop()
		g.oauthStop = nil
	}
}

// refreshed : le compte, son jeton OAuth renouvelé s'il expire dans moins de 2 minutes
// (jeton de renouvellement) ; tel quel sinon, ou si le renouvellement échoue (le prochain
// appel dira alors de se reconnecter).
func (g *ghState) refreshed(a *github.Account) *github.Account {
	if a == nil || a.Refresh == "" || a.Expires == 0 || time.Until(time.Unix(a.Expires, 0)) > 2*time.Minute {
		return a
	}
	o, ok := g.forge(a).(forge.OAuthLogin)
	if !ok {
		return a
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tok, err := o.RefreshToken(ctx, a.ClientID, a.Refresh)
	g.refreshErr = err
	if err != nil {
		return a
	}
	n := *a
	n.Token, n.Expires = tok.Access, 0
	if tok.Refresh != "" {
		n.Refresh = tok.Refresh
	}
	if !tok.Expires.IsZero() {
		n.Expires = tok.Expires.Unix()
	}
	if g.cfg.Store.Save(n) != nil {
		return a
	}
	return &n
}
