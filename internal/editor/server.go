// Package editor implémente `croquis serve` : aperçu du site avec rechargement
// automatique et éditeur de tracés (/edit).
package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"html"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/pathlock"
	"github.com/puppetmaster/topos/internal/picto"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/themes"
)

//go:embed web
var webFS embed.FS

// Options configure le serveur.
// SourceURL : code source de topo, proposé à tout utilisateur de l'éditeur (AGPL v3, article 13).
// Une version modifiée mise à disposition par le réseau doit pointer vers SON code source.
const SourceURL = "https://github.com/puppetmaster/topos"

type Options struct {
	// Dir : ce que l'éditeur ouvre. Une bibliothèque (library.yaml) ; un de ses topos
	// ou sites (la bibliothèque s'ouvre alors sur celui-ci : voir EditPath) ; ou un
	// topo autonome.
	Dir  string
	Addr string // adresse d'écoute (défaut 127.0.0.1:8080)
	// PreviewAddr : adresse d'écoute des pages web (aperçu). Vide : le port suivant celui de
	// l'éditeur, ou un port libre choisi par le système s'il est pris. Donnée (« hôte:port »,
	// « :port » ou « port »), elle est exigée : le démarrage échoue si elle est occupée.
	PreviewAddr string
	PDF         bool // reconstruire aussi le PDF (servi sur /topo.pdf, ou /<topo>/topo.pdf)
	// Version : version de topo, affichée dans l'aide avec le lien vers le code source.
	Version string
	// AutoVersion : calme avant une version automatique de l'historique Git
	// (0 : DefaultAutoVersion ; négatif : jamais). Author : auteur des versions
	// (vide : l'identité Git de la machine).
	AutoVersion time.Duration
	// AutoPull : intervalle de la récupération automatique des versions faites ailleurs,
	// quand un dépôt des données est relié (0 : DefaultAutoPull ; négatif : jamais).
	AutoPull time.Duration
	Author   history.Author
	Logf     func(format string, a ...any)
	// AllowExternalTheme autorise un thème situé hors du dossier du topo.
	AllowExternalTheme bool
	// AllowedHosts : noms d'hôte supplémentaires acceptés dans l'en-tête Host.
	AllowedHosts []string
	// TypstTimeout borne typst (0 : TOPO_TYPST_TIMEOUT ou 5 minutes).
	TypstTimeout time.Duration
	// BuildQuiet : après un changement de fichier, durée de calme à attendre avant de
	// reconstruire la page web et le PDF (l'enregistrement automatique écrit souvent) ;
	// une construction en cours est abandonnée si un fichier change encore. 0 : aucune attente.
	BuildQuiet time.Duration
	// Remote : ne rien construire sur cette machine (application Android) ; « Publier » fait construire le site et le
	// PDF par GitHub (publish_remote.go).
	Remote bool
	// Ready est appelé avec les adresses effectives de l'éditeur (API d'écriture) et
	// de l'aperçu (pages web, autre port donc autre origine), une fois l'écoute démarrée
	// et, pour une écoute non-loopback, le jeton d'accès à fournir (?token=…).
	Ready func(editorAddr, previewAddr, token string)
	// RequireToken exige le jeton d'accès même en écoute loopback (application de
	// bureau : aucun autre programme de la machine ne doit écrire par l'éditeur).
	RequireToken bool
	// Authorizer : mode hébergé, décision par route (voir authz.go) ; nil : le jeton
	// d'accès protège tout (croquis serve, application de bureau).
	Authorizer Authorizer
	// Hosted : mode hébergé, origines publiques de l'éditeur et de l'aperçu (Start).
	Hosted *Hosted
	// Identify : qui fait la requête (identifiant, nom), pour la présence sur les pages
	// (« Marie édite aussi ce secteur ») ; nil : pas de présence (croquis serve).
	Identify func(r *http.Request) (id, name string, ok bool)
	// Presence : partage de la présence entre instances (croquis-host) ; nil : une instance.
	Presence PresenceBus
	// Publisher : publication par le service hébergé (croquis-host) ; nil : publication Git.
	Publisher Publisher
	// OpenURL ouvre une adresse dans le navigateur du système (application de
	// bureau : la fenêtre n'a pas d'onglets ; voir desktop_api.go). Nil : route absente.
	OpenURL func(url string) error
	// MenuBar : barre de menu de la fenêtre (application de bureau, hors macOS) ; show nil :
	// état actuel, sinon l'affiche ou la masque. Renvoie l'état obtenu. Nil : route absente.
	MenuBar func(show *bool) bool
	// Flushed : la page a vidé ses enregistrements en attente (application de bureau, avant
	// un changement de dossier : voir desktop_api.go) ; ok faux : une partie n'a pas pu
	// l'être (conflit, erreur, serveur injoignable). Nil : route absente.
	Flushed func(ok bool)
	// GitHub : connexion à un compte GitHub (github_api.go) ; nil : réglage par défaut
	// (TOPO_GITHUB_CLIENT_ID ou GitHubClientID, compte rangé dans le dossier de
	// configuration), jamais en mode hébergé.
	GitHub *GitHubOptions
	// Switcher : menu « Mes topos » (switch.go) ; nil : pas de menu.
	Switcher Switcher
	// Token : jeton d'accès imposé (croquis serve qui change de dossier : la page garde son
	// accès) ; vide : tiré au hasard quand il en faut un.
	Token string
}

// Server est le serveur d'édition d'un espace de travail : une bibliothèque de
// topos et de sites, ou un topo autonome (présenté comme une bibliothèque d'un seul
// topo). Chaque topo a sa vue (topoView : chargement, page web, PDF) créée à la
// demande ; chaque requête de l'API est résolue en scope (voir views.go).
type Server struct {
	dir        string // dossier ouvert (absolu) : racine de la bibliothèque ou dossier du topo autonome
	standalone bool   // topo autonome
	soleKey    string // topo autonome : identifiant stable de son topo dans l'API (nom de son dossier)
	opts       Options
	cacheDir   string
	logf       func(string, ...any)

	wsMu sync.Mutex
	ws   *model.Workspace // espace de travail relu à la demande (nil : à relire)

	viewMu sync.Mutex
	views  map[string]*topoView
	share  sharePages // pages d'un seul secteur, pour l'image à partager (share_page.go)

	dirtyMu sync.Mutex
	dirty   map[string]bool // vues à reconstruire (page web, PDF)
	urgent  map[string]bool // parmi elles, celles à reconstruire sans attendre le calme
	// lastSoft : dernier changement de fichier signalé (voir markDirtySoft)
	lastSoft time.Time
	// lastReq : dernière requête reçue (UnixNano) ; wake : réveille la surveillance des fichiers ralentie
	// (voir watch). Sans page ouverte, inutile de relire le dossier deux fois par seconde.
	lastReq   atomic.Int64
	wake      chan struct{}
	pullSoon  chan time.Duration // nouvel essai rapide de la récupération automatique (autopull.go)
	trigger   chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	pres      *presence // flux /api/events et présence
	// patterns : routes enregistrées (contrôle de leur classement, tests)
	patterns   []string
	patternsMu sync.Mutex
	stop       context.CancelFunc // Start : arrêt des tâches de fond
	wg         sync.WaitGroup

	subMu sync.Mutex
	subs  map[chan string]string // flux de l'aperçu : identifiant du compte (vide hors service hébergé)

	prev previewState // aperçu PDF du brouillon (voir preview_api.go)
	// renderPDF : moteur du PDF complet (typst par défaut ; remplaçable dans les tests)
	renderPDF func(ctx context.Context, rc *render.Context) error
	bg        context.Context // vit autant que Serve : les constructions du PDF à la demande n'appartiennent pas à une requête

	allowedHosts map[string]bool // éditeur : jamais de requête avec un autre Host
	previewHosts map[string]bool // aperçu : idem
	editorPort   string          // ports d'écoute (l'aperçu et l'API n'ont pas la même origine)
	previewPort  string
	token        string       // non vide : écoute non-loopback, jeton exigé sur toute requête
	secMu        pathlock.Set // un verrou par chemin de secteur
	// migMu : toute écriture (secteur, photo, site, topo, thème) tient le verrou
	// partagé du début à la fin, y compris la lecture du topo qui désigne ses
	// fichiers ; les opérations structurelles (conversion au format à sites ou en
	// bibliothèque, création, suppression, duplication de topos et de sites, liste des
	// sites d'un topo) tiennent le verrou exclusif. Une écriture ne vise donc jamais un
	// fichier en cours de déplacement : elle passe avant l'opération (et celle-ci la
	// reprend) ou après.
	migMu sync.RWMutex
	cache *imgproc.Cache
	warm  mediaWarm // photos réduites en arrière-plan (media_warm.go)
	pub   pubState  // publications sur GitHub Pages (publish_api.go)
	gh    ghState   // compte GitHub connecté (github_api.go)
}

// tokenCookiePrefix préfixe le cookie (HttpOnly, SameSite=Strict) qui porte le
// jeton ; le port d'écoute y est ajouté (les cookies ne sont pas isolés par
// port : deux instances sur le même hôte ne doivent pas partager le leur).
const (
	tokenCookiePrefix = "topo_token_"
	maxSubscribers    = 256 // flux SSE simultanés
)

func tokenCookieName(port string) string { return tokenCookiePrefix + port }

// lockSector sérialise « contrôle de conflit + écriture » d'un secteur.
func (s *Server) lockSector(path string) func() {
	return s.secMu.Lock(path)
}

// shared enveloppe une route d'écriture : verrou partagé de migMu (voir ce champ).
func (s *Server) shared(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.migMu.RLock()
		defer s.migMu.RUnlock()
		h(w, r)
	}
}

// exclusive enveloppe une route structurelle : verrou exclusif de migMu.
func (s *Server) exclusive(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.migMu.Lock()
		defer s.migMu.Unlock()
		h(w, r)
	}
}

// EditPath renvoie l'adresse (chemin) de l'éditeur à ouvrir pour dir : la page du
// topo ou du site quand dir est un topo ou un site de bibliothèque, l'accueil sinon.
func EditPath(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "/edit"
	}
	switch kind, _, _ := model.Classify(abs); kind {
	case model.KindLibraryTopo:
		return "/edit/topo/" + urlEscape(filepath.Base(abs))
	case model.KindLibrarySite:
		return "/edit/site/" + urlEscape(filepath.Base(abs))
	}
	return "/edit"
}

// New prépare un serveur (sans écouter) ; Handler expose les routes.
func New(opts Options) (*Server, error) {
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	standalone := true
	switch kind, lib, kerr := model.Classify(dir); {
	case kerr != nil:
		return nil, kerr
	case kind == model.KindLibrary:
		standalone = false
	case kind == model.KindLibraryTopo || kind == model.KindLibrarySite:
		// la bibliothèque s'ouvre sur ce topo ou ce site
		dir, standalone = lib, false
	}
	if standalone {
		topoPath, err := safefs.Resolve(dir, dir, "topo.yaml")
		if err != nil {
			return nil, i18n.Errorf("%s ne contient pas de topo.yaml : %w", dir, err)
		}
		if st, err := os.Stat(topoPath); err != nil || st.IsDir() {
			return nil, i18n.Errorf("%s ne contient pas de topo.yaml", dir)
		}
	} else if _, err := model.OpenLibrary(dir); err != nil {
		return nil, err
	}
	addScrubRoot(dir, opts.Dir)
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if out := logf; true {
		logf = func(f string, a ...any) { out(i18n.S(f), a...) } // journal dans la langue du processus
	}
	// Le cache vit dans le dossier de cache de l'utilisateur ; à défaut, sous
	// <dossier>/build (jamais dans /tmp, partagé entre utilisateurs).
	h := sha256.Sum256([]byte(dir))
	cacheDir := ""
	if base, err := os.UserCacheDir(); err == nil {
		cacheDir = filepath.Join(base, "topo", "serve-"+hex.EncodeToString(h[:6]))
	} else {
		cacheDir = filepath.Join(dir, "build", ".cache", "serve")
		if err := safefs.CheckOutputDir(dir, cacheDir); err != nil {
			return nil, err
		}
	}
	s := &Server{
		dir:        dir,
		standalone: standalone,
		opts:       opts,
		logf:       logf,
		cacheDir:   cacheDir,
		views:      map[string]*topoView{},
		dirty:      map[string]bool{},
		urgent:     map[string]bool{},
		trigger:    make(chan struct{}, 1),
		wake:       make(chan struct{}, 1),
		pullSoon:   make(chan time.Duration, 1),
		done:       make(chan struct{}),
		pres:       newPresence(),
		subs:       map[chan string]string{},
	}
	if standalone {
		s.soleKey = model.Slugify(filepath.Base(dir))
		if !model.ValidSlug(s.soleKey) {
			s.soleKey = "topo"
		}
	}
	if err := os.MkdirAll(s.cacheDir, 0o755); err != nil {
		return nil, err
	}
	// cache d'images durable, partagé avec `croquis build` ; à défaut, propre au serveur
	imgDir, err := imgproc.DefaultDir()
	if err != nil {
		imgDir = filepath.Join(s.cacheDir, "img")
	}
	s.cache = &imgproc.Cache{Dir: imgDir}
	s.gh.cfg = githubConfig(opts, logf)
	if res, ran, err := s.cache.AutoPurge(); err != nil {
		logf("purge du cache d'images : %v", err)
	} else if ran && res.Removed > 0 {
		logf("cache d'images purgé : %s", res)
	}
	return s, nil
}

// Serve construit la page web, écoute et surveille le dossier jusqu'à l'annulation de ctx.
func Serve(ctx context.Context, opts Options) error {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:8080"
	}
	s, err := New(opts)
	if err != nil {
		return err
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	s.bg = runCtx
	s.resumeLogin()
	ln, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return err
	}
	defer func() { _ = s.cache.Close() }() // libère le dossier de cache à l'arrêt
	defer s.clearPreview()                 // les pages d'aperçu ne survivent pas au serveur
	// L'aperçu (la page web, dont le JavaScript du thème) est servi sur un autre port que
	// l'éditeur : autre origine, donc ses scripts ne peuvent pas appeler l'API d'écriture.
	pln, err := listenPreview(ln.Addr().String(), opts.PreviewAddr)
	if err != nil {
		_ = ln.Close()
		return err
	}
	s.setAllowedHosts(ln.Addr().String(), opts.AllowedHosts...)
	s.setPreviewHosts(pln.Addr().String(), opts.AllowedHosts...)
	if !isLoopback(ln.Addr().String()) || opts.RequireToken {
		if s.token = opts.Token; s.token == "" {
			s.token, err = newToken()
		}
		if err != nil {
			_ = ln.Close()
			_ = pln.Close()
			return err
		}
	}
	if !isLoopback(ln.Addr().String()) {
		s.logf("attention : écoute sur %s, accessible hors de cette machine ; l'accès exige un jeton (ci-dessous) et l'éditeur écrit dans vos fichiers", ln.Addr())
	}
	if s.standalone {
		s.requestBuild(s.view(s.soleKey)) // construction initiale, en arrière-plan
	}
	s.startPresence()
	s.wg.Add(3)
	sig := s.signature()
	go func() {
		defer s.wg.Done()
		s.supervise(runCtx, "watch", func(ctx context.Context) { s.watch(ctx, sig) })
	}()
	go func() { defer s.wg.Done(); defer s.recoverTask("buildLoop"); s.buildLoop(runCtx) }()
	go func() { defer s.wg.Done(); s.supervise(runCtx, "autoVersionLoop", s.autoVersionLoop) }()
	if opts.AutoPull >= 0 {
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.supervise(runCtx, "autoPullLoop", s.autoPullLoop) }()
	}

	newSrv := func(h http.Handler) *http.Server {
		return &http.Server{
			Handler:           h,
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    1 << 20,
		}
	}
	srv := newSrv(s.Handler())
	psrv := newSrv(s.PreviewHandler())
	errc := make(chan error, 2)
	go func() { errc <- srv.Serve(ln) }()
	go func() { errc <- psrv.Serve(pln) }()
	if opts.Ready != nil {
		opts.Ready(ln.Addr().String(), pln.Addr().String(), s.token)
	}
	var serveErr error
	select {
	case serveErr = <-errc:
	case <-runCtx.Done():
	}
	cancelRun()
	s.closeOnce.Do(func() { close(s.done) })
	sh, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(sh); err != nil {
		_ = srv.Close()
	}
	if err := psrv.Shutdown(sh); err != nil {
		_ = psrv.Close()
	}
	s.wg.Wait() // watch et constructions (Typst annulé par runCtx) terminés
	s.closeViews()
	return serveErr
}

// listenPreview ouvre l'écouteur de l'aperçu : à l'adresse demandée (want : « hôte:port »,
// « :port » ou « port », l'hôte de l'éditeur par défaut ; occupée : erreur), sinon même hôte
// que l'éditeur, port suivant, ou un port libre choisi par le système si celui-là est pris.
func listenPreview(editorAddr, want string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(editorAddr)
	if err != nil {
		return nil, err
	}
	if want = strings.TrimSpace(want); want != "" {
		if _, err := strconv.Atoi(want); err == nil {
			want = ":" + want
		}
		wh, wp, err := net.SplitHostPort(want)
		if err != nil {
			return nil, i18n.Errorf("adresse de l'aperçu invalide %q : attendu hôte:port, :port ou port", want)
		}
		if wh == "" {
			wh = host
		}
		if n, err := strconv.Atoi(wp); err != nil || n < 0 || n > 65535 {
			return nil, i18n.Errorf("port de l'aperçu invalide : %q", wp)
		}
		if wh == host && wp == port && wp != "0" {
			return nil, i18n.New("l'aperçu et l'éditeur ne peuvent pas partager la même adresse")
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(wh, wp))
		if err != nil {
			return nil, i18n.Errorf("aperçu : %v", err)
		}
		return ln, nil
	}
	if n, err := strconv.Atoi(port); err == nil && n > 0 && n < 65535 {
		if ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(n+1))); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", net.JoinHostPort(host, "0"))
}

func newToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func isLoopback(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	if host == "localhost" {
		return true
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			return false
		}
	}
	return true
}

// setAllowedHosts fixe les en-têtes Host acceptés (anti DNS-rebinding), toujours :
// les noms de boucle locale et l'adresse d'écoute exacte (pour 0.0.0.0 ou ::, les
// adresses des interfaces et le nom de la machine), plus extra. Chaque nom est
// accepté avec le port d'écoute uniquement.
func (s *Server) setAllowedHosts(listen string, extra ...string) {
	s.allowedHosts, s.editorPort = hostsFor(listen, extra...)
}

// setPreviewHosts est setAllowedHosts pour l'écouteur de l'aperçu.
func (s *Server) setPreviewHosts(listen string, extra ...string) {
	s.previewHosts, s.previewPort = hostsFor(listen, extra...)
}

func hostsFor(listen string, extra ...string) (map[string]bool, string) {
	allowed := map[string]bool{}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return allowed, ""
	}
	names := []string{"localhost", "127.0.0.1", "[::1]"}
	fmtIP := func(ip net.IP) string {
		if ip.To4() == nil {
			return "[" + ip.String() + "]"
		}
		return ip.String()
	}
	if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() {
		if ip.IsUnspecified() {
			if addrs, err := net.InterfaceAddrs(); err == nil {
				for _, a := range addrs {
					if ipn, ok := a.(*net.IPNet); ok {
						names = append(names, fmtIP(ipn.IP))
					}
				}
			}
			if hn, err := os.Hostname(); err == nil {
				names = append(names, hn)
			}
		} else {
			names = append(names, fmtIP(ip))
		}
	} else if ip == nil && host != "" {
		names = append(names, host) // écoute sur un nom d'hôte (mabox.lan…)
	}
	names = append(names, extra...)
	for _, h := range names {
		if h == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(h); err == nil {
			allowed[h] = true // hôte:port explicite
			continue
		}
		allowed[h+":"+port] = true
		if port == "80" {
			allowed[h] = true
		}
	}
	return allowed, port
}

// Handler renvoie le routeur de l'éditeur (pages /edit, API, médias). Les pages
// web des topos n'y sont pas servies : voir PreviewHandler.
//
// Adresses des pages (l'application les résout côté navigateur) :
//
//	/edit                        accueil : les topos
//	/edit/sites                  tous les sites
//	/edit/topo/<topo>[/_infos|/_apparence|/_pages[/intro|/<site>/<page>]]
//	/edit/site/<site>[/_infos|/_pages[/<page>]]   (?topo=<topo> : topo de l'aperçu)
//	/edit/site/<site>/<secteur>
//	/edit/_topo, /edit/_theme, /edit/_site/<site>, /edit/<site>/<secteur>, /edit/<secteur>
//	                             anciennes adresses, redirigées par la page
//
// API : /api/workspace et /api/library/… (espace de travail : topos, sites,
// création, suppression, conversion) ; /api/t/<topo>/… (tout ce qui concerne un topo
// et ses sites : mêmes routes que les anciennes /api/…, qui restent valables pour un
// topo autonome). <topo> est l'identifiant d'un topo, ou « _<site> » pour l'aperçu
// provisoire d'un site qu'aucun topo n'utilise.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	mux := routes{s, m}
	web, _ := fs.Sub(webFS, "web")
	mux.HandleFunc("GET /_edit/i18n.js", serveI18nJS)
	mux.HandleFunc("GET /_edit/pictos.svg", handlePictoSprite)
	mux.HandleFunc("GET /_edit/about.json", func(w http.ResponseWriter, r *http.Request) {
		v := s.opts.Version
		if v == "" {
			v = "dev"
		}
		w.Header().Set("Cache-Control", "no-cache")
		writeJSON(w, 200, map[string]string{"version": v, "source": SourceURL, "license": "AGPL-3.0-or-later"})
	})
	// polices de l'interface : les WOFF2 du thème embarqué (les mêmes que le site publié)
	fonts, _ := fs.Sub(themes.FS, "default/web/assets/fonts")
	mux.Handle("GET /_edit/fonts/", http.StripPrefix("/_edit/fonts/", dayCache(editorCSP(etagged(fonts, http.FileServerFS(fonts))))))
	mux.Handle("GET /_edit/", http.StripPrefix("/_edit/", versioned(assetTags(), editorCSP(etagged(web, http.FileServerFS(web))))))
	page := func(w http.ResponseWriter, r *http.Request) {
		b, _ := fs.ReadFile(web, "edit.html")
		b = []byte(stampUI(string(editPage(b, i18n.ReqLang(r))), r, uiStoreFor(r, s.opts.Switcher, false), "/api/switch/ui"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", editorCSPValue)
		_, _ = w.Write(b)
	}
	mux.HandleFunc("GET /edit", page)
	mux.HandleFunc("GET /edit/{a}", page)
	mux.HandleFunc("GET /edit/{a}/{b}", page)
	mux.HandleFunc("GET /edit/{a}/{b}/{c}", page)
	mux.HandleFunc("GET /edit/site/{b}/_pages/{d}", page)     // page libre d'un site ouverte dans l'onglet Pages
	mux.HandleFunc("GET /edit/topo/{b}/_pages/{d}", page)     // onglet Pages d'un topo : introduction
	mux.HandleFunc("GET /edit/topo/{b}/_pages/{d}/{e}", page) // … ou page d'un de ses sites
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/edit", http.StatusSeeOther) })

	// espace de travail
	mux.HandleFunc("GET /api/workspace", s.handleWorkspace)
	mux.HandleFunc("GET /api/events", s.handleAPIEvents) // modifications et présence (events.go)
	if s.opts.OpenURL != nil {
		mux.HandleFunc("POST /api/desktop/open", jsonOnly(s.handleDesktopOpen))
	}
	if s.opts.MenuBar != nil {
		mux.HandleFunc("POST /api/desktop/menubar", jsonOnly(s.handleDesktopMenuBar))
	}
	if s.opts.Flushed != nil {
		mux.HandleFunc("POST /api/desktop/flushed", jsonOnly(s.handleDesktopFlushed))
	}
	// compte GitHub (github_api.go) : application de bureau et croquis serve seulement
	if s.gh.cfg != nil {
		mux.HandleFunc("GET /api/github", s.handleGitHubGet)
		mux.HandleFunc("GET /api/github/check", s.handleGitHubCheck)
		mux.HandleFunc("POST /api/forge/probe", jsonOnly(s.handleForgeProbe))
		mux.HandleFunc("POST /api/forge/token", jsonOnly(s.handleForgeToken))
		mux.HandleFunc("POST /api/forge/oauth/start", jsonOnly(s.handleOAuthStart))
		mux.HandleFunc("GET "+oauthCallbackPath, s.handleOAuthCallback)
		mux.HandleFunc("POST /api/github/login", jsonOnly(s.handleGitHubLogin))
		mux.HandleFunc("POST /api/github/login/cancel", jsonOnly(s.handleGitHubCancel))
		mux.HandleFunc("POST /api/github/logout", jsonOnly(s.handleGitHubLogout))
		mux.HandleFunc("GET /api/forge/repos", s.handleForgeRepos)
		mux.HandleFunc("GET /api/forge/topos", s.handleForgeTopos)
		mux.HandleFunc("GET /api/github/data", s.handleDataGet)
		mux.HandleFunc("POST /api/github/data/connect", jsonOnly(s.handleDataConnect))
		mux.HandleFunc("POST /api/github/data/sync", jsonOnly(s.handleDataSync))
		mux.HandleFunc("POST /api/github/data/pull", jsonOnly(s.handleDataPull))
		mux.HandleFunc("GET /api/github/data/conflicts", s.handleDataConflicts)
		mux.HandleFunc("POST /api/github/data/resolve", jsonOnly(s.handleDataResolve)) // pas de shared : la fusion prend le verrou en écriture
	}
	if s.opts.Switcher != nil {
		mux.HandleFunc("GET /api/switch", s.handleSwitchGet)
		for _, a := range []string{"open", "clone", "new", "forget", "home", "root"} {
			mux.HandleFunc("POST /api/switch/"+a, jsonOnly(s.handleSwitchAct(a)))
		}
		mux.HandleFunc("POST /api/switch/ui", jsonOnly(handleUITheme(s.opts.Switcher, false)))
	}
	// historique Git de l'espace de travail (history_api.go)
	mux.HandleFunc("GET /api/history/status", s.handleHistoryStatus)
	mux.HandleFunc("GET /api/history/log", s.handleHistoryLog)
	mux.HandleFunc("GET /api/history/diff", s.handleHistoryDiff)
	mux.HandleFunc("POST /api/history/version", jsonOnly(s.shared(s.handleHistoryVersion)))
	mux.HandleFunc("POST /api/history/restore", jsonOnly(s.shared(s.handleHistoryRestore)))
	mux.HandleFunc("POST /api/history/init", jsonOnly(s.exclusive(s.handleHistoryInit)))
	mux.HandleFunc("POST /api/library/topos", jsonOnly(s.exclusive(s.handleTopoCreate)))
	mux.HandleFunc("POST /api/library/topos/{topo}/rename", jsonOnly(s.shared(s.handleTopoRename)))
	mux.HandleFunc("POST /api/library/topos/{topo}/duplicate", jsonOnly(s.exclusive(s.handleTopoDuplicate)))
	mux.HandleFunc("POST /api/library/topos/{topo}/delete", jsonOnly(s.exclusive(s.handleTopoDelete)))
	mux.HandleFunc("POST /api/library/topos/{topo}/sites", jsonOnly(s.exclusive(s.handleTopoSites)))
	mux.HandleFunc("POST /api/library/sites", jsonOnly(s.exclusive(s.handleLibrarySiteCreate)))
	mux.HandleFunc("POST /api/library/sites/{site}/delete", jsonOnly(s.exclusive(s.handleLibrarySiteDelete)))
	mux.HandleFunc("POST /api/library/convert", jsonOnly(s.exclusive(s.handleConvertLibrary)))
	mux.HandleFunc("GET /api/preview/{id}/{name}", s.handlePreviewImage)
	mux.HandleFunc("GET /api/pdf-preview-img/{key}/{name}", s.handlePDFPreviewImage)

	// un topo : /api/t/{topo}/… ; sans préfixe (/api/…) : l'unique topo d'un topo autonome
	sc := func(h func(*scope, http.ResponseWriter, *http.Request)) http.HandlerFunc { return s.scoped(h) }
	for _, p := range []string{"/api", "/api/t/{topo}"} {
		mux.HandleFunc("GET "+p+"/topo", s.shared(sc((*scope).handleTopo)))
		mux.HandleFunc("GET "+p+"/topo/meta", sc((*scope).handleTopoMeta))
		mux.HandleFunc("GET "+p+"/publish", s.shared(sc((*scope).handlePublishGet)))
		mux.HandleFunc("POST "+p+"/publish/config", jsonOnly(s.shared(sc((*scope).handlePublishConfig))))
		mux.HandleFunc("POST "+p+"/publish", jsonOnly(s.local(s.shared(sc((*scope).handlePublish)))))
		if s.gh.cfg != nil {
			mux.HandleFunc("POST "+p+"/publish/github", jsonOnly(s.shared(sc((*scope).handlePublishGitHub))))
			mux.HandleFunc("POST "+p+"/publish/auto", jsonOnly(s.shared(sc((*scope).handlePublishAuto))))
			mux.HandleFunc("POST "+p+"/publish/all", jsonOnly(s.shared(sc((*scope).handlePublishAll))))
			mux.HandleFunc("POST "+p+"/publish/site", jsonOnly(s.shared(sc((*scope).handlePublishSite))))
		}
		mux.HandleFunc("POST "+p+"/topo", jsonOnly(s.shared(sc((*scope).handleTopoSave))))
		mux.HandleFunc("GET "+p+"/annot-styles", s.shared(sc((*scope).handleAnnotStylesGet)))
		mux.HandleFunc("POST "+p+"/annot-styles", jsonOnly(s.shared(sc((*scope).handleAnnotStylesSave))))
		mux.HandleFunc("GET "+p+"/topo/intro", sc((*scope).handleIntroGet))
		mux.HandleFunc("POST "+p+"/topo/intro", jsonOnly(s.shared(sc((*scope).handleIntroSave))))
		mux.HandleFunc("GET "+p+"/topo/grading-impact", sc((*scope).handleGradingImpact))
		mux.HandleFunc("POST "+p+"/topo/upload", s.shared(sc((*scope).handleTopoUpload)))
		mux.HandleFunc("GET "+p+"/translations", sc((*scope).handleTranslations))
		mux.HandleFunc("POST "+p+"/translations", jsonOnly(s.shared(sc((*scope).handleTranslationSave))))
		mux.HandleFunc("POST "+p+"/translations/file", jsonOnly(s.shared(sc((*scope).handleTranslationFileSave))))
		mux.HandleFunc("GET "+p+"/translations/po", sc((*scope).handlePOExport))
		mux.HandleFunc("POST "+p+"/translations/po", jsonOnly(s.shared(sc((*scope).handlePOImport))))
		mux.HandleFunc("GET "+p+"/theme", sc((*scope).handleThemeGet))
		mux.HandleFunc("POST "+p+"/theme", jsonOnly(s.shared(sc((*scope).handleThemeSave))))
		mux.HandleFunc("GET "+p+"/theme/font/{name}", sc((*scope).handleThemeFont))
		mux.HandleFunc("GET "+p+"/images", sc((*scope).handleImages))
		mux.HandleFunc("GET "+p+"/license", s.handleLicense)
		mux.HandleFunc("POST "+p+"/markdown", jsonOnly(s.handleMarkdown))
		// secteurs : routes sans site (le slug doit être unique dans le topo) et routes d'un site
		for _, sp := range []string{p, p + "/site/{site}"} {
			mux.HandleFunc("GET "+sp+"/sector/{slug}", s.shared(sc((*scope).handleSectorGet))) // lecture cohérente pendant une conversion
			mux.HandleFunc("POST "+sp+"/sector/{slug}", jsonOnly(s.shared(sc((*scope).handleSectorSave))))
			mux.HandleFunc("POST "+sp+"/sector/{slug}/photo", s.shared(sc((*scope).handlePhotoUpload)))
			mux.HandleFunc("POST "+sp+"/sector/{slug}/zoom", jsonOnly(s.shared(sc((*scope).handleZoomCreate))))
			mux.HandleFunc("POST "+sp+"/sector/{slug}/schema/propose", jsonOnly(s.shared(sc((*scope).handleSchemaPropose))))
			mux.HandleFunc("POST "+sp+"/sector/{slug}/montage", jsonOnly(s.shared(sc((*scope).handleMontage))))
			mux.HandleFunc("POST "+sp+"/sector/{slug}/delete", jsonOnly(s.shared(sc((*scope).handleSectorDelete))))
			mux.HandleFunc("POST "+sp+"/sectors", jsonOnly(s.shared(sc((*scope).handleSectorCreate))))
			mux.HandleFunc("POST "+sp+"/sectors/restore", jsonOnly(s.shared(sc((*scope).handleSectorRestore))))
			mux.HandleFunc("POST "+sp+"/sectors/order", jsonOnly(s.shared(sc((*scope).handleSectorOrder))))
		}
		// sites du topo
		mux.HandleFunc("GET "+p+"/sites", sc((*scope).handleSites))
		mux.HandleFunc("POST "+p+"/sites", jsonOnly(s.shared(sc((*scope).handleSiteCreate))))
		mux.HandleFunc("POST "+p+"/sites/order", jsonOnly(s.shared(sc((*scope).handleSiteOrder))))
		mux.HandleFunc("GET "+p+"/site/{site}", sc((*scope).handleSiteGet))
		mux.HandleFunc("POST "+p+"/site/{site}", jsonOnly(s.shared(sc((*scope).handleSiteSave))))
		mux.HandleFunc("POST "+p+"/site/{site}/upload", s.shared(sc((*scope).handleTopoUpload)))
		mux.HandleFunc("POST "+p+"/site/{site}/delete", jsonOnly(s.shared(sc((*scope).handleSiteDelete))))
		mux.HandleFunc("GET "+p+"/site/{site}/pages", sc((*scope).handlePagesList))
		mux.HandleFunc("POST "+p+"/site/{site}/pages", jsonOnly(s.shared(sc((*scope).handlePageCreate))))
		mux.HandleFunc("POST "+p+"/site/{site}/pages/order", jsonOnly(s.shared(sc((*scope).handlePagesOrder))))
		mux.HandleFunc("GET "+p+"/site/{site}/page/{page}", sc((*scope).handlePageGet))
		mux.HandleFunc("POST "+p+"/site/{site}/page/{page}", jsonOnly(s.shared(sc((*scope).handlePageSave))))
		mux.HandleFunc("POST "+p+"/site/{site}/page/{page}/delete", jsonOnly(s.shared(sc((*scope).handlePageDelete))))
		mux.HandleFunc("POST "+p+"/migrate", jsonOnly(s.exclusive(sc((*scope).handleMigrate))))
		mux.HandleFunc("POST "+p+"/smooth", jsonOnly(sc((*scope).handleSmooth)))
		mux.HandleFunc("POST "+p+"/simplify", jsonOnly(sc((*scope).handleSimplify)))
		mux.HandleFunc("POST "+p+"/schema", jsonOnly(sc((*scope).handleSchemaDraw)))
		mux.HandleFunc("GET "+p+"/grade", sc((*scope).handleGrade))
		mux.HandleFunc("POST "+p+"/preview", jsonOnly(s.local(sc((*scope).handlePreview))))
		mux.HandleFunc("POST "+p+"/photo-widths", jsonOnly(s.local(sc((*scope).handlePhotoWidths))))
		mux.HandleFunc("POST "+p+"/pdf", jsonOnly(s.local(sc((*scope).handlePDFBuild))))
		mux.HandleFunc("POST "+p+"/print", jsonOnly(s.local(sc((*scope).handlePrintBuild))))
		mux.HandleFunc("GET "+p+"/pdf/{lang}", sc((*scope).handleLangPDF))
		mux.HandleFunc("GET "+p+"/booklet/{site}", sc((*scope).handleBooklet))
		mux.HandleFunc("GET "+p+"/poster/{site}", sc((*scope).handlePoster))
		mux.HandleFunc("GET "+p+"/pdf-1955", sc((*scope).handle1955))
		mux.HandleFunc("GET "+p+"/fonts", sc((*scope).handleFonts))
		mux.HandleFunc("GET "+p+"/font/{id}", sc((*scope).handleFontFile))
		mux.HandleFunc("GET "+p+"/print.zip", sc((*scope).handlePrintZip))
		mux.HandleFunc("POST "+p+"/export-site", jsonOnly(s.local(sc((*scope).handleSiteExport))))
		mux.HandleFunc("GET "+p+"/site.zip", sc((*scope).handleSiteZip))
		mux.HandleFunc("GET "+p+"/pdf-preview/{site}/{sector}", s.local(sc((*scope).handlePDFPreview)))
	}
	// médias : confinés au dossier d'un site, ou d'un topo (jamais l'un dans l'autre) ;
	// topo autonome : tout son dossier
	mux.HandleFunc("GET /media/site/{site}/{path...}", s.handleMediaSite)
	mux.HandleFunc("GET /media/topo/{topo}/{path...}", s.handleMediaTopo)
	mux.HandleFunc("GET /media/{path...}", s.handleMedia)
	return i18n.Middleware(s.active(s.guard(m, s.allowedHosts, s.editorPort, false)))
}

// PreviewHandler renvoie le routeur de l'aperçu : les pages web des topos (avec le
// JavaScript du thème), le rechargement automatique et les PDF, en lecture seule.
// Topo autonome : sa page web à la racine. Bibliothèque : la page web de chaque topo
// sous /<topo>/ (générée à la demande) et, à la racine, la liste des topos. Il tourne
// sur un autre port que l'éditeur, donc sur une autre origine : une page ou un
// script d'un topo ne peut pas appeler l'API d'écriture (l'en-tête Origin de ses
// requêtes est refusé par l'éditeur, et ses lectures sont bloquées par le navigateur
// faute d'en-têtes CORS).
func (s *Server) PreviewHandler() http.Handler {
	m := http.NewServeMux()
	mux := routes{s, m}
	mux.HandleFunc("GET /_events", s.handleEvents)
	mux.HandleFunc("GET /_reload.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		key := ""
		if s.standalone {
			key = s.soleKey
		}
		_, _ = w.Write([]byte(s.reloadScriptFor(key)))
	})
	if s.standalone {
		mux.HandleFunc("GET /topo.pdf", s.handlePDF)
		mux.HandleFunc("GET /"+sharePath+"/{site}/{sector}/{path...}", s.handleSharePage)
	} else {
		mux.HandleFunc("GET /{topo}/_events", s.handleEvents)
		mux.HandleFunc("GET /{topo}/_reload.js", func(w http.ResponseWriter, r *http.Request) {
			key := r.PathValue("topo")
			if !s.topoKeyExists(key) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write([]byte(s.reloadScriptFor(key)))
		})
		mux.HandleFunc("GET /{topo}/topo.pdf", s.handlePDF)
		mux.HandleFunc("GET /{topo}/"+sharePath+"/{site}/{sector}/{path...}", s.handleSharePage)
	}
	mux.HandleFunc("GET /", s.handleSite)
	return s.active(s.guard(m, s.previewHosts, s.previewPort, true))
}

// handlePictoSprite sert les pictogrammes des annotations (internal/picto),
// posés par <use href="/_edit/pictos.svg#pic-…">.
func handlePictoSprite(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600") // redemandé sinon à chaque dessin d'une annotation
	w.Header().Set("Content-Security-Policy", editorCSPValue)
	_, _ = w.Write([]byte(picto.SpriteSVG()))
}

// etagged donne à chaque fichier embarqué de fsys une empreinte (ETag). Sans elle, un fichier embarqué n'a ni date ni
// empreinte : « no-cache » faisait renvoyer chaque script en entier à chaque page, et le navigateur le recompilait (une
// quarantaine de scripts, plus d'1 Mo, à chaque page sur téléphone). Avec elle, il répond 304 et garde son code compilé.
func etagged(fsys fs.FS, h http.Handler) http.Handler {
	tags := fileTags(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t, ok := tags[strings.TrimPrefix(r.URL.Path, "/")]; ok {
			w.Header().Set("ETag", `"`+t+`"`) // http.FileServer le compare à If-None-Match
		}
		h.ServeHTTP(w, r)
	})
}

// fileTags : empreinte du contenu de chaque fichier de fsys.
func fileTags(fsys fs.FS) map[string]string {
	tags := map[string]string{}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if b, err := fs.ReadFile(fsys, p); err == nil {
			tags[p] = contentTag(b)
		}
		return nil
	})
	return tags
}

func contentTag(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// assetTags : empreintes des fichiers de web/, que edit.html met dans leurs adresses (editPage).
var assetTags = sync.OnceValue(func() map[string]string {
	web, _ := fs.Sub(webFS, "web")
	return fileTags(web)
})

// immutableCache : contenu à une adresse qui porte son empreinte ; il ne changera jamais.
const immutableCache = "public, max-age=31536000, immutable"

// versioned : un fichier demandé avec sa bonne empreinte (?v=…) est gardé par le navigateur sans rien redemander ; sinon
// il est vérifié à chaque fois. Sans cela, chaque page faisait une cinquantaine de requêtes pour s'entendre dire que rien
// n'a changé : sensible sur téléphone, et davantage en version hébergée.
func versioned(tags map[string]string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cc := "no-cache"
		if t, ok := tags[strings.TrimPrefix(r.URL.Path, "/")]; ok && r.URL.Query().Get("v") == t {
			cc = immutableCache
		}
		w.Header().Set("Cache-Control", cc)
		h.ServeHTTP(w, r)
	})
}

// dayCache : polices de l'interface, qui ne changent presque jamais.
func dayCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		h.ServeHTTP(w, r)
	})
}

// editorCSPValue : politique des pages de l'éditeur (aucun script ni style en ligne). Seule origine externe : les
// tuiles OpenStreetMap de la carte « Choisir sur la carte… » (web/geomap.js), chargées seulement à son ouverture.
const editorCSPValue = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob: https://tile.openstreetmap.org; " +
	"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func editorCSP(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", editorCSPValue)
		h.ServeHTTP(w, r)
	})
}

// jsonOnly refuse un corps qui n'est pas du JSON (pas de requête « simple » inter-origine).
func jsonOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			apiError(w, http.StatusUnsupportedMediaType, "Content-Type application/json requis")
			return
		}
		h(w, r)
	}
}

// guard applique, dans l'ordre : en-têtes de sécurité, contrôle de Host (toujours),
// jeton d'accès (écoute non-loopback), puis contrôle d'origine des requêtes d'écriture.
func (s *Server) guard(next http.Handler, hosts map[string]bool, port string, preview bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if !hosts[r.Host] {
			http.Error(w, i18n.T(i18n.WriterLang(w), "hôte non autorisé"), http.StatusForbidden)
			return
		}
		// retour de l'hébergeur (connexion OAuth) : dans le navigateur du système, sans le cookie de
		// l'éditeur ; protégé par son state (oauth_api.go)
		oauthBack := !preview && r.Method == http.MethodGet && r.URL.Path == oauthCallbackPath
		if s.token != "" && !oauthBack && !s.authorized(w, r, port) {
			return
		}
		if crossSiteRead(r) {
			http.Error(w, i18n.T(i18n.WriterLang(w), "requête d'un autre site refusée"), http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Origin doit valoir exactement schéma + hôte + port du serveur ; sans
			// Origin, seul Sec-Fetch-Site: same-origin est accepté.
			if o := r.Header.Get("Origin"); o != "" {
				if o != s.expectedOrigin(r, preview) {
					http.Error(w, i18n.T(i18n.WriterLang(w), "origine non autorisée"), http.StatusForbidden)
					return
				}
			} else if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
				http.Error(w, i18n.T(i18n.WriterLang(w), "origine absente"), http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// crossSiteRead : lecture lancée par une page d'un autre site (Sec-Fetch-Site: cross-site)
// autrement que par une navigation vers une page : image, script ou fetch posés par un site
// tiers, ou navigation vers l'API. Sur 127.0.0.1 sans jeton, ces requêtes déclencheraient
// constructions, PDF et réductions d'images (déni de service depuis n'importe quel site
// visité). L'éditeur et l'aperçu ne se chargent jamais d'un autre site (ils sont du même site
// l'un pour l'autre) ; un lien suivi depuis ailleurs (messagerie, retour OAuth) est une
// navigation, acceptée. Sans Sec-Fetch-Site (ancien navigateur, outil) : rien ne change.
func crossSiteRead(r *http.Request) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Header.Get("Sec-Fetch-Site") != "cross-site" {
		return false
	}
	return r.Header.Get("Sec-Fetch-Mode") != "navigate" || strings.HasPrefix(r.URL.Path, "/api/")
}

// authorized vérifie le jeton (cookie du port d'écoute). Une visite en GET avec
// ?token=… le dépose en cookie puis redirige vers un chemin du même site, sans
// jeton. Renvoie false si la réponse est faite.
func (s *Server) authorized(w http.ResponseWriter, r *http.Request, port string) bool {
	eq := func(v string) bool { return subtle.ConstantTimeCompare([]byte(v), []byte(s.token)) == 1 }
	if c, err := r.Cookie(tokenCookieName(port)); err == nil && eq(c.Value) {
		return true
	}
	if q := r.URL.Query(); r.Method == http.MethodGet && eq(q.Get("token")) {
		// Un seul jeton pour les deux écouteurs : le cookie est posé pour chacun
		// (nom propre au port), sans quoi le lien éditeur <-> aperçu redemanderait le jeton.
		seen := map[string]bool{}
		for _, p := range []string{port, s.editorPort, s.previewPort} {
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			// Secure impossible : l'éditeur est servi en http (loopback ou réseau de confiance).
			http.SetCookie(w, &http.Cookie{Name: tokenCookieName(p), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode}) //nolint:gosec // G124 : voir ci-dessus
		}
		q.Del("token")
		u := url.URL{Path: safeRedirectPath(r.URL.Path), RawQuery: q.Encode()}
		// Pas de redirection HTTP : le lien vient souvent d'une autre application (messagerie,
		// QR code) et le navigateur n'enverrait pas le cookie SameSite=Strict à la suite de cette
		// navigation. La page repart d'elle-même vers l'adresse sans jeton : navigation du même
		// site, le cookie suit.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		target := html.EscapeString(u.String())
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=` + target +
			`"><title>Croquis</title><p><a href="` + target + `">Ouvrir Croquis</a></p>`))
		return false
	}
	http.Error(w, i18n.T(i18n.WriterLang(w), "jeton d'accès manquant ou invalide (ouvrez l'adresse affichée au démarrage, avec ?token=…)"), http.StatusForbidden)
	return false
}

// safeRedirectPath ne renvoie qu'un chemin du même site : commence par un seul
// « / », sans « // », antislash, caractère de contrôle ni schéma ; sinon « / ».
func safeRedirectPath(p string) string {
	if p == "" || p[0] != '/' || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\x00\r\n\t") {
		return "/"
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}
	c := path.Clean(p)
	if strings.HasPrefix(c, "//") || c == "." {
		return "/"
	}
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/" // « /secteurs/ » doit rester un dossier
	}
	return c
}
