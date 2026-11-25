// Package editor implémente `topo serve` : aperçu du site avec rechargement
// automatique et éditeur de tracés (/edit).
package editor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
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
	"time"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

//go:embed web
var webFS embed.FS

// Options configure le serveur.
type Options struct {
	Dir  string // dossier du topo
	Addr string // adresse d'écoute (défaut 127.0.0.1:8080)
	PDF  bool   // reconstruire aussi le PDF (servi sur /topo.pdf)
	Logf func(format string, a ...any)
	// AllowExternalTheme autorise un thème situé hors du dossier du topo.
	AllowExternalTheme bool
	// AllowedHosts : noms d'hôte supplémentaires acceptés dans l'en-tête Host.
	AllowedHosts []string
	// TypstTimeout borne typst (0 : TOPO_TYPST_TIMEOUT ou 5 minutes).
	TypstTimeout time.Duration
	// Ready est appelé avec les adresses effectives de l'éditeur (API d'écriture) et
	// de l'aperçu (site, autre port donc autre origine), une fois l'écoute démarrée
	// et, pour une écoute non-loopback, le jeton d'accès à fournir (?token=…).
	Ready func(editorAddr, previewAddr, token string)
}

// Server est le serveur d'édition.
type Server struct {
	dir      string // dossier du topo (absolu)
	opts     Options
	cacheDir string
	logf     func(string, ...any)

	mu       sync.RWMutex
	siteDir  string
	gen      int
	buildErr string

	trigger chan struct{}
	done    chan struct{}
	wg      sync.WaitGroup

	subMu sync.Mutex
	subs  map[chan string]struct{}

	pdfMu   sync.Mutex
	pdfPath string

	prev previewState // aperçu PDF du brouillon (voir preview_api.go)

	allowedHosts map[string]bool // éditeur : jamais de requête avec un autre Host
	previewHosts map[string]bool // aperçu : idem
	editorPort   string          // ports d'écoute (l'aperçu et l'API n'ont pas la même origine)
	previewPort  string
	token        string   // non vide : écoute non-loopback, jeton exigé sur toute requête
	secMu        sync.Map // chemin du secteur -> *sync.Mutex
	// migMu : toute écriture (secteur, photo, site, topo, thème) tient le verrou
	// partagé du début à la fin, y compris la lecture du topo qui désigne ses
	// fichiers ; la conversion au format à sites (qui déplace ces fichiers) tient
	// le verrou exclusif. Une écriture ne vise donc jamais un fichier en cours de
	// déplacement : elle passe avant la conversion (et celle-ci la reprend) ou après.
	migMu sync.RWMutex
	cache *imgproc.Cache

	// cache de Topo + Theme : un chargement par serveur, invalidé à chaque écriture.
	loadMu      sync.Mutex
	cachedTopo  *model.Topo
	cachedTheme *theme.Theme

	// tailles de texte du thème, mises à chaque reconstruction :
	// /api/smooth est appelé à chaque déplacement de point et ne doit pas
	// recharger tout le topo (lecture des YAML, dimensions des images).
	textMu   sync.RWMutex
	textDefs *theme.Text
}

// themeText renvoie les tailles de texte du thème (depuis le cache du serveur).
func (s *Server) themeText() (theme.Text, error) {
	s.textMu.RLock()
	c := s.textDefs
	s.textMu.RUnlock()
	if c != nil {
		return *c, nil
	}
	_, th, err := s.loadTopo()
	if err != nil {
		return theme.Text{}, err
	}
	s.setThemeText(th.Text)
	return th.Text, nil
}

func (s *Server) setThemeText(t theme.Text) {
	s.textMu.Lock()
	s.textDefs = &t
	s.textMu.Unlock()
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
	m, _ := s.secMu.LoadOrStore(filepath.Clean(path), &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// shared enveloppe une route d'écriture : verrou partagé de migMu (voir ce champ).
func (s *Server) shared(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.migMu.RLock()
		defer s.migMu.RUnlock()
		h(w, r)
	}
}

// New prépare un serveur (sans écouter) ; Handler expose les routes.
func New(opts Options) (*Server, error) {
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	topoPath, err := safefs.Resolve(dir, dir, "topo.yaml")
	if err != nil {
		return nil, fmt.Errorf("%s ne contient pas de topo.yaml : %w", dir, err)
	}
	if st, err := os.Stat(topoPath); err != nil || st.IsDir() {
		return nil, fmt.Errorf("%s ne contient pas de topo.yaml", dir)
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	// Le cache vit dans le dossier de cache de l'utilisateur ; à défaut, sous
	// <topo>/build (jamais dans /tmp, partagé entre utilisateurs).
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
		dir:      dir,
		opts:     opts,
		logf:     logf,
		cacheDir: cacheDir,
		trigger:  make(chan struct{}, 1),
		done:     make(chan struct{}),
		subs:     map[chan string]struct{}{},
	}
	if err := os.MkdirAll(s.cacheDir, 0o755); err != nil {
		return nil, err
	}
	s.cache = &imgproc.Cache{Dir: filepath.Join(s.cacheDir, "img")}
	return s, nil
}

// Serve construit le site, écoute et surveille le dossier jusqu'à l'annulation de ctx.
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
	ln, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return err
	}
	defer func() { _ = s.cache.Close() }() // libère le dossier de cache à l'arrêt
	defer s.clearPreview()                 // les pages d'aperçu ne survivent pas au serveur
	// L'aperçu (le site, dont le JavaScript du thème) est servi sur un autre port que
	// l'éditeur : autre origine, donc ses scripts ne peuvent pas appeler l'API d'écriture.
	pln, err := listenPreview(ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		return err
	}
	s.setAllowedHosts(ln.Addr().String(), opts.AllowedHosts...)
	s.setPreviewHosts(pln.Addr().String(), opts.AllowedHosts...)
	if !isLoopback(ln.Addr().String()) {
		if s.token, err = newToken(); err != nil {
			_ = ln.Close()
			_ = pln.Close()
			return err
		}
		s.logf("attention : écoute sur %s, accessible hors de cette machine ; l'accès exige un jeton (ci-dessous) et l'éditeur écrit dans vos fichiers", ln.Addr())
	}
	s.trigger <- struct{}{} // construction initiale, en arrière-plan
	s.wg.Add(2)
	go func() { defer s.wg.Done(); s.watch(runCtx) }()
	go func() { defer s.wg.Done(); s.buildLoop(runCtx) }()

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
	close(s.done)
	sh, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(sh); err != nil {
		_ = srv.Close()
	}
	if err := psrv.Shutdown(sh); err != nil {
		_ = psrv.Close()
	}
	s.wg.Wait() // watch et constructions (Typst annulé par runCtx) terminés
	s.loadMu.Lock()
	if s.cachedTheme != nil {
		_ = s.cachedTheme.Close()
	}
	s.loadMu.Unlock()
	return serveErr
}

// listenPreview ouvre l'écouteur de l'aperçu : même hôte que l'éditeur, port
// suivant, ou un port libre choisi par le système si celui-là est pris.
func listenPreview(editorAddr string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(editorAddr)
	if err != nil {
		return nil, err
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

// Handler renvoie le routeur de l'éditeur (pages /edit, API d'écriture, médias).
// Le site lui-même n'y est pas servi : voir PreviewHandler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFS, "web")
	mux.HandleFunc("GET /_edit/belays.svg", handleBelaySprite)
	mux.Handle("GET /_edit/", http.StripPrefix("/_edit/", noCache(editorCSP(http.FileServerFS(web)))))
	page := func(w http.ResponseWriter, r *http.Request) {
		b, _ := fs.ReadFile(web, "edit.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", editorCSPValue)
		_, _ = w.Write(b)
	}
	mux.HandleFunc("GET /edit", page)
	mux.HandleFunc("GET /edit/{slug}", page)        // /edit/_topo, /edit/_theme ; ancien lien /edit/<secteur>
	mux.HandleFunc("GET /edit/{site}/{slug}", page) // secteur d'un site
	mux.HandleFunc("GET /edit/_site/{site}", page)  // page d'un site (« _site » : jamais un identifiant de site)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/edit", http.StatusSeeOther) })
	mux.HandleFunc("GET /api/topo", s.shared(s.handleTopo))
	mux.HandleFunc("GET /api/topo/meta", s.handleTopoMeta)
	mux.HandleFunc("POST /api/topo", jsonOnly(s.shared(s.handleTopoSave)))
	mux.HandleFunc("GET /api/topo/grading-impact", s.handleGradingImpact)
	mux.HandleFunc("POST /api/topo/upload", s.shared(s.handleTopoUpload))
	mux.HandleFunc("GET /api/theme", s.handleThemeGet)
	mux.HandleFunc("POST /api/theme", jsonOnly(s.shared(s.handleThemeSave)))
	mux.HandleFunc("GET /api/theme/font/{name}", s.handleThemeFont)
	mux.HandleFunc("GET /api/images", s.handleImages)
	mux.HandleFunc("GET /api/license", s.handleLicense)
	mux.HandleFunc("POST /api/markdown", jsonOnly(s.handleMarkdown))
	// secteurs : routes sans site (le slug doit être unique dans le topo) et routes d'un site
	for _, prefix := range []string{"/api", "/api/site/{site}"} {
		mux.HandleFunc("GET "+prefix+"/sector/{slug}", s.shared(s.handleSectorGet)) // lecture cohérente pendant une conversion
		mux.HandleFunc("POST "+prefix+"/sector/{slug}", jsonOnly(s.shared(s.handleSectorSave)))
		mux.HandleFunc("POST "+prefix+"/sector/{slug}/photo", s.shared(s.handlePhotoUpload))
		mux.HandleFunc("POST "+prefix+"/sector/{slug}/delete", jsonOnly(s.shared(s.handleSectorDelete)))
		mux.HandleFunc("POST "+prefix+"/sectors", jsonOnly(s.shared(s.handleSectorCreate)))
		mux.HandleFunc("POST "+prefix+"/sectors/order", jsonOnly(s.shared(s.handleSectorOrder)))
	}
	// sites
	mux.HandleFunc("GET /api/sites", s.handleSites)
	mux.HandleFunc("POST /api/sites", jsonOnly(s.shared(s.handleSiteCreate)))
	mux.HandleFunc("POST /api/sites/order", jsonOnly(s.shared(s.handleSiteOrder)))
	mux.HandleFunc("GET /api/site/{site}", s.handleSiteGet)
	mux.HandleFunc("POST /api/site/{site}", jsonOnly(s.shared(s.handleSiteSave)))
	mux.HandleFunc("POST /api/site/{site}/delete", jsonOnly(s.shared(s.handleSiteDelete)))
	mux.HandleFunc("POST /api/migrate", jsonOnly(s.handleMigrate))
	mux.HandleFunc("POST /api/smooth", jsonOnly(s.handleSmooth))
	mux.HandleFunc("POST /api/simplify", jsonOnly(s.handleSimplify))
	mux.HandleFunc("GET /api/grade", s.handleGrade)
	mux.HandleFunc("GET /media/{path...}", s.handleMedia)
	mux.HandleFunc("POST /api/preview", jsonOnly(s.handlePreview))
	mux.HandleFunc("GET /api/preview/{id}/{name}", s.handlePreviewImage)
	return s.guard(mux, s.allowedHosts, s.editorPort)
}

// PreviewHandler renvoie le routeur de l'aperçu : le site généré (avec le
// JavaScript du thème), le rechargement automatique et le PDF, en lecture
// seule. Il tourne sur un autre port que l'éditeur, donc sur une autre origine :
// une page ou un script du site ne peut pas appeler l'API d'écriture (l'en-tête
// Origin de ses requêtes est refusé par l'éditeur, et ses lectures sont bloquées
// par le navigateur faute d'en-têtes CORS).
func (s *Server) PreviewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_events", s.handleEvents)
	mux.HandleFunc("GET /_reload.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(s.reloadScript()))
	})
	mux.HandleFunc("GET /topo.pdf", s.handlePDF)
	mux.HandleFunc("GET /", s.handleSite)
	return s.guard(mux, s.previewHosts, s.previewPort)
}

// handleBelaySprite sert les symboles de relais (internal/belay), les mêmes que
// ceux du site : l'éditeur les pose par <use href="/_edit/belays.svg#bel-…">.
func handleBelaySprite(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", editorCSPValue)
	_, _ = w.Write([]byte(belay.SpriteSVG()))
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// editorCSPValue : politique des pages de l'éditeur (aucun script ni style en ligne).
const editorCSPValue = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; " +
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
func (s *Server) guard(next http.Handler, hosts map[string]bool, port string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if !hosts[r.Host] {
			http.Error(w, "hôte non autorisé", http.StatusForbidden)
			return
		}
		if s.token != "" && !s.authorized(w, r, port) {
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Origin doit valoir exactement schéma + hôte + port du serveur ; sans
			// Origin, seul Sec-Fetch-Site: same-origin est accepté.
			if o := r.Header.Get("Origin"); o != "" {
				if o != "http://"+r.Host {
					http.Error(w, "origine non autorisée", http.StatusForbidden)
					return
				}
			} else if r.Header.Get("Sec-Fetch-Site") != "same-origin" {
				http.Error(w, "origine absente", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
			http.SetCookie(w, &http.Cookie{Name: tokenCookieName(p), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		q.Del("token")
		u := url.URL{Path: safeRedirectPath(r.URL.Path), RawQuery: q.Encode()}
		http.Redirect(w, r, u.String(), http.StatusSeeOther)
		return false
	}
	http.Error(w, "jeton d'accès manquant ou invalide (ouvrez l'adresse affichée au démarrage, avec ?token=…)", http.StatusForbidden)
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

// ---- construction et surveillance ----

// invalidateLoad décharge le cache Topo/Theme (et ferme le thème chargé).
func (s *Server) invalidateLoad() {
	s.loadMu.Lock()
	if s.cachedTheme != nil {
		_ = s.cachedTheme.Close()
	}
	s.cachedTopo = nil
	s.cachedTheme = nil
	s.loadMu.Unlock()
}

// loadTopo charge le topo et son thème, depuis le cache du serveur jusqu'à un
// écriture (invalidation explicite) ; le dernier thème chargé reste la propriété
// du serveur, il n'est pas partagé avec l'appelant.
func (s *Server) loadTopo() (*model.Topo, *theme.Theme, error) {
	s.loadMu.Lock()
	if s.cachedTopo != nil && s.cachedTheme != nil {
		t, th := s.cachedTopo, s.cachedTheme
		s.loadMu.Unlock()
		return t, th, nil
	}
	s.loadMu.Unlock()
	t, err := model.Load(s.dir)
	if err != nil {
		return nil, nil, err
	}
	th, err := theme.Load(t.Dir, t.Theme, s.opts.AllowExternalTheme)
	if err != nil {
		return nil, nil, err
	}
	s.loadMu.Lock()
	if s.cachedTopo != nil && s.cachedTheme != nil {
		_ = th.Close()
		t, th = s.cachedTopo, s.cachedTheme
	} else {
		if s.cachedTheme != nil {
			_ = s.cachedTheme.Close()
		}
		s.cachedTopo = t
		s.cachedTheme = th
	}
	s.loadMu.Unlock()
	return t, th, nil
}

// previewIssues renvoie les erreurs bloquantes pour l'aperçu. Un tracé de
// moins de 2 points (brouillon en cours d'édition) n'en est pas une : le
// rendu l'ignore. Les images de référence ne servent qu'à l'éditeur : un
// problème à leur sujet ne bloque pas l'aperçu.
func previewIssues(t *model.Topo) []model.Issue {
	var out []model.Issue
	for _, is := range t.Check() {
		if is.Warning || is.Code == model.IssueCodeLinePoints || is.Code == model.IssueCodeReference {
			continue
		}
		out = append(out, is)
	}
	return out
}

func (s *Server) rebuild(ctx context.Context) error {
	err := s.rebuildSite(ctx)
	s.mu.Lock()
	if err != nil {
		s.buildErr = err.Error()
	} else {
		s.buildErr = ""
	}
	s.mu.Unlock()
	if err != nil {
		s.broadcast("error")
		return err
	}
	s.broadcast("reload")
	return nil
}

func (s *Server) rebuildSite(ctx context.Context) error {
	t, th, err := s.loadTopo()
	if err != nil {
		return err
	}
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	s.setThemeText(th.Text) // le thème a pu changer : on rafraîchit le cache
	if issues := previewIssues(t); len(issues) > 0 {
		return fmt.Errorf("topo invalide : %s", issues[0])
	}
	s.mu.Lock()
	s.gen++
	out := filepath.Join(s.cacheDir, fmt.Sprintf("site-%d", s.gen))
	s.mu.Unlock()
	rc := &render.Context{
		Topo: t, Theme: th, OutDir: out,
		Cache: s.cache,
		Logf:  func(string, ...any) {},
	}
	start := time.Now()
	// le cache d'aperçu appartient à topo (anciennes versions : sans marqueur)
	if err := safefs.Adopt(out); err != nil {
		return err
	}
	if err := (site.Renderer{}).Render(ctx, rc); err != nil {
		_ = os.RemoveAll(out)
		return err
	}
	s.mu.Lock()
	old := s.siteDir
	s.siteDir = out
	s.mu.Unlock()
	if old != "" {
		// laisse le temps aux requêtes en cours (une minuterie par reconstruction)
		time.AfterFunc(5*time.Second, func() { _ = os.RemoveAll(old) })
	}
	s.logf("site reconstruit en %s", time.Since(start).Round(time.Millisecond))
	return nil
}

func (s *Server) rebuildPDF(ctx context.Context) {
	s.pdfMu.Lock()
	defer s.pdfMu.Unlock()
	t, th, err := s.loadTopo()
	if err != nil {
		return
	}
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	if issues := previewIssues(t); len(issues) > 0 {
		return
	}
	rc := &render.Context{
		Topo: t, Theme: th, OutDir: filepath.Join(s.cacheDir, "pdf"),
		Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		Logf: func(string, ...any) {},
	}
	start := time.Now()
	if err := safefs.Adopt(rc.OutDir); err != nil {
		s.logf("PDF : %v", err)
		return
	}
	if err := (pdf.Renderer{}).Render(ctx, rc); err != nil {
		s.logf("PDF : %v", err)
		return
	}
	s.mu.Lock()
	s.pdfPath = filepath.Join(rc.OutDir, t.Slug+".pdf")
	s.mu.Unlock()
	s.logf("PDF reconstruit en %s", time.Since(start).Round(time.Millisecond))
}

func (s *Server) buildLoop(ctx context.Context) {
	if s.opts.PDF {
		s.rebuildPDF(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.trigger:
		}
		select { // regroupe les écritures successives
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
		select {
		case <-s.trigger:
		default:
		}
		if err := s.rebuild(ctx); err != nil {
			s.logf("construction : %v", err)
		}
		if s.opts.PDF {
			s.rebuildPDF(ctx)
		}
	}
}

// signature décrit l'état des fichiers surveillés.
func (s *Server) signature() map[string]string {
	sig := map[string]string{}
	_ = filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != s.dir && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p == filepath.Join(s.dir, "build") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".bak") || strings.HasSuffix(name, ".tmp") {
			return nil
		}
		if info, err := d.Info(); err == nil {
			sig[p] = fmt.Sprintf("%d/%d", info.ModTime().UnixNano(), info.Size())
		}
		return nil
	})
	return sig
}

func (s *Server) watch(ctx context.Context) {
	prev := s.signature()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		cur := s.signature()
		if !sameSig(prev, cur) {
			prev = cur
			s.invalidateLoad()
			select {
			case s.trigger <- struct{}{}:
			default:
			}
		}
	}
}

func sameSig(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// ---- événements (rechargement automatique) ----

func (s *Server) broadcast(msg string) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for c := range s.subs {
		select {
		case c <- msg:
		default:
		}
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "flux non supporté", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan string, 4)
	s.subMu.Lock()
	if len(s.subs) >= maxSubscribers {
		s.subMu.Unlock()
		http.Error(w, "trop de connexions", http.StatusServiceUnavailable)
		return
	}
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()
	if _, err := fmt.Fprint(w, "retry: 1000\n\n"); err != nil {
		return
	}
	fl.Flush()
	ka := time.NewTicker(20 * time.Second)
	defer ka.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case m := <-ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", m); err != nil {
				return // client déconnecté
			}
			fl.Flush()
		case <-ka.C:
			if _, err := fmt.Fprint(w, ": ka\n\n"); err != nil {
				return // client déconnecté
			}
			fl.Flush()
		}
	}
}

// ---- site, PDF, médias ----

// reloadSnippet charge le script de rechargement automatique ; il est servi sur
// /_reload.js (pas de script en ligne : les pages du site ont une CSP stricte).
const reloadSnippet = `<script src="/_reload.js"></script>`

// reloadScript : EventSource vers l'aperçu (même origine) et lien « Éditer » vers
// l'éditeur, qui est sur un autre port. Le lien ouvre ce qu'affiche la page :
//   - /<site>/<secteur>.html (plusieurs sites) -> /edit/<site>/<secteur> ;
//   - /<site>/index.html (page d'un site)       -> /edit/_site/<site> ;
//   - /secteurs/<secteur>.html (un seul site)   -> /edit/<secteur> (l'éditeur retrouve le site) ;
//   - ailleurs                                   -> /edit.
func (s *Server) reloadScript() string {
	return `(function(){try{var es=new EventSource('/_events');es.onmessage=function(e){if(e.data==='reload')location.reload()};` +
		`var p=location.pathname,e='/edit',m;` +
		`if(m=p.match(/^\/secteurs\/([^\/]+)\.html$/))e+='/'+m[1];` +
		`else if(m=p.match(/^\/([^\/]+)\/index\.html$/))e+='/_site/'+m[1];` +
		`else if(m=p.match(/^\/([^\/]+)\/([^\/]+)\.html$/))e+='/'+m[1]+'/'+m[2];` +
		`var a=document.createElement('a');` +
		`a.href=location.protocol+'//'+location.hostname+':` + s.editorPort + `'+e;a.textContent='✎ Éditer';a.rel='noopener';` +
		`a.style.cssText='position:fixed;right:12px;bottom:12px;z-index:99;background:#1f6fb5;color:#fff;padding:6px 12px;border-radius:999px;font:600 13px system-ui,sans-serif;text-decoration:none;box-shadow:0 2px 8px rgba(0,0,0,.3)';` +
		`document.addEventListener('DOMContentLoaded',function(){document.body.appendChild(a)})}catch(e){}})()`
}

func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	root, berr := s.siteDir, s.buildErr
	s.mu.RUnlock()
	if root == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if berr != "" {
			_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Erreur</title><body style=\"font-family:system-ui\"><h1>Le site n'a pas pu être construit</h1><pre>%s</pre>%s</body>", html.EscapeString(berr), reloadSnippet)
		} else {
			_, _ = fmt.Fprint(w, "<!doctype html><meta charset=utf-8><meta http-equiv=refresh content=1><title>Construction…</title><body style=\"font-family:system-ui\">Construction du site en cours…</body>")
		}
		return
	}
	p := r.URL.Path
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	full, err := SafeJoin(root, strings.TrimPrefix(p, "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if st, err := os.Stat(full); err == nil && st.IsDir() {
		http.Redirect(w, r, strings.TrimSuffix(r.URL.Path, "/")+"/", http.StatusMovedPermanently)
		return
	}
	if strings.HasSuffix(full, ".html") {
		b, err := os.ReadFile(full)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		doc := string(b)
		if i := strings.LastIndex(doc, "</body>"); i >= 0 {
			doc = doc[:i] + reloadSnippet + doc[i:]
		} else {
			doc += reloadSnippet
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(doc))
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

func (s *Server) handlePDF(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	p := s.pdfPath
	s.mu.RUnlock()
	if p == "" {
		msg := "PDF non disponible (lancez `topo serve --pdf`, typst requis)."
		http.Error(w, msg, http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

// handleMedia sert une image du topo (chemin relatif au dossier du topo).
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if !model.IsRaster(rel) {
		http.NotFound(w, r)
		return
	}
	full, err := SafeJoin(s.dir, rel)
	if err != nil {
		http.Error(w, "chemin refusé", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	// ?w=N : vignette JPEG (cache d'images, plafonds de pixels vérifiés avant décodage),
	// pour les grilles de choix d'image de l'éditeur.
	if ws := r.URL.Query().Get("w"); ws != "" {
		n, err := strconv.Atoi(ws)
		if err != nil || n < 32 || n > 1600 {
			http.Error(w, "largeur invalide", http.StatusBadRequest)
			return
		}
		v, err := s.cache.Resize(full, n, 75)
		if err != nil {
			http.Error(w, "vignette impossible", http.StatusUnprocessableEntity)
			return
		}
		http.ServeFile(w, r, v.Path)
		return
	}
	http.ServeFile(w, r, full)
}

var errNotFound = errors.New("introuvable")
