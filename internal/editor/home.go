package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"
	"io"

	"html/template"
	"log"
	"net/http"
	"strings"
)

// Accueil commun à l'application de bureau et à `croquis serve` sans dossier : dossiers
// récents, nouveau topo, nouvelle bibliothèque, ouvrir un dossier, ouvrir depuis GitHub ou
// Codeberg. Les actions passent par le même LocalSwitcher que le menu « Mes topos » ; la page
// les appelle avec l'en-tête X-Topo-Home (une page d'une autre origine ne peut pas l'envoyer
// sans requête CORS préalable, refusée).
//
//	GET  /                      page
//	GET  /action/places         Places
//	POST /action/{open,clone,new,forget}  mêmes corps que /api/switch/…
//	POST /action/example        copie du topo d'exemple, ouverte (example.go) -> {url}
//	GET  /action/openrepo.{js,css}  assistant « Ouvrir depuis un compte en ligne » (web/openrepo.*)
//	GET  /action/ui-theme.js, /action/ui-topo.css, POST /action/ui  thème de l'interface (uitheme.go)
//	GET  /action/home.{js,css}      script et styles de l'accueil (web/home.*) : aucun script ni style en ligne (CSP)
//	GET  /action/github, /action/forge/topos, POST /action/github/login…  connexion du compte
//	     et projets topo du compte, comme /api/… dans l'éditeur (forge_topos.go)

// HomeOptions : accueil.
type HomeOptions struct {
	Switcher *LocalSwitcher
	Version  string
	// OpenURL : ouvre une adresse dans le navigateur du système (application de bureau).
	OpenURL func(url string) error
	// Extra : routes en plus (application de bureau : barre de menu).
	Extra map[string]http.HandlerFunc
	// Hosts : en-têtes Host acceptés (croquis serve : contre le « DNS rebinding ») ; vide :
	// pas de contrôle (application de bureau, servie par la fenêtre).
	Hosts []string
	// GitHub : connexion au compte (nil : celle de topo, comme l'éditeur ; tests : faux GitHub).
	GitHub *GitHubOptions
}

// HomeHeader : en-tête exigé des actions de l'accueil.
const HomeHeader = "X-Topo-Home"

// HomeHandler : l'accueil.
func HomeHandler(o HomeOptions) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /action/i18n.js", serveI18nJS)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		var b strings.Builder
		if err := homeTmpl.Execute(&b, map[string]any{"Version": o.Version, "Desktop": o.OpenURL != nil}); err != nil {
			log.Print(err)
		}
		_, _ = io.WriteString(w, stampUI(i18n.TranslateHTML(b.String(), i18n.WriterLang(w)), r, uiStoreFor(r, o.Switcher, o.OpenURL != nil), "/action/ui"))
	})
	mux.HandleFunc("GET /action/places", func(w http.ResponseWriter, r *http.Request) {
		p, err := o.Switcher.Places(r)
		if err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		writeJSON(w, 200, p)
	})
	// logf : les connexions de compte (waitGitHub, OAuth) écrivent dans le journal ; sans lui,
	// la fin d'une connexion arrêtait l'application (pointeur nul)
	srv := &Server{opts: Options{Switcher: o.Switcher, OpenURL: o.OpenURL, GitHub: o.GitHub}, logf: func(f string, a ...any) { log.Printf(i18n.S(f), a...) }}
	for _, a := range []string{"open", "clone", "new", "forget", "home", "root"} {
		mux.HandleFunc("POST /action/"+a, srv.handleSwitchAct(a))
	}
	mux.HandleFunc("POST /action/ui", jsonOnly(handleUITheme(o.Switcher, o.OpenURL != nil)))
	mux.HandleFunc("POST /action/example", func(w http.ResponseWriter, r *http.Request) {
		url, err := o.Switcher.Example(r.Context())
		if err != nil {
			apiError(w, 400, "%v", err)
			return
		}
		writeJSON(w, 200, map[string]any{"url": url})
	})
	// compte (celui de « Publier ») et projets topo : l'assistant d'ouverture
	srv.gh.cfg = githubConfig(srv.opts, log.Printf)
	mux.HandleFunc("GET /action/github", srv.handleGitHubGet)
	mux.HandleFunc("GET /action/forge/topos", srv.handleForgeTopos)
	if srv.gh.cfg != nil {
		mux.HandleFunc("POST /action/github/login", jsonOnly(srv.handleGitHubLogin))
		mux.HandleFunc("POST /action/github/login/cancel", jsonOnly(srv.handleGitHubCancel))
		mux.HandleFunc("POST /action/github/logout", jsonOnly(srv.handleGitHubLogout))
		mux.HandleFunc("POST /action/forge/probe", jsonOnly(srv.handleForgeProbe))
		mux.HandleFunc("POST /action/forge/token", jsonOnly(srv.handleForgeToken))
		mux.HandleFunc("POST /action/forge/oauth/start", jsonOnly(srv.handleOAuthStart))
		mux.HandleFunc("GET "+oauthCallbackPath, srv.handleOAuthCallback)
	}
	if o.OpenURL != nil { // application de bureau : liens dans le navigateur du système
		mux.HandleFunc("POST /action/desktop/open", jsonOnly(srv.handleDesktopOpen))
	}
	for name, typ := range map[string]string{"openrepo.js": "text/javascript; charset=utf-8", "openrepo.css": "text/css; charset=utf-8", "home.js": "text/javascript; charset=utf-8", "home.css": "text/css; charset=utf-8",
		"ui-theme.js": "text/javascript; charset=utf-8", "ui-topo.css": "text/css; charset=utf-8", "falaise-1955.svg": "image/svg+xml", "fonts-ui/Besley.woff2": "font/woff2"} {
		mux.HandleFunc("GET /action/"+name, func(w http.ResponseWriter, r *http.Request) {
			b, err := webFS.ReadFile("web/" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", typ)
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
		})
	}
	for p, h := range o.Extra {
		mux.HandleFunc(p, h)
	}
	return i18n.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(o.Hosts) > 0 && !hostIn(r.Host, o.Hosts) {
			http.Error(w, i18n.T(i18n.WriterLang(w), "hôte refusé"), http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get(HomeHeader) != "1" {
			http.Error(w, i18n.T(i18n.WriterLang(w), "requête refusée"), http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
}

func hostIn(h string, hosts []string) bool {
	for _, x := range hosts {
		if strings.EqualFold(h, x) {
			return true
		}
	}
	return false
}

var homeTmpl = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="fr" data-desktop="{{.Desktop}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Croquis</title>
<link rel="icon" href="data:,"><link rel="stylesheet" href="/action/home.css"><link rel="stylesheet" href="/action/openrepo.css"><link rel="stylesheet" href="/action/ui-topo.css"><script src="/action/ui-theme.js"></script></head>
<body><main>
<div class="top"><h1>Croquis</h1><button class="acct" id="acct" data-panel="account" hidden><span class="dot" aria-hidden="true"></span><span class="who"></span></button></div>
<p class="sub" data-t>Topos d'escalade : photos et tracés des voies, PDF à imprimer et site web.</p>
<p class="note" id="root" hidden></p>
<section id="first" hidden><h2 data-t>Bienvenue !</h2><p class="note" data-t>Par où commencer ? Aucun compte n'est demandé : tout reste sur cette machine tant que vous ne publiez pas.</p>
<div class="acts">
  <button class="act primary" data-panel="topo" data-first><strong data-t>Créer mon premier topo</strong><small data-t>Une falaise, ses secteurs et ses voies, prêts à remplir</small></button>
  <button class="act" id="example"><strong data-t>Explorer l'exemple</strong><small data-t>Un petit topo de démonstration, à modifier sans rien casser</small></button>
  <button class="act" data-panel="clone" data-first><strong data-t>J'ai déjà un topo en ligne</strong><small data-t>Le retrouver sur GitHub, Codeberg ou votre serveur</small></button>
</div>
<p class="more" data-t>Autres choix : <button class="link" id="firstOpen" data-t>ouvrir un dossier</button> · <button class="link" id="firstLib" data-t>nouvelle bibliothèque</button></p>
</section>
<div class="acts" id="acts">
  <button class="act primary" data-panel="topo"><strong data-t>Nouveau topo</strong><small data-t>Une falaise, ses secteurs et ses voies</small></button>
  <button class="act" id="openDir"><strong data-t>Ouvrir un dossier</strong><small data-t>Un topo ou une bibliothèque sur cette machine</small></button>
  <button class="act" data-panel="clone"><strong data-t>Ouvrir depuis un compte en ligne</strong><small data-t>Un topo sauvegardé sur GitHub, Codeberg ou votre serveur</small></button>
  <button class="act" data-panel="library"><strong data-t>Nouvelle bibliothèque</strong><small data-t>Plusieurs topos qui partagent leurs sites</small></button>
</div>
<div id="panel"></div>
<p id="err" role="alert"></p>
<section id="online" hidden><h2 data-t>Vos topos en ligne</h2><p class="note" id="onlineWho"></p><ul id="onlineList"></ul><p class="note" id="onlineMore"></p></section>
<section id="recents" hidden><h2 data-t>Récemment ouverts</h2><ul id="list"></ul></section>
<footer>croquis {{.Version}} · logiciel libre (AGPL v3) <span data-langbox></span> <span data-uibox></span></footer>
</main>
<script src="/action/i18n.js"></script>
<script src="/action/openrepo.js"></script>
<script src="/action/home.js"></script>
</body></html>`))
