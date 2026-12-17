package editor

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"html"
	"net"
	"net/http"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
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

// ghOAuth : connexion OAuth en cours.
type ghOAuth struct {
	state, verifier, clientID, redirect, base string
	until                                     time.Time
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
func oauthOf(f forge.Forge, r *http.Request) (forge.OAuthLogin, string, string, bool) {
	o, ok := f.(forge.OAuthLogin)
	if !ok || o.OAuthClientID() == "" {
		return nil, "", "", false
	}
	red := oauthRedirect(r)
	return o, o.OAuthClientID(), red, red != ""
}

func (s *Server) handleOAuthStart(w http.ResponseWriter, r *http.Request) {
	f, base, _, ok := s.forgeOf(w, r, false)
	if !ok {
		return
	}
	o, clientID, redirect, ok := oauthOf(f, r)
	if !ok {
		apiError(w, 400, "%s : connexion directe indisponible ici, utilisez un jeton", f.Name())
		return
	}
	verifier, challenge, err := forge.PKCE()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	st := &ghOAuth{state: base64.RawURLEncoding.EncodeToString(b[:]), verifier: verifier, clientID: clientID,
		redirect: redirect, base: base, until: time.Now().Add(10 * time.Minute)}
	s.gh.mu.Lock()
	s.gh.oauth = st
	s.gh.mu.Unlock()
	writeJSON(w, 200, map[string]any{"url": o.AuthorizeURL(clientID, redirect, st.state, challenge)})
}

func (s *Server) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	page := func(code int, title, msg string) {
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
	valid := st != nil && time.Now().Before(st.until) && q.Get("state") != "" &&
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.state)) == 1
	if valid {
		s.gh.oauth = nil // une seule fois
	}
	s.gh.mu.Unlock()
	if !valid {
		page(400, "Lien expiré", "Cette connexion n'est plus valable. Revenez à croquis et cliquez à nouveau sur « Se connecter ».")
		return
	}
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		page(400, "Connexion annulée", "L'autorisation n'a pas été donnée. Revenez à croquis pour réessayer.")
		return
	}
	f := forge.NewForgejo(st.base, s.gh.cfg.HTTP)
	o := f.(forge.OAuthLogin)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, err := o.ExchangeCode(ctx, st.clientID, q.Get("code"), st.redirect, st.verifier)
	if err != nil {
		page(502, "Connexion impossible", err.Error())
		return
	}
	u, err := f.User(ctx, tok.Access)
	if err != nil {
		page(502, "Connexion impossible", err.Error())
		return
	}
	a := github.Account{Forge: forge.KindForgejo, URL: st.base, Login: u.Login, Name: u.Name, Token: tok.Access,
		Refresh: tok.Refresh, ClientID: st.clientID}
	if !tok.Expires.IsZero() {
		a.Expires = tok.Expires.Unix()
	}
	if err := s.gh.cfg.Store.Save(a); err != nil {
		page(500, "Connexion impossible", "enregistrement du compte : "+scrubPaths(err.Error()))
		return
	}
	s.gh.mu.Lock()
	if l := s.gh.login; l != nil && l.cancel != nil {
		l.cancel()
	}
	s.gh.login = nil
	s.gh.mu.Unlock()
	s.logf("%s : compte %s connecté", f.Name(), u.Login)
	s.broadcast("github")
	page(200, "Connecté à "+f.Name(), "Compte "+u.Login+" connecté. Vous pouvez fermer cet onglet et revenir à croquis.")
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
