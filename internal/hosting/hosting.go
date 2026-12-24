// Package hosting : le service hébergé de croquis-host (docs/hebergement.md). Un seul
// serveur HTTP aiguille par l'en-tête Host :
//
//   - <base>                 : comptes (connexion, invitation, mot de passe, liste des espaces) ;
//   - <espace>.<base>        : l'éditeur de l'espace (editor.Start), derrière la session ;
//   - <espace>--pages.<base> : l'aperçu web de l'espace (autre origine que l'éditeur).
//
// La session (cookie du domaine de base) identifie le compte ; l'Authorizer de chaque
// espace décide de chaque route d'après ses rôles (auth.Allow). Les éditeurs sont
// créés à la première visite d'un espace, sur un miroir local synchronisé (mount).
// Réservé à cmd/croquis-host.
package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"golang.org/x/sync/singleflight"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/mirror"
	"github.com/puppetmaster/topos/internal/store/mount"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Config : réglages du service.
type Config struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store // nil : binaires en base
	// BaseURL : adresse publique (« https://topos.example ») ; les espaces sont ses sous-domaines.
	BaseURL string
	// CacheDir : dossier des miroirs (un sous-dossier par espace).
	CacheDir string
	// SitesURL : adresse des sites publiés (« https://sites.topos.example ») ; vide : ceux-ci
	// sont servis sur BaseURL/<espace>/<topo>/ dans un bac à sable (même origine que les comptes).
	SitesURL string
	// Mailer : envoi des invitations et des liens de mot de passe ; nil : liens affichés.
	Mailer  Mailer
	Version string
	// MetricsToken : jeton de /metrics (en-tête Authorization: Bearer …) ; vide : /metrics désactivé.
	MetricsToken string
	Logf         func(format string, a ...any)
	// IdleSpaceTTL : un espace ouvert sur cette instance et sans requête depuis ce délai est
	// refermé (éditeur, goroutines, miroir) ; 0 : 30 minutes. Il se rouvre à la demande suivante.
	IdleSpaceTTL time.Duration
	// RevisionsKeep, RevisionsMaxAge : élagage de l'historique (voir PruneRevisions) ; 0 : 30
	// révisions par document, 30 jours.
	RevisionsKeep   int
	RevisionsMaxAge time.Duration
}

// Host : le service.
type Host struct {
	cfg      Config
	auth     *auth.Service
	base     *url.URL
	sites    *url.URL // nil : sites sur la base
	jobs     *river.Client[pgx.Tx]
	stopJobs func()
	images   *imgproc.Cache
	ctx      context.Context
	cancel   context.CancelFunc

	mu  sync.Mutex
	wss map[string]*space // par slug

	// ouvertures en cours (une par espace, sans tenir mu) et échecs récents (voir space)
	opening singleflight.Group
	failed  map[string]openFailure

	// échecs de connexion récents, par adresse IP et par adresse e-mail (voir login)
	loginIP, loginEmail *auth.Limiter
	// demandes récentes sur les pages qui coûtent (argon2id, e-mails, lignes en base) :
	// réinitialisation et invitation par adresse IP, « mot de passe oublié » par IP et par compte.
	// Compteurs en mémoire, propres à chaque instance (voir docs/hebergement.md § 9).
	resetIP, inviteIP, forgotIP, forgotEmail *auth.Limiter
}

// Limites des échecs de connexion sur loginWindow : par adresse IP (plusieurs personnes
// derrière une même box) et par compte (un mot de passe deviné depuis mille adresses).
const (
	loginWindow   = 15 * time.Minute
	loginMaxIP    = 30
	loginMaxEmail = 10

	// pages à coût : demandes (réussies ou non) par fenêtre
	costWindow     = 15 * time.Minute
	resetMaxIP     = 20 // POST /compte/mot-de-passe et /invitation, par adresse IP
	forgotMaxIP    = 10 // POST /mot-de-passe-oublie, par adresse IP
	forgotMaxEmail = 3  // POST /mot-de-passe-oublie, par adresse e-mail (pas d'inondation d'un compte)

	// purgeEvery : période de suppression des jetons expirés (liens, invitations, sessions)
	purgeEvery = time.Hour
)

// space : un espace ouvert sur cette instance.
type space struct {
	id, slug, name string
	bus            *presenceBus
	mirror         *mirror.Mirror
	ed             *editor.Server
	editorH        http.Handler
	previewH       http.Handler
	unmount        func()

	// busy : requêtes en cours ; last : dernière activité (ns). Lus et posés sous Host.mu
	// pour l'éviction (reapIdle), jamais refermé tant que busy > 0.
	busy int
	last time.Time
}

// openFailure : l'ouverture d'un espace a échoué il y a peu ; la même erreur est renvoyée
// pendant openRetry, au lieu de refaire (et de bloquer) une synchronisation qui échouera encore.
type openFailure struct {
	err error
	at  time.Time
}

const openRetry = 5 * time.Second

// SessionCookie : nom du cookie de session (domaine de base et ses sous-domaines).
const SessionCookie = "topo_session"

// New prépare le service (rien n'écoute : Host est un http.Handler).
func New(ctx context.Context, cfg Config) (*Host, error) {
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return nil, i18n.New("adresse publique invalide (https://domaine)")
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Blobs == nil {
		cfg.Blobs = pgstore.NewBlobs(cfg.Pool) // sans stockage objet : binaires et sites en base
	}
	var sites *url.URL
	if cfg.SitesURL != "" {
		s, err := url.Parse(strings.TrimRight(cfg.SitesURL, "/"))
		if err != nil || (s.Scheme != "http" && s.Scheme != "https") || s.Host == "" || s.Path != "" || s.Host == u.Host {
			return nil, i18n.New("adresse des sites invalide (https://domaine, distinct de l'adresse du service)")
		}
		sites = s
	}
	c, cancel := context.WithCancel(ctx)
	h := &Host{cfg: cfg, auth: auth.New(cfg.Pool), base: u, sites: sites, ctx: c, cancel: cancel, wss: map[string]*space{}, failed: map[string]openFailure{},
		loginIP: auth.NewLimiter(loginMaxIP, loginWindow), loginEmail: auth.NewLimiter(loginMaxEmail, loginWindow),
		resetIP: auth.NewLimiter(resetMaxIP, costWindow), inviteIP: auth.NewLimiter(resetMaxIP, costWindow),
		forgotIP: auth.NewLimiter(forgotMaxIP, costWindow), forgotEmail: auth.NewLimiter(forgotMaxEmail, costWindow),
		images: &imgproc.Cache{Dir: filepath.Join(cfg.CacheDir, "images")}}
	go h.reapLoop()
	go h.purgeLoop()
	return h, nil
}

// purgeLoop supprime périodiquement les jetons morts jusqu'à l'arrêt du service.
func (h *Host) purgeLoop() {
	t := time.NewTicker(purgeEvery)
	defer t.Stop()
	for {
		if n, err := h.auth.Purge(h.ctx); err != nil && h.ctx.Err() == nil {
			h.cfg.Logf("purge des jetons : %v", err)
		} else if n > 0 {
			h.cfg.Logf("purge des jetons : %d supprimés", n)
		}
		select {
		case <-h.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tooMany répond 429 (avec Retry-After) à une page à coût trop sollicitée.
func (h *Host) tooMany(w http.ResponseWriter, r *http.Request, title, tpl string, data map[string]any) {
	w.Header().Set("Retry-After", strconv.Itoa(int(costWindow/time.Second)))
	data["Error"] = auth.ErrTooManyRequests
	h.page(w, r, http.StatusTooManyRequests, title, tpl, data)
}

// Auth : le service des comptes.
func (h *Host) Auth() *auth.Service { return h.auth }

// Close arrête les éditeurs ouverts.
func (h *Host) Close() {
	if h.stopJobs != nil {
		h.stopJobs()
	}
	h.cancel()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.wss {
		s.ed.Close()
		s.unmount()
	}
	h.wss = map[string]*space{}
	_ = h.images.Close()
}

// origin : origine publique d'un hôte du service (sous-domaine sub de la base, ou la base).
func (h *Host) origin(sub string) string {
	if sub == "" {
		return h.base.Scheme + "://" + h.base.Host
	}
	return h.base.Scheme + "://" + sub + "." + h.base.Host
}

// route : ce que désigne l'hôte d'une requête.
func (h *Host) route(host string) (slug string, pages, ok bool) {
	if host == h.base.Host {
		return "", false, true
	}
	sub, found := strings.CutSuffix(host, "."+h.base.Host)
	if !found || sub == "" || strings.Contains(sub, ".") {
		return "", false, false
	}
	if s, p := strings.CutSuffix(sub, "--pages"); p {
		return s, true, s != ""
	}
	return sub, false, true
}

// isLoopback : hôte local sans nom de service (localhost, 127.0.0.1, [::1], port compris).
func isLoopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// clientIP : adresse de la personne qui fait la requête. Derrière le frontal (Caddy, sur
// cette machine ou sur le réseau privé des conteneurs), c'est la dernière adresse de
// X-Forwarded-For, celle qu'il a ajoutée ; sinon, l'adresse de la connexion. Un client
// direct ne peut donc pas choisir son adresse (son en-tête n'est pas lu).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsLoopback() || peer.IsPrivate()) {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff[len(xff)-1], ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	return host
}

// ServeHTTP aiguille par hôte.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path { // quel que soit l'hôte : appelés par le conteneur et par le frontal (Caddy)
	case "/sante":
		h.health(w, r)
		return
	case "/tls/permis":
		h.tlsAsk(w, r)
		return
	}
	if h.sites != nil && r.Host == h.sites.Host {
		h.servePublishedPath(w, r) // sites publiés, sur leur propre origine
		return
	}
	slug, pages, ok := h.route(r.Host)
	if !ok {
		if ws, topo, ok := h.domainSite(r.Context(), r.Host); ok { // domaine propre d'un topo
			h.serveSite(w, r, ws, topo, strings.TrimPrefix(r.URL.Path, "/"))
			return
		}
		if isLoopback(r.Host) && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			// http://localhost:8080 en développement : vers l'adresse du service
			http.Redirect(w, r, h.origin("")+r.URL.RequestURI(), http.StatusFound) //nolint:gosec // G710 : origine fixe (TOPO_HOST_URL), seul le chemin vient de la requête
			return
		}
		http.Error(w, i18n.R(r, "hôte inconnu"), http.StatusNotFound)
		return
	}
	if slug == "" {
		h.accounts(w, r)
		return
	}
	u, err := h.user(r)
	if err != nil {
		h.needLogin(w, r)
		return
	}
	wsID, wsName, err := h.auth.WorkspaceID(r.Context(), slug)
	if errors.Is(err, pgstore.ErrNoWorkspace) || errors.Is(err, auth.ErrNotFound) {
		http.Error(w, i18n.R(r, "espace inconnu"), http.StatusNotFound)
		return
	}
	if err != nil {
		h.cfg.Logf("espace %s : %v", slug, err)
		http.Error(w, i18n.R(r, "espace indisponible"), http.StatusServiceUnavailable)
		return
	}
	grants, err := h.auth.Grants(r.Context(), u.ID, wsID)
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	if !u.ServiceAdmin && len(grants) == 0 {
		h.page(w, r, http.StatusForbidden, i18n.K("Accès refusé"), tplMessage, map[string]any{
			"Text": i18n.Errorf("Votre compte (%s) n'est pas membre de l'espace « %s ».", u.Email, wsName), "Back": h.origin("")})
		return
	}
	sp, release, err := h.space(slug)
	if errors.Is(err, pgstore.ErrNoWorkspace) || errors.Is(err, auth.ErrNotFound) {
		http.Error(w, i18n.R(r, "espace inconnu"), http.StatusNotFound)
		return
	}
	if err != nil {
		h.cfg.Logf("espace %s : %v", slug, err)
		http.Error(w, i18n.R(r, "espace indisponible"), http.StatusServiceUnavailable)
		return
	}
	defer release()
	r = r.WithContext(withViewer(r.Context(), viewer{user: u, grants: grants, ws: sp}))
	if pages {
		sp.previewH.ServeHTTP(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/_membres") {
		h.members(w, r)
		return
	}
	sp.editorH.ServeHTTP(w, r)
}

// user : le compte de la session de la requête.
func (h *Host) user(r *http.Request) (auth.User, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return auth.User{}, auth.ErrNoSession
	}
	return h.auth.Session(r.Context(), c.Value)
}

// needLogin : page → connexion (puis retour) ; API → 401.
func (h *Host) needLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"session expirée : reconnectez-vous"}`))
		return
	}
	next := h.base.Scheme + "://" + r.Host + r.URL.RequestURI()
	http.Redirect(w, r, h.origin("")+"/connexion?suite="+url.QueryEscape(next), http.StatusSeeOther)
}

// safeNext : adresse de retour après connexion, limitée au service (base et sous-domaines).
func (h *Host) safeNext(next string) string {
	u, err := url.Parse(next)
	if err != nil || u.Scheme != h.base.Scheme || u.User != nil {
		return h.origin("") + "/"
	}
	if _, _, ok := h.route(u.Host); !ok {
		return h.origin("") + "/"
	}
	return u.String()
}

// space : l'espace slug, ouvert à la première demande (miroir synchronisé, éditeur). L'espace
// reste ouvert tant que release n'est pas appelée (fin de la requête) : il n'est jamais refermé
// pour inactivité pendant ce temps. L'ouverture d'un espace (base, synchronisation du miroir :
// jusqu'à 2 minutes) ne bloque ni les autres espaces, ni la même ouverture demandée deux
// fois (une seule, partagée) ; un échec est gardé quelques secondes.
func (h *Host) space(slug string) (sp *space, release func(), err error) {
	for range 3 {
		h.mu.Lock()
		if s, ok := h.wss[slug]; ok {
			s.busy++
			h.mu.Unlock()
			return s, func() { h.release(s) }, nil
		}
		if f, ok := h.failed[slug]; ok {
			if time.Since(f.at) < openRetry {
				h.mu.Unlock()
				return nil, nil, f.err
			}
			delete(h.failed, slug)
		}
		h.mu.Unlock()
		if _, err, _ := h.opening.Do(slug, func() (any, error) {
			if err := h.openSpace(slug); err != nil {
				h.mu.Lock()
				h.failed[slug] = openFailure{err: err, at: time.Now()}
				h.mu.Unlock()
				return nil, err
			}
			return nil, nil
		}); err != nil {
			return nil, nil, err
		}
		// l'espace ouvert est pris sous mu à la boucle suivante (refermé entre-temps : on le rouvre)
	}
	return nil, nil, i18n.New("espace indisponible : ouverture interrompue")
}

func (h *Host) release(s *space) {
	h.mu.Lock()
	s.busy--
	s.last = time.Now()
	h.mu.Unlock()
}

// openSpace ouvre l'espace slug et l'inscrit dans h.wss (sans tenir h.mu pendant l'ouverture).
func (h *Host) openSpace(slug string) error {
	ctx, cancel := context.WithTimeout(h.ctx, 2*time.Minute)
	defer cancel()
	st, err := pgstore.Open(ctx, h.cfg.Pool, slug, h.cfg.Blobs)
	if err != nil {
		return err
	}
	_, name, err := h.auth.WorkspaceID(ctx, slug)
	if err != nil {
		return err
	}
	m, err := mirror.New(st, filepath.Join(h.cfg.CacheDir, "workspaces", slug))
	if err != nil {
		return err
	}
	if _, err := m.Sync(ctx); err != nil {
		return i18n.Errorf("synchronisation : %w", err)
	}
	unmount, err := mount.Mount(m.Dir, m)
	if err != nil {
		return err
	}
	sp := &space{id: st.ID(), slug: slug, name: name, mirror: m, unmount: unmount, bus: &presenceBus{pool: h.cfg.Pool, ws: st.ID()}, last: time.Now()}
	ed, err := editor.Start(h.ctx, editor.Options{
		Dir: m.Dir, Version: "host-" + h.cfg.Version, BuildQuiet: 5 * time.Second, AutoVersion: -1,
		Authorizer: authorizer{}, Logf: h.cfg.Logf, Identify: identify, Presence: sp.bus, Publisher: publisher{h},
		Hosted: &editor.Hosted{EditorOrigin: h.origin(slug), PreviewOrigin: h.origin(slug + "--pages"),
			Home: h.origin("") + "/", Members: h.origin(slug) + "/_membres"},
		Switcher: switcher{h, slug},
	})
	if err != nil {
		unmount()
		return err
	}
	sp.ed, sp.editorH, sp.previewH = ed, ed.Handler(), ed.PreviewHandler()
	h.mu.Lock()
	h.wss[slug] = sp
	h.mu.Unlock()
	return nil
}

// reapIdle referme les espaces sans requête en cours ni activité depuis ttl (libère l'éditeur, ses
// goroutines et le montage du miroir ; le dossier du miroir reste dans le cache) et renvoie leur nombre.
func (h *Host) reapIdle(ttl time.Duration) int {
	h.mu.Lock()
	var gone []*space
	for slug, s := range h.wss {
		if s.busy == 0 && time.Since(s.last) >= ttl {
			delete(h.wss, slug)
			gone = append(gone, s)
		}
	}
	h.mu.Unlock()
	for _, s := range gone {
		s.ed.Close()
		s.unmount()
	}
	return len(gone)
}

// reapLoop : éviction périodique des espaces inactifs, jusqu'à l'arrêt du service.
func (h *Host) reapLoop() {
	ttl := h.cfg.IdleSpaceTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	t := time.NewTicker(max(ttl/4, time.Second))
	defer t.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-t.C:
			func() {
				defer h.recoverTask("éviction des espaces")
				if n := h.reapIdle(ttl); n > 0 {
					h.cfg.Logf("%d espace(s) inactif(s) refermé(s)", n)
				}
			}()
		}
	}
}

// recoverTask : à différer en tête d'une goroutine de fond. Une panique (un rendu qui échoue,
// une donnée inattendue) est journalisée au lieu de faire tomber tout le service.
func (h *Host) recoverTask(task string) {
	if r := recover(); r != nil {
		h.cfg.Logf("panique dans %s : %v\n%s", task, r, debug.Stack())
	}
}

// Follow suit les écritures des autres instances (NOTIFY) et resynchronise le miroir
// des espaces ouverts ici (au plus une synchro par espace toutes les 200 ms) ;
// reconnexion après une coupure. Bloque jusqu'à l'arrêt.
func (h *Host) Follow(ctx context.Context) {
	var mu sync.Mutex
	pending := map[string]bool{} // "" : tous les espaces ouverts
	sync1 := func(sp *space) {
		if _, err := sp.mirror.Sync(ctx); err != nil && ctx.Err() == nil {
			h.cfg.Logf("synchronisation de %s : %v", sp.slug, err)
		}
	}
	resync := func(wsID string) {
		mu.Lock()
		defer mu.Unlock()
		if pending[wsID] {
			return
		}
		pending[wsID] = true
		time.AfterFunc(200*time.Millisecond, func() {
			defer h.recoverTask("synchronisation des espaces")
			mu.Lock()
			delete(pending, wsID)
			mu.Unlock()
			h.mu.Lock()
			var todo []*space
			for _, s := range h.wss {
				if wsID == "" || s.id == wsID {
					todo = append(todo, s)
				}
			}
			h.mu.Unlock()
			for _, s := range todo {
				sync1(s)
			}
		})
	}
	presence := func(payload string) {
		var m presenceMsg
		if json.Unmarshal([]byte(payload), &m) != nil {
			return
		}
		h.mu.Lock()
		var bus *presenceBus
		for _, s := range h.wss {
			if s.id == m.WS {
				bus = s.bus
			}
		}
		h.mu.Unlock()
		if bus != nil {
			bus.deliver(m.Update)
		}
	}
	for ctx.Err() == nil {
		err := listen(ctx, h.cfg.Pool, func(channel, payload string) {
			defer h.recoverTask("notification " + channel)
			switch channel {
			case pgstore.Channel:
				var n pgstore.Notice
				if json.Unmarshal([]byte(payload), &n) == nil {
					resync(n.Workspace)
				}
			case presenceChannel:
				presence(payload)
			}
		})
		if ctx.Err() != nil {
			return
		}
		h.cfg.Logf("écoute des modifications interrompue, reprise : %v", err)
		resync("") // ce qui a pu être manqué
		time.Sleep(2 * time.Second)
	}
}

// ---- compte de la requête et autorisation ----

type viewer struct {
	user   auth.User
	grants []auth.Grant
	ws     *space
}

type viewerKey struct{}

func withViewer(ctx context.Context, v viewer) context.Context {
	return context.WithValue(ctx, viewerKey{}, v)
}

func viewerOf(r *http.Request) (viewer, bool) {
	v, ok := r.Context().Value(viewerKey{}).(viewer)
	return v, ok
}

// authorizer : la décision de l'éditeur d'après les rôles du compte (auth.Allow).
type authorizer struct{}

func (authorizer) Allow(r *http.Request, a editor.Access) bool {
	v, ok := viewerOf(r)
	if !ok {
		return false
	}
	act := auth.Read
	switch a.Action {
	case editor.ActEdit:
		act = auth.Edit
	case editor.ActManage:
		act = auth.Manage
	}
	return auth.Allow(v.user.ServiceAdmin, v.grants, auth.Access{Action: act, Topo: a.Topo, Site: a.Site, Shared: a.Shared})
}

// identify : le compte de la requête, pour la présence de l'éditeur.
func identify(r *http.Request) (string, string, bool) {
	v, ok := viewerOf(r)
	if !ok {
		return "", "", false
	}
	return v.user.ID, v.user.Name, true
}

// ---- présence entre instances (NOTIFY topo_presence) ----

const presenceChannel = "topo_presence"

type presenceMsg struct {
	WS     string                `json:"ws"`
	Update editor.PresenceUpdate `json:"u"`
}

// presenceBus : editor.PresenceBus d'un espace, par PostgreSQL.
type presenceBus struct {
	pool *pgxpool.Pool
	ws   string
	mu   sync.Mutex
	subs []func(editor.PresenceUpdate)
}

func (b *presenceBus) Publish(u editor.PresenceUpdate) {
	payload, err := json.Marshal(presenceMsg{WS: b.ws, Update: u})
	if err != nil || len(payload) > 7900 { // limite de NOTIFY : 8000 octets
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = b.pool.Exec(ctx, `SELECT pg_notify($1, $2)`, presenceChannel, string(payload))
}

func (b *presenceBus) Subscribe(fn func(editor.PresenceUpdate)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs = append(b.subs, fn)
}

func (b *presenceBus) deliver(u editor.PresenceUpdate) {
	b.mu.Lock()
	subs := append([]func(editor.PresenceUpdate){}, b.subs...)
	b.mu.Unlock()
	for _, fn := range subs {
		fn(u)
	}
}

// listen : LISTEN sur les canaux du service jusqu'à l'annulation de ctx.
func listen(ctx context.Context, pool *pgxpool.Pool, fn func(channel, payload string)) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	for _, ch := range []string{pgstore.Channel, presenceChannel} {
		if _, err := conn.Exec(ctx, "LISTEN "+ch); err != nil {
			return err
		}
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		fn(n.Channel, n.Payload)
	}
}
