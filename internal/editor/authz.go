package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Mode hébergé (docs/hebergement.md § 5) : l'éditeur est embarqué par cmd/croquis-host,
// un par espace, derrière l'authentification du service. Il ne connaît ni comptes ni
// rôles : il classe chaque route (lire, modifier le contenu, gérer la structure) et
// demande à l'Authorizer fourni. Sans Authorizer (croquis serve, application de bureau),
// rien ne change : le jeton d'accès protège tout.

// Action : ce qu'une route demande.
type Action int

const (
	ActRead   Action = iota // lire, prévisualiser, calculer sans écrire
	ActEdit                 // modifier le contenu (secteurs, photos, tracés, pages, informations)
	ActManage               // structure (topos, sites), thème, publication, historique
)

// Access : une demande d'accès ; Topo et Site : la ressource visée, quand la route
// la nomme (topo autonome : son unique topo).
type Access struct {
	Action Action
	Topo   string
	Site   string
	// Shared : le site visé est utilisé par plusieurs topos de la bibliothèque. Un droit
	// limité à un topo ne suffit alors pas à le modifier : il faut un droit sur le site
	// (ou sur tout l'espace). Site est aussi renseigné pour les routes de secteur qui ne
	// nomment pas le site (/sector/{slug}) : le site du secteur.
	Shared bool
}

// Authorizer décide de chaque requête (le compte est dans r, posé par le service).
type Authorizer interface {
	Allow(r *http.Request, a Access) bool
}

// Hosted : origines publiques de l'éditeur et de l'aperçu d'un espace hébergé
// (« https://club.topos.example », « https://club--pages.topos.example ») : elles
// remplacent hôte et port d'écoute (contrôles Host et Origin, liens entre les deux).
type Hosted struct {
	EditorOrigin  string
	PreviewOrigin string
	// Home : page du compte (liste des espaces, déconnexion ; « Home/deconnexion » la demande) ; Members : page des
	// membres.
	Home    string
	Members string
}

func originHost(o string) (string, error) {
	u, err := url.Parse(o)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return "", errors.New("origine invalide (schéma://hôte[:port]) : " + o)
	}
	return u.Host, nil
}

// Start crée un éditeur embarqué (mode hébergé : opts.Hosted obligatoire) et lance ses
// tâches de fond (surveillance des fichiers, constructions) ; il ne crée aucun
// écouteur : l'appelant sert Handler() et PreviewHandler(). Close l'arrête.
func Start(ctx context.Context, opts Options) (*Server, error) {
	if opts.Hosted == nil {
		return nil, i18n.New("Start : Options.Hosted requis (sinon Serve)")
	}
	eh, err := originHost(opts.Hosted.EditorOrigin)
	if err != nil {
		return nil, err
	}
	ph, err := originHost(opts.Hosted.PreviewOrigin)
	if err != nil {
		return nil, err
	}
	s, err := New(opts)
	if err != nil {
		return nil, err
	}
	s.allowedHosts, s.previewHosts = map[string]bool{eh: true}, map[string]bool{ph: true}
	runCtx, cancel := context.WithCancel(ctx)
	s.bg, s.stop = runCtx, cancel
	if s.standalone {
		s.requestBuild(s.view(s.soleKey))
	}
	s.startPresence()
	s.wg.Add(2)
	sig := s.signature()
	go func() {
		defer s.wg.Done()
		s.supervise(runCtx, "watch", func(ctx context.Context) { s.watch(ctx, sig) })
	}()
	go func() { defer s.wg.Done(); defer s.recoverTask("buildLoop"); s.buildLoop(runCtx) }()
	if opts.AutoVersion >= 0 {
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.supervise(runCtx, "autoVersionLoop", s.autoVersionLoop) }()
	}
	if opts.AutoPull >= 0 {
		s.wg.Add(1)
		go func() { defer s.wg.Done(); s.supervise(runCtx, "autoPullLoop", s.autoPullLoop) }()
	}
	return s, nil
}

// Close arrête un éditeur démarré par Start.
func (s *Server) Close() {
	if s.stop != nil {
		s.stop()
	}
	s.closeOnce.Do(func() { close(s.done) })
	s.wg.Wait()
	s.closeViews()
	s.clearPreview()
	_ = s.cache.Close()
}

// previewOrigin : origine publique de l'aperçu en mode hébergé (vide sinon : le
// navigateur la déduit de l'hôte de l'éditeur et du port de l'aperçu).
func (s *Server) previewOrigin() string {
	if s.opts.Hosted != nil {
		return s.opts.Hosted.PreviewOrigin
	}
	return ""
}

// hostedLinks : liens du service hébergé pour l'interface (nil en autonome).
func (s *Server) hostedLinks(r *http.Request) map[string]string {
	if h := s.opts.Hosted; h != nil {
		m := map[string]string{"home": h.Home, "members": h.Members}
		if h.Home != "" {
			m["logout"] = strings.TrimSuffix(h.Home, "/") + "/deconnexion"
		}
		if s.opts.Identify != nil {
			if _, name, ok := s.opts.Identify(r); ok {
				m["user"] = name // bouton Compte de l'en-tête
			}
		}
		return m
	}
	return nil
}

// expectedOrigin : en-tête Origin attendu d'une écriture sur cet écouteur.
func (s *Server) expectedOrigin(r *http.Request, preview bool) string {
	if h := s.opts.Hosted; h != nil {
		if preview {
			return h.PreviewOrigin
		}
		return h.EditorOrigin
	}
	return "http://" + r.Host
}

// readOnlyPOST : routes en POST qui ne font que calculer (aucune écriture).
var readOnlyPOST = []string{"/smooth", "/simplify", "/preview", "/photo-widths", "/pdf", "/markdown", "/schema", "/schema/propose"}

// manageRoutes : routes de structure (préfixe ou suffixe du motif).
func isManage(pattern string) bool {
	p := pattern[strings.IndexByte(pattern, ' ')+1:]
	switch {
	case strings.HasPrefix(p, "/api/library/"), strings.HasPrefix(p, "/api/history/"), strings.HasPrefix(p, "/api/desktop/"), strings.HasPrefix(p, "/api/switch/"):
		return true
	case strings.HasSuffix(p, "/migrate"), strings.HasSuffix(p, "/theme"), strings.HasSuffix(p, "/publish"), strings.HasSuffix(p, "/publish/config"):
		return true
	case strings.HasSuffix(p, "/sites"), strings.HasSuffix(p, "/sites/order"), strings.HasSuffix(p, "/site/{site}/delete"):
		return true // sites d'un topo : structure
	}
	return false
}

// classify : action demandée par une route (motif « MÉTHODE /chemin »).
func classify(pattern string) Action {
	method, p, _ := strings.Cut(pattern, " ")
	if method == http.MethodGet || method == http.MethodHead {
		return ActRead
	}
	for _, s := range readOnlyPOST {
		if strings.HasSuffix(p, s) {
			return ActRead
		}
	}
	if isManage(pattern) {
		return ActManage
	}
	return ActEdit
}

// hostedOff : routes sans objet dans le service hébergé, refusées : historique Git
// (les révisions sont en base), conversions de dossiers (écrites hors du Store).
func hostedOff(pattern string) bool {
	p := pattern[strings.IndexByte(pattern, ' ')+1:]
	return strings.HasPrefix(p, "/api/history/") || p == "/api/library/convert" || strings.HasSuffix(p, "/migrate") ||
		strings.HasSuffix(p, "/publish/config") || // réglages Git : la publication passe par le service
		strings.HasPrefix(p, "/api/desktop/") ||
		strings.HasPrefix(p, "/api/switch/") // dossiers de la machine ; les espaces sont des liens
}

// authz enveloppe le gestionnaire d'une route : sans Authorizer, rien ; sinon la
// décision de l'Authorizer pour l'action de la route et la ressource qu'elle nomme.
func (s *Server) authz(pattern string, h http.Handler) http.Handler {
	if s.opts.Authorizer == nil {
		return h
	}
	act := classify(pattern)
	if s.opts.Hosted != nil && hostedOff(pattern) {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "indisponible dans le service hébergé"})
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := Access{Action: act, Topo: r.PathValue("topo"), Site: r.PathValue("site")}
		if a.Topo == "" && s.standalone {
			a.Topo = s.soleKey
		}
		if act == ActEdit {
			s.resolveShared(r, &a)
		}
		if !s.opts.Authorizer.Allow(r, a) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "accès refusé : votre rôle ne permet pas cette action"})
			} else {
				http.Error(w, i18n.T(i18n.WriterLang(w), "accès refusé"), http.StatusForbidden)
			}
			return
		}
		h.ServeHTTP(w, r)
	})
}

// routes : enregistre les routes d'un routeur à travers authz.
type routes struct {
	s   *Server
	mux *http.ServeMux
}

func (rt routes) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	rt.Handle(pattern, http.HandlerFunc(h))
}

func (rt routes) Handle(pattern string, h http.Handler) {
	rt.s.patternsMu.Lock()
	rt.s.patterns = append(rt.s.patterns, pattern)
	rt.s.patternsMu.Unlock()
	rt.mux.Handle(pattern, rt.s.authz(pattern, h))
}

// resolveShared complète a pour une écriture : le site d'une route de secteur qui ne le nomme
// pas (le secteur appartient à un seul site du topo), et si ce site est partagé entre
// plusieurs topos (docs/hebergement.md § 5 : un site partagé se modifie avec un droit sur le
// site). Topo autonome : rien n'est partagé. Une ressource introuvable est laissée telle
// quelle : le gestionnaire répond lui-même 404.
func (s *Server) resolveShared(r *http.Request, a *Access) {
	if s.standalone || a.Topo == "" {
		return
	}
	ws, err := s.workspace()
	if err != nil {
		return
	}
	if a.Site == "" {
		ts := s.topoSummary(ws, a.Topo)
		if ts == nil || ts.Topo == nil {
			return
		}
		switch slug := r.PathValue("slug"); {
		case slug != "":
			if refs := ts.Topo.FindSectors(slug); len(refs) == 1 {
				a.Site = refs[0].Site.Slug
			}
		case strings.Contains(r.URL.Path, "/sectors") && len(ts.Topo.Sites) == 1:
			a.Site = ts.Topo.Sites[0].Slug // création et ordre des secteurs : le site unique du topo
		}
	}
	if a.Site != "" {
		a.Shared = len(ws.Library.UsedBy(a.Site)) > 1
	}
}
