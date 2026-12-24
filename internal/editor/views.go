package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Vues et portées.
//
// Une vue (topoView) est l'état du serveur pour UN topo : son chargement mis en cache
// (topo et thème), sa page web et son PDF générés, ses erreurs. Les vues naissent à la
// première requête qui les vise ; modifier un site partagé ne reconstruit que les vues
// des topos qui l'utilisent, et seulement celles dont la page web ou le PDF a déjà été
// demandé (génération à la demande).
//
// Clés : l'identifiant d'un topo de bibliothèque (nom de son dossier), l'identifiant
// stable du topo autonome (Server.soleKey), ou « _<site> » : le topo provisoire,
// en mémoire (thème par défaut), qui sert à prévisualiser un site qu'aucun topo
// n'utilise. Aucun identifiant de topo ne commence par « _ ».

// provisionalDir : nom (fictif, jamais créé) du dossier du topo provisoire.
const provisionalDir = "sans-topo"

type topoView struct {
	key         string
	provisional string // slug du site (vue provisoire) ; "" sinon

	// chargement : un par vue, invalidé à chaque écriture (voir Server.invalidateAll)
	loadMu      sync.Mutex
	cachedTopo  *model.Topo
	cachedTheme *theme.Theme
	themeMT     int64    // date du fichier du thème local au chargement (0 : aucun), relevée avant la lecture
	lastSites   []string // sites du topo au dernier chargement réussi

	// vérification du topo chargé (Check : 20 ms et plus sur un gros topo), refaite seulement pour un autre
	// chargement : une page de secteur ouverte la demandait à chaque relecture (toutes les 4 s)
	checkMu     sync.Mutex
	checkOf     *model.Topo
	checkIssues []model.Issue

	// tailles de texte du thème, mises à jour à chaque reconstruction :
	// /smooth est appelé à chaque déplacement de point et ne doit pas
	// recharger tout le topo (lecture des YAML, dimensions des images).
	textMu   sync.RWMutex
	textDefs *theme.Text

	mu       sync.RWMutex
	wanted   bool // la page web ou le PDF a été demandé : à reconstruire quand les fichiers changent
	siteDir  string
	gen      int
	buildErr string

	pdfMu   sync.Mutex
	pdfPath string
	// PDF à la demande : invGen compte les invalidations (toute écriture, tout changement de
	// fichier) ; pdfFor est la valeur d'invGen à laquelle pdfPath a été construit (sous mu).
	// pdfPath n'est à jour que si pdfFor == invGen. flight : construction en cours.
	invGen atomic.Int64
	pdfFor int64
	flight *pdfFlight

	printMu  sync.Mutex // PDF pour l'imprimerie : une préparation à la fois
	exportMu sync.Mutex // site à télécharger (export_api.go) : une construction à la fois
}

// pdfFlight : une construction du PDF en cours ; les demandes simultanées l'attendent.
type pdfFlight struct {
	done chan struct{}
	err  error
}

// pdfFresh : le PDF construit correspond aux fichiers actuels.
func (v *topoView) pdfFresh() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.pdfPath != "" && v.pdfFor == v.invGen.Load()
}

// themeDate : date du fichier du thème local d'où vient le thème chargé (0 : aucun).
func (v *topoView) themeDate() int64 {
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	return v.themeMT
}

func (v *topoView) themeText() (theme.Text, bool) {
	v.textMu.RLock()
	defer v.textMu.RUnlock()
	if v.textDefs == nil {
		return theme.Text{}, false
	}
	return *v.textDefs, true
}

func (v *topoView) setThemeText(t theme.Text) {
	v.textMu.Lock()
	v.textDefs = &t
	v.textMu.Unlock()
}

// invalidate décharge le cache. Le thème n'est pas fermé ici : une construction ou un
// aperçu en cours peut encore le lire (les enregistrements automatiques invalident
// souvent) ; ses descripteurs (os.Root) sont rendus quand plus rien ne l'utilise.
func (v *topoView) invalidate() {
	v.invGen.Add(1)
	v.loadMu.Lock()
	v.cachedTopo, v.cachedTheme = nil, nil
	v.loadMu.Unlock()
	v.checkMu.Lock()
	v.checkOf, v.checkIssues = nil, nil
	v.checkMu.Unlock()
}

func (v *topoView) usesSite(slug string) bool {
	if v.provisional != "" {
		return v.provisional == slug
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	for _, s := range v.lastSites {
		if s == slug {
			return true
		}
	}
	return false
}

// view renvoie (en la créant) la vue de cette clé. La clé doit avoir été validée.
func (s *Server) view(key string) *topoView {
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	v := s.views[key]
	if v == nil {
		v = &topoView{key: key}
		if !s.standalone && strings.HasPrefix(key, "_") {
			v.provisional = key[1:]
		}
		s.views[key] = v
	}
	return v
}

func (s *Server) allViews() []*topoView {
	s.viewMu.Lock()
	defer s.viewMu.Unlock()
	out := make([]*topoView, 0, len(s.views))
	for _, v := range s.views {
		out = append(out, v)
	}
	return out
}

func (s *Server) closeViews() {
	for _, v := range s.allViews() {
		v.invalidate()
	}
}

// topoDirOf renvoie le dossier du topo de cette clé : celui du topo autonome, le
// dossier d'un topo de bibliothèque, ou le dossier fictif du topo provisoire.
func (s *Server) topoDirOf(key string) string {
	switch {
	case s.standalone:
		return s.dir
	case strings.HasPrefix(key, "_"):
		return filepath.Join(s.dir, model.ToposDir, provisionalDir)
	}
	return filepath.Join(s.dir, model.ToposDir, key)
}

// topoKeyExists : la clé désigne un topo existant (ou un site existant pour « _<site> »).
// Un simple contrôle de fichier : il ne charge rien.
func (s *Server) topoKeyExists(key string) bool {
	if s.standalone {
		return key == s.soleKey
	}
	if site, ok := strings.CutPrefix(key, "_"); ok {
		return model.ValidSlug(site) && isFile(filepath.Join(s.dir, model.SitesDir, site, model.SiteFile))
	}
	return model.ValidSlug(key) && isFile(filepath.Join(s.dir, model.ToposDir, key, "topo.yaml"))
}

func isFile(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

// loadView charge le topo et son thème, depuis le cache de la vue jusqu'à une
// écriture (invalidation explicite) ; le dernier thème chargé reste la propriété
// de la vue, il n'est pas partagé avec l'appelant.
func (s *Server) loadView(v *topoView) (*model.Topo, *theme.Theme, error) {
	v.loadMu.Lock()
	if v.cachedTopo != nil && v.cachedTheme != nil {
		// Un fichier modifié depuis sa lecture (hors de l'éditeur, ou lecture qui a
		// croisé une écriture) rend le cache faux : on recharge. Les dates renvoyées
		// aux clients sont celles du contenu chargé, jamais relevées après coup.
		if !v.cachedTopo.Stale() && themeFileMTime(v.cachedTopo) == v.themeMT {
			t, th := v.cachedTopo, v.cachedTheme
			v.loadMu.Unlock()
			return t, th, nil
		}
		v.cachedTopo, v.cachedTheme = nil, nil // thème non fermé : voir invalidate
	}
	v.loadMu.Unlock()
	dir := s.topoDirOf(v.key)
	var d *model.Draft
	if v.provisional != "" {
		d = &model.Draft{TopoYAML: s.provisionalTopoYAML(v.provisional)}
	}
	t, err := model.LoadDraft(dir, d)
	if err != nil {
		return nil, nil, err
	}
	themeMT := themeFileMTime(t) // avant la lecture du thème
	th, err := theme.Load(t.Dir, s.themeName(t), s.opts.AllowExternalTheme)
	if err != nil {
		return nil, nil, err
	}
	v.loadMu.Lock()
	if v.cachedTopo != nil && v.cachedTheme != nil {
		_ = th.Close()
		t, th = v.cachedTopo, v.cachedTheme
	} else {
		v.cachedTopo = t
		v.cachedTheme = th
		v.themeMT = themeMT
		v.lastSites = v.lastSites[:0]
		for _, st := range t.Sites {
			v.lastSites = append(v.lastSites, st.Slug)
		}
	}
	v.loadMu.Unlock()
	return t, th, nil
}

// themeFileMTime : date du fichier du thème local du topo (0 : thème embarqué ou absent).
// themeName : thème à charger pour t. Service hébergé : le thème intégré (ou une de ses
// variantes) et un thème local réduit à ses réglages (theme.HostedOK) ; un autre thème du topo est du code (JavaScript), qui tournerait dans
// l'aperçu, sous-domaine du service (il pourrait y poser des cookies pour tout le domaine).
// Comme pour la publication (BuildOptions.EmbeddedThemeOnly), il n'est jamais chargé.
func (s *Server) themeName(t *model.Topo) string {
	if s.opts.Hosted != nil && !theme.HostedOK(t.Dir, t.Theme) {
		return ""
	}
	return t.Theme
}

func themeFileMTime(t *model.Topo) int64 {
	tg := theme.Resolve(t.Dir, t.Theme)
	if tg.Mode != theme.ModeLocal || tg.File == "" {
		return 0
	}
	if st, err := os.Stat(tg.File); err == nil {
		return st.ModTime().UnixNano()
	}
	return 0
}

// provisionalTopoYAML : topo.yaml (en mémoire) du topo provisoire qui montre un site qu'aucun
// topo n'utilise. Tout chargement de cette vue, aperçu PDF d'un brouillon compris, le
// passe à LoadDraft : le dossier du topo provisoire n'existe pas sur le disque.
func (s *Server) provisionalTopoYAML(site string) []byte {
	name := site
	if ss := s.siteSummary(site); ss != nil && ss.Name != "" {
		name = ss.Name
	}
	return []byte("title: " + yamlQuote(name) + "\nsubtitle: Aperçu provisoire (aucun topo n'utilise ce site)\nsites: [" + site + "]\n")
}

func yamlQuote(s string) string { return strconv.Quote(s) } // une chaîne entre guillemets doubles est un scalaire YAML valide

// siteSummary renvoie le résumé du site (espace de travail relu à la demande).
func (s *Server) siteSummary(slug string) *model.SiteSummary {
	ws, err := s.workspace()
	if err != nil {
		return nil
	}
	return ws.Library.Site(slug)
}

// workspace renvoie l'espace de travail à jour (relu si une écriture l'a invalidé).
func (s *Server) workspace() (*model.Workspace, error) {
	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	if s.ws != nil && !s.ws.Stale() {
		return s.ws, nil
	}
	ws, err := model.OpenWorkspace(s.dir)
	if err != nil {
		return nil, err
	}
	s.ws = ws
	return ws, nil
}

func (s *Server) invalidateWorkspace() {
	s.wsMu.Lock()
	s.ws = nil
	s.wsMu.Unlock()
}

// invalidateAll décharge tous les caches : espace de travail et chaque vue (un site
// partagé touche plusieurs topos ; les relire à la demande coûte moins que de se
// tromper de topo).
func (s *Server) invalidateAll() {
	s.invalidateWorkspace()
	for _, v := range s.allViews() {
		v.invalidate()
	}
}

// Raccourcis du topo autonome (tests, anciennes routes).
func (s *Server) soleView() *topoView { return s.view(s.soleKey) }

// ---- portée d'une requête ----

// scope est ce qu'une requête de l'API voit : un topo (sa vue) et les dossiers où
// elle peut lire et écrire. Les gestionnaires sont des méthodes de scope.
type scope struct {
	*Server
	v *topoView
	// lang : langue de l'interface de la requête (messages renvoyés à l'éditeur).
	lang string
	// dir : dossier du topo (topo.yaml, introduction, thème, images du topo).
	dir string
	// root : racine des chemins des sites. Topo autonome : le dossier du topo (comme
	// avant). Bibliothèque : la racine de la bibliothèque ; les sites sont dans
	// sites/<site>/ et chaque écriture y reste dans le dossier du site (voir siteBase).
	root string
	// lib : topo d'une bibliothèque (les sites sont partagés ; ses sites se règlent
	// par /api/library/topos/<topo>/sites).
	lib bool
}

// siteBase est le dossier qui confine les fichiers d'un site : le dossier du topo
// (autonome, comme avant) ou le dossier du site lui-même (bibliothèque).
func (s *scope) siteBase(st *model.Site) string {
	if s.lib {
		return st.Dir
	}
	return s.dir
}

// siteBaseOf : siteBase du site qui contient le fichier abs (bibliothèque : sites/<site>/).
func (s *scope) siteBaseOf(abs string) string {
	if !s.lib {
		return s.dir
	}
	rel, err := filepath.Rel(filepath.Join(s.root, model.SitesDir), abs)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if err != nil || len(parts) < 2 || parts[0] == ".." || parts[0] == "" {
		return filepath.Join(s.root, model.SitesDir, "?") // hors des sites : tout contrôle échoue
	}
	return filepath.Join(s.root, model.SitesDir, parts[0])
}

func (s *scope) loadTopo() (*model.Topo, *theme.Theme, error) { return s.loadView(s.v) }
func (s *scope) invalidateLoad()                              { s.invalidateAll() }

func (s *scope) themeText() (theme.Text, error) {
	if t, ok := s.v.themeText(); ok {
		return t, nil
	}
	_, th, err := s.loadTopo()
	if err != nil {
		return theme.Text{}, err
	}
	s.v.setThemeText(th.Text)
	return th.Text, nil
}

// scoped résout le topo visé par la requête (/api/t/{topo}/… ; sans préfixe : l'unique
// topo d'un topo autonome) puis appelle h. Un topo inconnu est un 404, jamais une
// lecture ailleurs.
func (s *Server) scoped(h func(*scope, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("topo")
		if key == "" {
			if !s.standalone {
				apiError(w, 400, "précisez le topo : /api/t/<topo>/…")
				return
			}
			key = s.soleKey
		}
		if !s.topoKeyExists(key) {
			apiError(w, 404, "topo introuvable")
			return
		}
		sc := &scope{Server: s, v: s.view(key), lang: i18n.ReqLang(r), dir: s.topoDirOf(key), root: s.dir, lib: !s.standalone}
		h(sc, w, r)
	}
}

// provisional : refuse l'écriture du topo provisoire (il n'existe qu'en mémoire).
func (s *scope) provisional(w http.ResponseWriter) bool {
	if s.v.provisional == "" {
		return false
	}
	apiError(w, 400, "aperçu provisoire : aucun topo n'utilise ce site ; créez un topo pour régler son titre et son apparence")
	return true
}

var errNotFound = i18n.New("introuvable")

// failLoad répond à un topo (ou un site) qui ne se charge pas : une donnée à corriger, pas une panne du serveur
// (422, message du modèle : il dit quel fichier et pourquoi).
func (s *scope) failLoad(w http.ResponseWriter, err error) {
	apiError(w, 422, "%v", err)
}

// check renvoie les problèmes du topo t (Topo.Check), calculés une fois par chargement : t est le topo en
// cache de la vue (loadView), remplacé à chaque modification d'un fichier du dossier, images comprises
// (voir watch) ; la liste renvoyée est partagée, en lecture seule.
func (v *topoView) check(t *model.Topo) []model.Issue {
	v.checkMu.Lock()
	defer v.checkMu.Unlock()
	if v.checkOf != t {
		v.checkOf, v.checkIssues = t, t.Check()
	}
	return v.checkIssues
}
