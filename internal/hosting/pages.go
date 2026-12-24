package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

//go:embed style.css
var styleCSS []byte

// Pages du service (HTML rendu côté serveur, sans JavaScript).
var tpls = template.Must(template.New("").Funcs(funcs(i18n.Default)).Parse(tplText))

// funcs : les fonctions des gabarits dans lang (t traduit un texte du gabarit).
func funcs(lang string) template.FuncMap {
	return template.FuncMap{
		"t":     func(key string, args ...any) string { return i18n.T(lang, key, args...) },
		"label": func(r auth.Role) string { return r.LabelIn(lang) },
		"pubstate": func(s string) string {
			return i18n.T(lang, map[string]string{"queued": i18n.K("en attente"), "running": i18n.K("en cours"), "done": i18n.K("publié"), "error": i18n.K("échec")}[s])
		},
		"mo": func(n int64) string { return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) },
		"kind": func(k string) string {
			return i18n.T(lang, map[string]string{"topo": i18n.K("topo"), "site": i18n.K("site"), "sector": i18n.K("secteur")}[k])
		},
		// lastOwner : la ligne du seul propriétaire de tout l'espace (son retrait serait refusé : ErrLastOwner)
		"lastOwner": func(m auth.Member, owners int) bool {
			return m.Role == auth.Owner && m.ScopeKind == auth.ScopeWorkspace && owners <= 1
		},
		"scope": func(g auth.Grant) string {
			switch g.ScopeKind {
			case auth.ScopeTopo:
				return i18n.T(lang, "topo « %s »", g.ScopeSlug)
			case auth.ScopeSite:
				return i18n.T(lang, "site « %s »", g.ScopeSlug)
			}
			return i18n.T(lang, "tout l'espace")
		},
	}
}

var tplText = `
{{define "layout"}}<!doctype html><html lang="{{.Lang}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} {{t "· Croquis"}}</title>
<link rel="stylesheet" href="{{.Base}}/style.css"></head><body><main>
<header><a class="brand" href="{{.Base}}/" title="{{t "Croquis : vos espaces"}}"><svg class="logo" viewBox="-1.5 -1.5 99 99" width="26" height="26" aria-hidden="true" focusable="false">
<rect width="96" height="96" rx="6" fill="#faf8f5" stroke="#1e293b" stroke-width="4"/><path d="m18 24h36l4 10-3 18 4 16-3 12H18z" fill="#fff" stroke="#1e293b" stroke-width="5" stroke-linejoin="round"/>
<path d="M54 24h20v56H56l3-12-4-16 3-18z" fill="#e2e8f0" stroke="#1e293b" stroke-width="4" stroke-linejoin="round"/><path d="M38 76c-3-14 5-26 2-44" fill="none" stroke="#d95d39" stroke-width="5" stroke-linecap="round"/></svg>Croquis</a>
{{if .User}}<span class="who">{{if .User.ServiceAdmin}}<a href="{{.Base}}/admin">{{t "Administration"}}</a>{{end}}<span class="whoname">{{.User.Name}}</span>
<form method="post" action="{{.Base}}/deconnexion"><button class="link">{{t "Se déconnecter"}}</button></form></span>{{end}}</header>
<h1>{{.Title}}</h1>{{if .Error}}<p class="err" role="alert">{{.Error}}</p>{{end}}{{if .Info}}<p class="info" role="status">{{.Info}}</p>{{end}}
{{template "body" .}}
<footer>{{t "Logiciel libre (AGPL-3.0) ·"}} <a href="` + editor.SourceURL + `">{{t "code source"}}</a></footer></main></body></html>{{end}}

{{define "login"}}<form method="post" action="{{.Base}}/connexion">
<input type="hidden" name="suite" value="{{.Next}}">
<label>{{t "Adresse e-mail"}}<input type="email" name="email" autocomplete="username" required value="{{.Email}}"></label>
<label>{{t "Mot de passe"}}<input type="password" name="password" autocomplete="current-password" required></label>
<button>{{t "Se connecter"}}</button></form>
<p><a href="{{.Base}}/mot-de-passe-oublie">{{t "Mot de passe oublié ?"}}</a></p>
<p class="muted">{{t "Pas de compte ? Les comptes sont créés sur invitation d'un membre d'un espace."}}</p>{{end}}

{{define "searchform"}}<form method="get" action="{{.Base}}/recherche" class="row search" role="search">
<label>{{t "Chercher une voie, un secteur, un site"}}<input type="search" name="q" value="{{.Q}}" maxlength="200" placeholder="{{t "nom, cotation (6a)…"}}"></label>
<button>{{t "Rechercher"}}</button></form>{{end}}

{{define "search"}}{{template "searchform" .}}
{{if .Searched}}{{if .Hits}}<ul class="cards">{{range .Hits}}<li>
<span class="muted">{{.SpaceName}} · {{kind .Kind}}</span>
{{if .URL}}<a href="{{.URL}}"><strong>{{.Title}}</strong></a>{{else}}<strong>{{.Title}}</strong>{{end}}
{{if .Routes}}<span>{{$u := .URL}}{{range $i, $r := .Routes}}{{if $i}} · {{end}}{{if $u}}<a href="{{$u}}#voie-{{$r.Num}}">{{$r.Num}}. {{$r.Name}}</a>{{else}}{{$r.Num}}. {{$r.Name}}{{end}} <span class="muted">{{$r.Grade}}</span>{{end}}</span>{{end}}
</li>{{end}}</ul>{{else}}<p>{{t "Aucun résultat pour « %s »." .Q}}</p>{{end}}{{end}}{{end}}

{{define "admin"}}<h2>{{t "Espaces"}}</h2>
<table class="stack"><thead><tr><th>{{t "Espace"}}</th><th>{{t "Membres"}}</th><th>{{t "Place"}}</th><th>{{t "Publication"}}</th><th>{{t "Quota (Mo)"}}</th></tr></thead><tbody>
{{range .Spaces}}<tr><td data-label="{{t "Espace"}}"><a href="{{.URL}}">{{.Name}}</a><br><span class="muted">{{.Slug}} · <a href="{{.MembersURL}}">{{t "membres"}}</a></span></td>
<td data-label="{{t "Membres"}}">{{.Members}}</td><td data-label="{{t "Place"}}">{{mo .Used}} {{t "Mo"}} <span class="muted">({{.UsedPct}} %)</span></td><td data-label="{{t "Publication"}}">{{if .PubState}}{{pubstate .PubState}}{{else}}—{{end}}</td>
<td data-label="{{t "Quota (Mo)"}}"><form method="post" action="{{$.Base}}/admin/quota" class="inline"><input type="hidden" name="slug" value="{{.Slug}}">
<input name="quota" value="{{.QuotaMo}}" inputmode="numeric" size="6" aria-label="{{t "Quota de %s en Mo" .Name}}"><button class="link">{{t "Changer"}}</button></form></td></tr>{{end}}
</tbody></table>
<h2>{{t "Créer un espace"}}</h2><form method="post" action="{{.Base}}/admin/espace" class="row">
<label>{{t "Nom"}}<input name="name" required maxlength="80"></label>
<label>{{t "Identifiant (adresse)"}}<input name="slug" required pattern="[a-z0-9][a-z0-9-]*" maxlength="63"></label>
<label>{{t "Propriétaire (adresse e-mail)"}}<input type="email" name="owner" required></label>
<label>{{t "Importer depuis un dépôt (facultatif)"}}<input name="repo" type="url" placeholder="https://codeberg.org/compte/mon-topo-donnees.git" pattern="https://.*"></label>
<label>{{t "Jeton du dépôt, s'il est privé"}}<input name="repo_token" type="password" autocomplete="off"></label>
<button>{{t "Créer"}}</button></form>
<p class="muted">{{t "Un compte existant devient propriétaire tout de suite ; sinon il reçoit une invitation. Avec un dépôt (GitHub, Codeberg… en https), l'espace reçoit son topo ou sa bibliothèque ; le jeton ne sert qu'à la copie et n'est jamais gardé."}}</p>
<h2>{{t "Comptes"}}</h2>
<table class="stack"><thead><tr><th>{{t "Compte"}}</th><th>{{t "Espaces"}}</th><th></th></tr></thead><tbody>
{{range .Users}}<tr><td data-label="{{t "Compte"}}">{{.Name}}{{if .ServiceAdmin}} <span class="muted">{{t "(administrateur du service)"}}</span>{{end}}<br><span class="muted">{{.Email}}</span></td>
<td data-label="{{t "Espaces"}}">{{.Spaces}}</td><td>{{if ne .ID $.User.ID}}<form method="post" action="{{$.Base}}/admin/compte" class="inline"><input type="hidden" name="user" value="{{.ID}}">
{{if .Disabled}}<input type="hidden" name="disable" value="0"><button class="link">{{t "Réactiver"}}</button>{{else}}<input type="hidden" name="disable" value="1"><button class="link">{{t "Désactiver"}}</button>{{end}}</form>{{end}}</td></tr>{{end}}
</tbody></table>{{end}}

{{define "home"}}{{template "searchform" .}}
{{if .Spaces}}<section aria-label="{{t "Vos espaces"}}">
<ul class="workspace-grid">{{range .Spaces}}<li class="workspace-card">
<div><span class="workspace-kicker">{{t "Espace"}}</span><h3><a href="{{.URL}}">{{.Name}}</a></h3></div>
<div class="workspace-access"><span class="muted">{{t "Votre accès"}}</span><ul>{{range .Grants}}<li><span class="role">{{label .Role}}</span><span>{{scope .}}</span></li>{{end}}</ul></div>
<div class="workspace-actions"><a class="workspace-open" href="{{.URL}}" aria-label="{{t "Ouvrir l’espace %s" .Name}}">{{t "Ouvrir l’espace"}} <span aria-hidden="true">→</span></a>
{{if .Manage}}<a href="{{.URL}}/_membres">{{t "Gérer les membres"}}</a>{{end}}</div>
</li>{{end}}</ul></section>
{{else}}<section class="workspace-empty" aria-labelledby="spaces-empty-title"><h2 id="spaces-empty-title">{{t "Aucun espace pour le moment"}}</h2>
<p>{{t "Demandez à un membre de vous envoyer une invitation. Une fois acceptée, l’espace apparaîtra ici."}}</p>
{{if .User.ServiceAdmin}}<a class="workspace-open" href="{{.Base}}/admin">{{t "Créer un espace"}} <span aria-hidden="true">→</span></a>{{end}}
</section>{{end}}{{end}}

{{define "invite"}}<p>{{t "Invitation à rejoindre %s comme %s (%s), pour %s." .Inv.WorkspaceName (label .Inv.Grant.Role) (scope .Inv.Grant) .Inv.Email}}</p>
{{if .Exists}}{{if .User}}<form method="post"><input type="hidden" name="t" value="{{.Token}}"><button>{{t "Accepter"}}</button></form>
{{else}}<p>{{t "Un compte existe déjà pour cette adresse :"}} <a href="{{.Base}}/connexion?suite={{.Self}}">{{t "connectez-vous"}}</a> {{t "puis revenez sur ce lien."}}</p>{{end}}
{{else}}<form method="post"><input type="hidden" name="t" value="{{.Token}}">
<label>{{t "Votre nom"}}<input name="name" required maxlength="80" autocomplete="name"></label>
<label>{{t "Mot de passe (10 caractères au moins)"}}<input type="password" name="password" required minlength="10" autocomplete="new-password"></label>
<button>{{t "Créer mon compte"}}</button></form>{{end}}{{end}}

{{define "reset"}}<form method="post"><input type="hidden" name="t" value="{{.Token}}">
<label>{{t "Nouveau mot de passe (10 caractères au moins)"}}<input type="password" name="password" required minlength="10" autocomplete="new-password"></label>
<button>{{t "Enregistrer"}}</button></form>{{end}}

{{define "forgot"}}<form method="post"><label>{{t "Adresse e-mail du compte"}}<input type="email" name="email" required></label>
<button>{{t "Recevoir un lien"}}</button></form>{{end}}

{{define "logout"}}<p>{{t "Vous êtes connecté comme %s." .User.Name}}{{if .User.Email}} ({{.User.Email}}){{end}}</p>
<form method="post" action="{{.Base}}/deconnexion" class="actions"><button>{{t "Se déconnecter"}}</button><a href="{{.Base}}/">{{t "Annuler"}}</a></form>{{end}}

{{define "message"}}<p>{{.Text}}</p>{{if .Back}}<p><a href="{{.Back}}">{{t "Retour"}}</a></p>{{end}}{{end}}

{{define "members"}}<p><a href="{{.Space}}/edit">{{t "← Retour à l'éditeur"}}</a></p>
{{with .Confirm}}<form method="post" action="{{$.Space}}/_membres/retirer" class="confirm" role="alertdialog" aria-labelledby="confirm-q">
<p id="confirm-q"><strong>{{t "Retirer %s de l'espace ?" .Name}}</strong><br><span class="muted">{{t "Son rôle %s (%s) lui est retiré ; son compte reste." (label .Role) (scope .Grant)}}</span></p>
<input type="hidden" name="user" value="{{.ID}}"><input type="hidden" name="kind" value="{{.ScopeKind}}"><input type="hidden" name="slug" value="{{.ScopeSlug}}">
<input type="hidden" name="confirm" value="1"><div class="actions"><button class="danger">{{t "Retirer"}}</button><a href="{{$.Space}}/_membres">{{t "Annuler"}}</a></div></form>{{end}}
<table class="stack"><thead><tr><th>{{t "Membre"}}</th><th>{{t "Rôle"}}</th><th>{{t "Portée"}}</th><th></th></tr></thead><tbody>
{{range .Members}}<tr><td data-label="{{t "Membre"}}">{{.Name}}<br><span class="muted">{{.Email}}</span></td><td data-label="{{t "Rôle"}}">{{label .Role}}</td><td data-label="{{t "Portée"}}">{{scope .Grant}}</td>
<td>{{if and $.Manage (not (lastOwner . $.Owners))}}<form method="post" action="{{$.Space}}/_membres/retirer"><input type="hidden" name="user" value="{{.ID}}">
<input type="hidden" name="kind" value="{{.ScopeKind}}"><input type="hidden" name="slug" value="{{.ScopeSlug}}"><button class="link">{{t "Retirer…"}}</button></form>{{else if $.Manage}}<span class="muted" title="{{t "L'espace doit garder au moins un propriétaire"}}">{{t "seul propriétaire"}}</span>{{end}}</td></tr>{{end}}
</tbody></table>
{{if .Manage}}<h2>{{t "Inviter"}}</h2><form method="post" action="{{.Space}}/_membres/inviter" class="row">
<label>{{t "Adresse e-mail"}}<input type="email" name="email" required></label>
<label>{{t "Rôle"}}<select name="role">{{range .Roles}}<option value="{{.}}"{{if eq (print .) "editor"}} selected{{end}}>{{label .}}</option>{{end}}</select></label>
<label>{{t "Portée"}}<select name="scope"><option value="workspace:">{{t "tout l'espace"}}</option>
{{if .Topos}}<optgroup label="{{t "Un topo"}}">{{range .Topos}}<option value="topo:{{.Slug}}">{{.Title}}</option>{{end}}</optgroup>{{end}}
{{if .Sites}}<optgroup label="{{t "Un site"}}">{{range .Sites}}<option value="site:{{.Slug}}">{{.Title}}</option>{{end}}</optgroup>{{end}}</select></label>
<button>{{t "Inviter"}}</button></form>
<p class="muted">{{t "Un rôle restreint à un topo ou à un site ne peut être qu'éditeur ou lecteur. L'invitation est valable 7 jours."}}</p>{{end}}{{end}}
`

const (
	tplLogin   = "login"
	tplHome    = "home"
	tplInvite  = "invite"
	tplReset   = "reset"
	tplForgot  = "forgot"
	tplMessage = "message"
	tplMembers = "members"
	tplSearch  = "search"
	tplAdmin   = "admin"
	tplLogout  = "logout"
)

// page rend une page du service.
func (h *Host) page(w http.ResponseWriter, r *http.Request, code int, title, body string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	lang := i18n.ReqLang(r)
	data["Title"], data["Base"], data["Lang"] = i18n.T(lang, title), h.origin(""), lang
	// messages : un texte français (clé de traduction) ou une erreur (*i18n.Msg), dans la langue de la page
	for _, k := range []string{"Error", "Info", "Text"} {
		switch v := data[k].(type) {
		case string:
			data[k] = i18n.T(lang, v)
		case error:
			data[k] = i18n.Localize(v, lang)
		}
	}
	if _, ok := data["User"]; !ok {
		if u, err := h.user(r); err == nil {
			data["User"] = u
		}
	}
	t, err := tpls.Clone()
	if err == nil {
		t.Funcs(funcs(lang))
		_, err = t.New("body").Parse(`{{template "` + body + `" .}}`)
	}
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Content-Security-Policy", "default-src 'none'; style-src "+h.origin("")+"; img-src 'self'; form-action 'self' "+h.origin("")+" "+h.base.Scheme+"://*."+h.base.Host+"; frame-ancestors 'none'; base-uri 'none'")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "same-origin") // les envois de formulaire portent alors leur Origin
	hd.Set("X-Frame-Options", "DENY")
	w.WriteHeader(code)
	_ = t.ExecuteTemplate(w, "layout", data)
}

// shownErrors : erreurs écrites pour l'utilisateur (comptes, rôles, espaces), montrées telles quelles.
var shownErrors = []error{auth.ErrBadLogin, auth.ErrNoSession, auth.ErrBadToken, auth.ErrExists, auth.ErrNotFound, auth.ErrBadEmail,
	auth.ErrBadName, auth.ErrLastOwner, auth.ErrBadRole, auth.ErrWrongAccount, auth.ErrWeakPassword, auth.ErrTooManyAttempts,
	pgstore.ErrNoWorkspace, store.ErrExists, store.ErrQuota}

// userError : message d'une erreur pour la page. Les erreurs prévues (shownErrors) sont
// montrées ; les autres (base de données, disque…) sont journalisées avec what, la page ne
// dit que « erreur interne » (rien du schéma ni des chemins du serveur).
func (h *Host) userError(what string, err error) error {
	for _, e := range shownErrors {
		if errors.Is(err, e) {
			return e
		}
	}
	h.cfg.Logf("%s : %v", what, err)
	return errInternal
}

var errInternal = i18n.New("erreur interne : réessayez, ou prévenez l'administrateur du service")

// sameOrigin : une écriture (POST) doit venir de l'origine même de la page.
func (h *Host) sameOrigin(r *http.Request) bool {
	// formulaire : le navigateur peut envoyer « Origin: null » (politique de référent) ;
	// Sec-Fetch-Site dit alors d'où vient l'envoi
	if o := r.Header.Get("Origin"); o != "" && o != "null" {
		return o == h.base.Scheme+"://"+r.Host
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

// setSession pose le cookie de session pour la base et tous ses sous-domaines.
func (h *Host) setSession(w http.ResponseWriter, tok string, maxAge int) {
	// Secure dès que le service est en https (toujours en production) ; http seulement pour un essai local.
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: tok, Path: "/", Domain: h.base.Hostname(), MaxAge: maxAge, //nolint:gosec // G124 : voir ci-dessus
		HttpOnly: true, Secure: h.base.Scheme == "https", SameSite: http.SameSiteLaxMode})
}

// accounts : pages de l'hôte de base.
func (h *Host) accounts(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && !h.sameOrigin(r) {
		http.Error(w, i18n.R(r, "origine non autorisée"), http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/style.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(styleCSS)
	case "/":
		h.home(w, r)
	case "/connexion":
		h.login(w, r)
	case "/recherche":
		h.search(w, r)
	case "/admin", "/admin/espace", "/admin/quota", "/admin/compte":
		h.admin(w, r)
	case "/metrics":
		h.metrics(w, r)
	case "/deconnexion":
		if r.Method == http.MethodGet { // lien « Se déconnecter… » de l'éditeur : la page demande
			u, err := h.user(r)
			if err != nil {
				http.Redirect(w, r, h.origin("")+"/connexion", http.StatusSeeOther)
				return
			}
			h.page(w, r, 200, i18n.K("Se déconnecter"), tplLogout, map[string]any{"User": u})
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, i18n.R(r, "méthode"), http.StatusMethodNotAllowed)
			return
		}
		if c, err := r.Cookie(SessionCookie); err == nil {
			_ = h.auth.Logout(r.Context(), c.Value)
		}
		h.setSession(w, "", -1)
		http.Redirect(w, r, h.origin("")+"/connexion", http.StatusSeeOther)
	case "/invitation":
		h.invitation(w, r)
	case "/compte/mot-de-passe":
		h.reset(w, r)
	case "/mot-de-passe-oublie":
		h.forgot(w, r)
	default:
		if h.sites == nil {
			h.servePublishedPath(w, r) // /<espace>/<topo>/… : sites publiés
			return
		}
		http.NotFound(w, r)
	}
}

func (h *Host) home(w http.ResponseWriter, r *http.Request) {
	u, err := h.user(r)
	if err != nil {
		http.Redirect(w, r, h.origin("")+"/connexion", http.StatusSeeOther)
		return
	}
	ws, err := h.auth.Workspaces(r.Context(), u)
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	type card struct {
		Name, URL string
		Grants    []auth.Grant
		Manage    bool
	}
	var cards []card
	for _, s := range ws {
		cards = append(cards, card{Name: s.Name, URL: h.origin(s.Slug), Grants: s.Grants,
			Manage: auth.Allow(u.ServiceAdmin, s.Grants, auth.Access{Action: auth.Members})})
	}
	h.page(w, r, 200, i18n.K("Vos espaces"), tplHome, map[string]any{"User": u, "Spaces": cards})
}

func (h *Host) login(w http.ResponseWriter, r *http.Request) {
	next := h.safeNext(r.FormValue("suite"))
	if r.Method == http.MethodPost {
		email := r.PostFormValue("email")
		// échecs récents bornés par adresse IP et par compte (fenêtre glissante) : ni mot de
		// passe deviné à la chaîne, ni rafale de calculs argon2id
		ipKey, emailKey := clientIP(r), ""
		if e, err := auth.NormEmail(email); err == nil {
			emailKey = e
		}
		if h.loginIP.Blocked(ipKey) || h.loginEmail.Blocked(emailKey) {
			w.Header().Set("Retry-After", strconv.Itoa(int(loginWindow/time.Second)))
			h.page(w, r, http.StatusTooManyRequests, i18n.K("Connexion"), tplLogin, map[string]any{"Error": auth.ErrTooManyAttempts, "Email": email, "Next": next})
			return
		}
		tok, _, err := h.auth.Login(r.Context(), email, r.PostFormValue("password"))
		if err != nil {
			code := http.StatusUnauthorized
			if errors.Is(err, auth.ErrBadLogin) {
				h.loginIP.Fail(ipKey)
				h.loginEmail.Fail(emailKey)
			} else {
				code = http.StatusInternalServerError
				h.cfg.Logf("connexion : %v", err)
			}
			h.page(w, r, code, i18n.K("Connexion"), tplLogin, map[string]any{"Error": auth.ErrBadLogin, "Email": email, "Next": next})
			return
		}
		h.loginEmail.Reset(emailKey)
		h.setSession(w, tok, int(auth.SessionTTL/time.Second))
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	h.page(w, r, 200, i18n.K("Connexion"), tplLogin, map[string]any{"Next": next})
}

func (h *Host) invitation(w http.ResponseWriter, r *http.Request) {
	tok := r.FormValue("t")
	in, exists, err := h.auth.InvitationInfo(r.Context(), tok)
	if err != nil {
		h.page(w, r, http.StatusNotFound, i18n.K("Invitation"), tplMessage, map[string]any{"Text": auth.ErrBadToken})
		return
	}
	var cur *auth.User
	if u, err := h.user(r); err == nil {
		cur = &u
	}
	data := map[string]any{"Inv": in, "Exists": exists, "Token": tok, "Self": url.QueryEscape(h.origin("") + "/invitation?t=" + tok)}
	if r.Method == http.MethodPost {
		if !h.inviteIP.Hit(clientIP(r)) {
			h.tooMany(w, r, i18n.K("Invitation"), tplInvite, data)
			return
		}
		sess, _, err := h.auth.Accept(r.Context(), tok, cur, r.PostFormValue("name"), r.PostFormValue("password"))
		if err != nil {
			data["Error"] = h.userError("invitation", err)
			h.page(w, r, http.StatusBadRequest, i18n.K("Invitation"), tplInvite, data)
			return
		}
		if sess != "" {
			h.setSession(w, sess, int(auth.SessionTTL/time.Second))
		}
		http.Redirect(w, r, h.origin(in.WorkspaceSlug)+"/edit", http.StatusSeeOther)
		return
	}
	h.page(w, r, 200, i18n.K("Invitation"), tplInvite, data)
}

func (h *Host) reset(w http.ResponseWriter, r *http.Request) {
	tok := r.FormValue("t")
	if r.Method == http.MethodPost {
		if !h.resetIP.Hit(clientIP(r)) {
			h.tooMany(w, r, i18n.K("Mot de passe"), tplReset, map[string]any{"Token": tok})
			return
		}
		sess, _, err := h.auth.ResetPassword(r.Context(), tok, r.PostFormValue("password"))
		if err != nil {
			h.page(w, r, http.StatusBadRequest, i18n.K("Mot de passe"), tplReset, map[string]any{"Error": h.userError("mot de passe", err), "Token": tok})
			return
		}
		h.setSession(w, sess, int(auth.SessionTTL/time.Second))
		http.Redirect(w, r, h.origin("")+"/", http.StatusSeeOther)
		return
	}
	h.page(w, r, 200, i18n.K("Mot de passe"), tplReset, map[string]any{"Token": tok})
}

// forgot : lien de mot de passe envoyé par e-mail (réponse identique que le compte
// existe ou non) ; sans envoi d'e-mails, l'administrateur fournit le lien (croquis-host user reset).
func (h *Host) forgot(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Mailer == nil {
		h.page(w, r, 200, i18n.K("Mot de passe oublié"), tplMessage, map[string]any{
			"Text": i18n.K("Ce service n'envoie pas d'e-mails : demandez un lien de mot de passe à son administrateur."), "Back": h.origin("") + "/connexion"})
		return
	}
	if r.Method == http.MethodPost {
		emailKey := ""
		if e, err := auth.NormEmail(r.PostFormValue("email")); err == nil {
			emailKey = e
		}
		if !h.forgotIP.Hit(clientIP(r)) {
			h.tooMany(w, r, i18n.K("Mot de passe oublié"), tplForgot, map[string]any{})
			return
		}
		// trop de demandes pour ce compte : réponse identique, mais ni lien ni e-mail
		// (pas d'inondation de la boîte, pas d'indice sur l'existence du compte)
		if !h.forgotEmail.Hit(emailKey) {
			h.page(w, r, 200, i18n.K("Mot de passe oublié"), tplMessage, map[string]any{
				"Text": i18n.K("Si un compte existe pour cette adresse, un lien vient d'y être envoyé."), "Back": h.origin("") + "/connexion"})
			return
		}
		if u, err := h.auth.UserByEmail(r.Context(), r.PostFormValue("email")); err == nil {
			if t, err := h.auth.ResetToken(r.Context(), u.ID); err == nil {
				lang := i18n.ReqLang(r)
				h.mail(u.Email, i18n.T(lang, "Votre mot de passe Croquis"), i18n.T(lang, "Bonjour %s,\n\nPour choisir un nouveau mot de passe (lien valable 2 heures) :\n%s\n\nSi vous n'avez rien demandé, ignorez ce message.\n",
					u.Name, h.origin("")+"/compte/mot-de-passe?t="+t))
			}
		}
		h.page(w, r, 200, i18n.K("Mot de passe oublié"), tplMessage, map[string]any{
			"Text": i18n.K("Si un compte existe pour cette adresse, un lien vient d'y être envoyé."), "Back": h.origin("") + "/connexion"})
		return
	}
	h.page(w, r, 200, i18n.K("Mot de passe oublié"), tplForgot, nil)
}

// mail envoie en arrière-plan (l'échec est journalisé, jamais montré : pas d'indice sur les comptes).
func (h *Host) mail(to, subject, body string) {
	go func() {
		defer h.recoverTask("envoi d'e-mail")
		ctx, cancel := context.WithTimeout(h.ctx, 30*time.Second)
		defer cancel()
		if err := h.cfg.Mailer.Send(ctx, to, subject, body); err != nil {
			h.cfg.Logf("e-mail à %s : %v", to, err)
		}
	}()
}

// members : page des membres d'un espace (<espace>.<base>/_membres).
func (h *Host) members(w http.ResponseWriter, r *http.Request) {
	v, _ := viewerOf(r)
	manage := auth.Allow(v.user.ServiceAdmin, v.grants, auth.Access{Action: auth.Members})
	spaceURL := h.origin(v.ws.slug)
	data := map[string]any{"User": v.user, "Space": spaceURL, "Manage": manage, "Roles": auth.Roles}
	if r.Method == http.MethodPost {
		if !h.sameOrigin(r) {
			http.Error(w, i18n.R(r, "origine non autorisée"), http.StatusForbidden)
			return
		}
		if !manage {
			http.Error(w, i18n.R(r, "accès refusé"), http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/_membres/inviter":
			g := auth.Grant{Role: auth.Role(r.PostFormValue("role")), ScopeKind: r.PostFormValue("kind"), ScopeSlug: strings.TrimSpace(r.PostFormValue("slug"))}
			if sc := r.PostFormValue("scope"); sc != "" { // menu « Portée » : « topo:<slug> », « site:<slug> », « workspace: »
				g.ScopeKind, g.ScopeSlug, _ = strings.Cut(sc, ":")
			}
			if g.ScopeKind == auth.ScopeWorkspace {
				g.ScopeSlug = ""
			}
			email := r.PostFormValue("email")
			if !auth.CanGrant(v.user.ServiceAdmin, v.grants, g.Role) {
				data["Error"] = i18n.Errorf("votre rôle ne permet pas d'inviter un %s", g.Role.LabelIn(i18n.ReqLang(r)))
				break
			}
			t, err := h.auth.Invite(r.Context(), v.ws.id, email, g, v.user.ID)
			if err != nil {
				data["Error"] = h.userError("invitation", err)
				break
			}
			link := h.origin("") + "/invitation?t=" + t
			if h.cfg.Mailer != nil {
				lang := i18n.ReqLang(r)
				h.mail(email, i18n.T(lang, "Invitation à l'espace %s", v.ws.name), i18n.T(lang, "Bonjour,\n\n%s vous invite à rejoindre l'espace « %s » sur Croquis comme %s.\n\nPour accepter (lien valable 7 jours) :\n%s\n",
					v.user.Name, v.ws.name, g.Role.LabelIn(lang), link))
				data["Info"] = i18n.Errorf("Invitation envoyée à %s.", email)
			} else {
				data["Info"] = i18n.Errorf("Invitation créée. Transmettez ce lien à %s (valable 7 jours) : %s", email, link)
			}
		case "/_membres/retirer":
			if r.PostFormValue("confirm") != "1" { // premier clic : la page demande confirmation (pas de script ici)
				ms, _ := h.auth.Members(r.Context(), v.ws.id)
				for _, m := range ms {
					if m.ID == r.PostFormValue("user") && m.ScopeKind == r.PostFormValue("kind") && m.ScopeSlug == r.PostFormValue("slug") {
						data["Confirm"] = m
					}
				}
				break
			}
			gs, _ := h.auth.Grants(r.Context(), r.PostFormValue("user"), v.ws.id)
			for _, g := range gs {
				if g.ScopeKind == r.PostFormValue("kind") && g.ScopeSlug == r.PostFormValue("slug") && !auth.CanGrant(v.user.ServiceAdmin, v.grants, g.Role) {
					http.Error(w, i18n.R(r, "accès refusé"), http.StatusForbidden)
					return
				}
			}
			if err := h.auth.Revoke(r.Context(), v.ws.id, r.PostFormValue("user"), r.PostFormValue("kind"), r.PostFormValue("slug"), v.user.ID); err != nil {
				data["Error"] = h.userError("retrait d'un rôle", err)
			} else {
				data["Info"] = i18n.New("Rôle retiré.")
			}
		default:
			http.NotFound(w, r)
			return
		}
	} else if r.URL.Path != "/_membres" {
		http.NotFound(w, r)
		return
	}
	ms, err := h.auth.Members(r.Context(), v.ws.id)
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	data["Members"] = ms
	owners := 0
	for _, m := range ms {
		if m.Role == auth.Owner && m.ScopeKind == auth.ScopeWorkspace {
			owners++
		}
	}
	data["Owners"] = owners
	if manage {
		data["Topos"], data["Sites"] = h.scopeTargets(r.Context(), v.ws.id)
	}
	code := 200
	if data["Error"] != nil {
		code = http.StatusBadRequest
	}
	h.page(w, r, code, i18n.T(i18n.ReqLang(r), "Membres de « %s »", v.ws.name), tplMembers, data)
}

// scopeTarget : un topo ou un site d'un espace, proposé comme portée d'une invitation.
type scopeTarget struct{ Slug, Title string }

// scopeTargets : les topos et les sites d'un espace (index des documents), pour le menu « Portée » des invitations.
func (h *Host) scopeTargets(ctx context.Context, wsID string) (topos, sites []scopeTarget) {
	rows, err := h.cfg.Pool.Query(ctx, `SELECT path, meta FROM documents WHERE workspace_id = $1 AND meta ? 'kind'
		AND (path LIKE 'topos/%/topo.yaml' OR path LIKE 'sites/%/site.yaml') ORDER BY path`, wsID)
	if err != nil {
		h.cfg.Logf("portées d'invitation : %v", err)
		return nil, nil
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var raw []byte
		if rows.Scan(&p, &raw) != nil {
			continue
		}
		parts := strings.Split(p, "/")
		var m pgstore.Meta
		if len(parts) != 3 || json.Unmarshal(raw, &m) != nil {
			continue
		}
		t := scopeTarget{Slug: parts[1], Title: m.Title}
		if t.Title == "" {
			t.Title = t.Slug
		}
		if parts[0] == "topos" {
			topos = append(topos, t)
		} else {
			sites = append(sites, t)
		}
	}
	return topos, sites
}
