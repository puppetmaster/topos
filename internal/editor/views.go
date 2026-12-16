package editor

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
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

	printMu sync.Mutex // PDF pour l'imprimerie : une préparation à la fois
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
	th, err := theme.Load(t.Dir, t.Theme, s.opts.AllowExternalTheme)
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
		sc := &scope{Server: s, v: s.view(key), dir: s.topoDirOf(key), root: s.dir, lib: !s.standalone}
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

// ---- construction ----

// requestBuild demande la reconstruction (page web, PDF) de la vue ; elle sera aussi
// reconstruite quand les fichiers qui la concernent changeront.
func (s *Server) requestBuild(v *topoView) {
	v.mu.Lock()
	v.wanted = true
	v.mu.Unlock()
	s.markDirty(v.key)
}

// markDirty demande une reconstruction sans attendre (première demande de la page web ou du PDF).
func (s *Server) markDirty(keys ...string) {
	s.dirtyMu.Lock()
	for _, k := range keys {
		s.dirty[k] = true
		s.urgent[k] = true
	}
	s.dirtyMu.Unlock()
	s.poke()
}

// markDirtySoft demande une reconstruction après un changement de fichier : elle attend
// que les écritures se calment (Options.BuildQuiet), pour ne pas être relancée à chaque
// enregistrement automatique.
func (s *Server) markDirtySoft(keys ...string) {
	s.dirtyMu.Lock()
	for _, k := range keys {
		s.dirty[k] = true
	}
	s.lastSoft = time.Now()
	s.dirtyMu.Unlock()
	s.poke()
}

func (s *Server) poke() {
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

// quietWait renvoie le temps qu'il reste à attendre avant de reconstruire (0 : maintenant).
func (s *Server) quietWait() time.Duration {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	if len(s.urgent) > 0 || s.opts.BuildQuiet <= 0 {
		return 0
	}
	return max(0, s.opts.BuildQuiet-time.Since(s.lastSoft))
}

func (s *Server) takeDirty() []string {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	var keys []string
	for k := range s.dirty {
		keys = append(keys, k)
	}
	s.dirty = map[string]bool{}
	s.urgent = map[string]bool{}
	return keys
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

func (s *Server) rebuild(ctx context.Context, v *topoView) error {
	err := s.rebuildSite(ctx, v)
	if err != nil && ctx.Err() != nil {
		return ctx.Err() // construction abandonnée (un changement plus récent la remplace) : pas une erreur du topo
	}
	v.mu.Lock()
	if err != nil {
		v.buildErr = err.Error()
	} else {
		v.buildErr = ""
	}
	v.mu.Unlock()
	if err != nil {
		s.broadcast("error:" + v.key)
		return err
	}
	s.broadcast("reload:" + v.key)
	return nil
}

func (s *Server) rebuildSite(ctx context.Context, v *topoView) error {
	t, th, err := s.loadView(v)
	if err != nil {
		return err
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	v.setThemeText(th.Text) // le thème a pu changer : on rafraîchit le cache
	if issues := previewIssues(t); len(issues) > 0 {
		return fmt.Errorf("topo invalide : %s", issues[0])
	}
	v.mu.Lock()
	v.gen++
	out := filepath.Join(s.cacheDir, fmt.Sprintf("site-%s-%d", v.key, v.gen))
	v.mu.Unlock()
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: t, Theme: th, OutDir: out,
		Cache: s.cache,
		Logf:  func(string, ...any) {},
	}
	start := time.Now()
	// le cache d'aperçu appartient à topo (anciennes versions : sans marqueur)
	if err := safefs.Adopt(out); err != nil {
		return err
	}
	if err := (site.Renderer{NoOffline: true}).Render(ctx, rc); err != nil { // aperçu : pas de cache hors ligne
		_ = safefs.RemoveOutput(out)
		return err
	}
	v.mu.Lock()
	old := v.siteDir
	v.siteDir = out
	v.mu.Unlock()
	if old != "" {
		// laisse le temps aux requêtes en cours (une minuterie par reconstruction)
		time.AfterFunc(5*time.Second, func() { _ = safefs.RemoveOutput(old) })
	}
	s.logf("page web de %s reconstruite en %s", v.key, time.Since(start).Round(time.Millisecond))
	return nil
}

func (s *Server) rebuildPDF(ctx context.Context, v *topoView) error {
	v.pdfMu.Lock()
	defer v.pdfMu.Unlock()
	gen := v.invGen.Load() // avant le chargement : une écriture survenue ensuite rend ce PDF obsolète
	t, th, err := s.loadView(v)
	if err != nil {
		return err
	}
	v.loadMu.Lock()
	defer v.loadMu.Unlock()
	if issues := previewIssues(t); len(issues) > 0 {
		return fmt.Errorf("topo invalide : %s", issues[0])
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: t, Theme: th, OutDir: filepath.Join(s.cacheDir, "pdf-"+v.key),
		Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		Logf: func(string, ...any) {},
	}
	start := time.Now()
	if err := safefs.Adopt(rc.OutDir); err != nil {
		s.logf("PDF : %v", err)
		return err
	}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(ctx, rc); err != nil {
		s.logf("PDF de %s : %v", v.key, err)
		return err
	}
	v.mu.Lock()
	v.pdfPath = filepath.Join(rc.OutDir, t.Slug+".pdf")
	v.pdfFor = gen
	v.mu.Unlock()
	s.logf("PDF de %s reconstruit en %s", v.key, time.Since(start).Round(time.Millisecond))
	return nil
}

// ensurePDF garantit un PDF à jour pour la vue : le renvoie tel quel s'il l'est, sinon le
// construit (rebuildPDF, le même moteur que --pdf) ou attend la construction déjà en cours
// (une seule par topo). La construction ne dépend pas de la requête : un client qui se
// déconnecte n'interrompt pas ceux qui attendent le même PDF.
func (s *Server) ensurePDF(ctx context.Context, v *topoView) error {
	for range 3 { // une écriture pendant la construction la rend obsolète : on recommence
		if v.pdfFresh() {
			return nil
		}
		v.mu.Lock()
		f := v.flight
		if f == nil {
			f = &pdfFlight{done: make(chan struct{})}
			v.flight = f
			bg := s.bg
			if bg == nil {
				bg = context.Background()
			}
			go func() {
				f.err = s.rebuildPDF(bg, v)
				v.mu.Lock()
				v.flight = nil
				v.mu.Unlock()
				close(f.done)
			}()
		}
		v.mu.Unlock()
		select {
		case <-f.done:
		case <-ctx.Done():
			return ctx.Err()
		}
		if f.err != nil {
			return f.err
		}
	}
	return errPDFChanging
}

var errPDFChanging = errors.New("les fichiers ont changé pendant la construction du PDF : réessayez")

func (s *Server) buildLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.trigger:
		}
		// attend que les écritures se calment (enregistrement automatique : une rafale d'écritures = une construction)
		for {
			w := s.quietWait()
			if w <= 0 {
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-s.trigger:
			case <-time.After(w):
			}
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
		keys := s.takeDirty()
		// un changement de fichier survenu pendant la construction l'abandonne : elle repart après le calme
		bctx, cancel := context.WithCancel(ctx)
		stop := make(chan struct{})
		if s.opts.BuildQuiet > 0 {
			go func() {
				select {
				case <-s.trigger:
					cancel()
				case <-stop:
				case <-bctx.Done():
				}
			}()
		}
		for i, key := range keys {
			if bctx.Err() != nil {
				s.markDirtySoft(keys[i:]...)
				break
			}
			if !s.topoKeyExists(key) {
				continue
			}
			v := s.view(key)
			if err := s.rebuild(bctx, v); err != nil {
				if bctx.Err() != nil {
					s.markDirtySoft(keys[i:]...)
					break
				}
				s.logf("construction de %s : %v", key, err)
			}
			if s.opts.PDF && bctx.Err() == nil {
				_ = s.rebuildPDF(bctx, v)
			}
		}
		close(stop)
		cancel()
		if ctx.Err() != nil {
			return
		}
	}
}

// ---- surveillance des fichiers ----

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
			// build/ du topo (autonome : à la racine ; bibliothèque : topos/<topo>/build)
			if name == "build" {
				if rel, err := filepath.Rel(s.dir, p); err == nil {
					parts := strings.Split(filepath.ToSlash(rel), "/")
					if (s.standalone && len(parts) == 1) || (!s.standalone && len(parts) == 3 && parts[0] == model.ToposDir) {
						return filepath.SkipDir
					}
				}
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

// changedKeys renvoie les clés des vues touchées par les fichiers qui ont changé :
// un fichier de sites/<site>/ touche les topos qui utilisent ce site (et son aperçu
// provisoire), un fichier de topos/<topo>/ ce topo, tout autre fichier (library.yaml…)
// tous les topos.
func (s *Server) changedKeys(prev, cur map[string]string) []string {
	changed := map[string]bool{}
	for k, v := range cur {
		if prev[k] != v {
			changed[k] = true
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			changed[k] = true
		}
	}
	if s.standalone {
		return []string{s.soleKey}
	}
	keys := map[string]bool{}
	all := false
	for p := range changed {
		rel, err := filepath.Rel(s.dir, p)
		if err != nil {
			all = true
			continue
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		switch {
		case len(parts) >= 3 && parts[0] == model.SitesDir:
			keys["site:"+parts[1]] = true
		case len(parts) >= 3 && parts[0] == model.ToposDir:
			keys[parts[1]] = true
		default:
			all = true
		}
	}
	var out []string
	for _, v := range s.allViews() {
		hit := all || keys[v.key]
		if !hit {
			for k := range keys {
				if site, ok := strings.CutPrefix(k, "site:"); ok && v.usesSite(site) {
					hit = true
					break
				}
			}
		}
		if hit {
			out = append(out, v.key)
		}
	}
	return out
}

// Surveillance des fichiers : le dossier est relu (un stat par fichier) toutes les watchActive tant que
// l'éditeur sert des requêtes (une page visible en envoie au moins toutes les 4 s), toutes les watchIdle
// sinon : application Android en arrière-plan, onglet masqué. Sur le stockage partagé d'Android (FUSE),
// une passe coûte bien plus que sur un disque (18 ms pour 130 fichiers, contre 1 ms) : la relire deux
// fois par seconde sans personne pour en profiter use la batterie. La première requête après le calme
// réveille la surveillance aussitôt : rien n'est vu plus tard qu'avant par une page qui revient.
const (
	watchActive = 500 * time.Millisecond
	watchIdle   = 5 * time.Second
	idleAfter   = 15 * time.Second
)

// active note l'heure de chaque requête et réveille la surveillance si elle était ralentie.
func (s *Server) active(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UnixNano()
		if prev := s.lastReq.Swap(now); time.Duration(now-prev) > idleAfter {
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) watch(ctx context.Context) {
	prev := s.signature()
	s.lastReq.CompareAndSwap(0, time.Now().UnixNano()) // démarrage : rythme actif
	t := time.NewTimer(watchActive)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		}
		next := watchActive
		if time.Since(time.Unix(0, s.lastReq.Load())) > idleAfter {
			next = watchIdle
		}
		cur := s.signature()
		t.Reset(next)
		if sameSig(prev, cur) {
			continue
		}
		keys := s.changedKeys(prev, cur)
		prev = cur
		s.invalidateWorkspace()
		var rebuild []string
		for _, k := range keys {
			v := s.view(k)
			v.invalidate()
			v.mu.RLock()
			wanted := v.wanted
			v.mu.RUnlock()
			if wanted {
				rebuild = append(rebuild, k)
			}
		}
		if len(rebuild) > 0 {
			s.markDirtySoft(rebuild...)
		}
		// la liste des topos ou des sites a pu changer : les pages d'accueil le demandent
		s.broadcast("workspace")
		s.notifyChange() // pages de l'éditeur ouvertes : relire sans attendre le sondage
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

// ---- pages web, PDF, médias ----

// reloadSnippet charge le script de rechargement automatique ; il est servi sur
// /_reload.js (pas de script en ligne : les pages web ont une CSP stricte).
const reloadSnippet = `<script src="/_reload.js"></script>`

func reloadSnippetFor(prefix string) string {
	return `<script src="` + prefix + `/_reload.js"></script>`
}

// reloadScriptFor : EventSource vers l'aperçu (même origine) et lien « ✎ Éditer » vers
// l'éditeur, qui est sur un autre port. Le lien ouvre ce qu'affiche la page :
//   - <topo>/<site>/<secteur>.html (plusieurs sites) -> /edit/site/<site>/<secteur> ;
//   - <topo>/<site>/index.html (page d'un site)       -> /edit/site/<site> ;
//   - <topo>/secteurs/<secteur>.html (un seul site)   -> /edit/site/<l'unique site>/<secteur> ;
//   - la page d'accueil du topo                       -> /edit/topo/<topo> ;
//
// avec ?topo=<topo> pour que l'éditeur prévisualise avec ce topo. Topo autonome : les
// pages sont à la racine ; bibliothèque : sous /<topo>/.
func (s *Server) reloadScriptFor(key string) string {
	prefix := ""
	if !s.standalone && key != "" {
		prefix = "/" + key
	}
	sole := ""
	if key != "" && s.topoKeyExists(key) {
		if t, _, err := s.loadView(s.view(key)); err == nil && len(t.Sites) == 1 {
			sole = t.Sites[0].Slug
		}
	}
	q := "?topo=" + urlEscape(key)
	// lien « Éditer » : l'éditeur est sur le port voisin, ou (hébergé) sur son origine publique
	editorBase := `location.protocol+'//'+location.hostname+':` + s.editorPort + `'`
	if s.opts.Hosted != nil {
		editorBase = jsStr(s.opts.Hosted.EditorOrigin)
	}
	if s.standalone {
		q = "" // un seul topo : rien à préciser
	}
	home := "/edit/topo/" + urlEscape(key)
	return `(function(){try{var K=` + jsStr(key) + `,P=` + jsStr(prefix) + `,S=` + jsStr(urlEscape(sole)) + `;` +
		`var es=new EventSource(P+'/_events');es.onmessage=function(e){if(e.data==='reload'||e.data==='reload:'+K)location.reload()};` +
		`var p=location.pathname,e=` + jsStr(home) + `,m,u=` + jsStr(q) + `;` +
		`if(P&&p.indexOf(P+'/')===0)p=p.slice(P.length);` +
		`if(m=p.match(/^\/secteurs\/([^\/]+)\.html$/)){if(S)e='/edit/site/'+S+'/'+m[1]+u;else e='/edit/'+m[1]}` +
		`else if(m=p.match(/^\/([^\/]+)\/index\.html$/))e='/edit/site/'+m[1]+u;` +
		`else if(m=p.match(/^\/([^\/]+)\/([^\/]+)\.html$/))e='/edit/site/'+m[1]+'/'+m[2]+u;` +
		`var a=document.createElement('a');` +
		`a.href=` + editorBase + `+e;a.textContent='✎ Éditer';a.rel='noopener';` +
		`a.style.cssText='position:fixed;right:12px;bottom:12px;z-index:99;background:#1f6fb5;color:#fff;padding:6px 12px;border-radius:999px;font:600 13px system-ui,sans-serif;text-decoration:none;box-shadow:0 2px 8px rgba(0,0,0,.3)';` +
		`document.addEventListener('DOMContentLoaded',function(){document.body.appendChild(a)})}catch(e){}})()`
}

// jsStr écrit s comme chaîne JavaScript entre apostrophes (seuls [A-Za-z0-9_-/%.~] et
// le vide sont attendus ici ; le reste est échappé par sécurité).
func jsStr(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_/%.~?=", r) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "\\u%04x", r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// handleSite sert la page web d'un topo : à la racine (topo autonome) ou sous
// /<topo>/ (bibliothèque ; la racine liste les topos). Elle est générée à la demande.
func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	var v *topoView
	snippet := reloadSnippet
	if s.standalone {
		v = s.soleView()
	} else {
		if p == "/" {
			s.handleLibraryIndex(w, r)
			return
		}
		seg, rest, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
		if !s.topoKeyExists(seg) {
			http.NotFound(w, r)
			return
		}
		if !strings.Contains(strings.TrimPrefix(p, "/"), "/") {
			http.Redirect(w, r, "/"+seg+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : seg est une clé de topo existante (topoKeyExists), chemin relatif au site
			return
		}
		v = s.view(seg)
		p = "/" + rest
		snippet = reloadSnippetFor("/" + seg)
	}
	v.mu.RLock()
	root, berr, wanted := v.siteDir, v.buildErr, v.wanted
	v.mu.RUnlock()
	if root == "" {
		if !wanted {
			s.requestBuild(v) // génération à la demande
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		if berr != "" {
			_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Erreur</title><body style=\"font-family:system-ui\"><h1>La page web n'a pas pu être construite</h1><pre>%s</pre>%s</body>", html.EscapeString(berr), snippet) //nolint:gosec // G705 : berr échappé ; snippet est un script interne
		} else {
			_, _ = fmt.Fprint(w, "<!doctype html><meta charset=utf-8><meta http-equiv=refresh content=1><title>Construction…</title><body style=\"font-family:system-ui\">Construction de la page web en cours…</body>")
		}
		return
	}
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	full, err := SafeJoin(root, strings.TrimPrefix(p, "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if st, err := os.Stat(full); err == nil && st.IsDir() {
		http.Redirect(w, r, strings.TrimSuffix(r.URL.Path, "/")+"/", http.StatusMovedPermanently) //nolint:gosec // G710 : chemin déjà résolu par SafeJoin, jamais d'hôte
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
			doc = doc[:i] + snippet + doc[i:]
		} else {
			doc += snippet
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(doc)) //nolint:gosec // G705 : page produite par le serveur, pas par la requête
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

// handleLibraryIndex : racine de l'aperçu d'une bibliothèque, la liste des topos.
func (s *Server) handleLibraryIndex(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspace()
	if err != nil {
		http.Error(w, scrubPaths(err.Error()), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=utf-8><meta name=viewport content=\"width=device-width,initial-scale=1\"><title>")
	b.WriteString(html.EscapeString(ws.Library.Name))
	b.WriteString(" · Croquis</title><body style=\"font-family:system-ui;max-width:40rem;margin:2rem auto;padding:0 1rem\"><h1>")
	b.WriteString(html.EscapeString(ws.Library.Name))
	b.WriteString("</h1><p>Pages web des topos de cette bibliothèque :</p><ul>")
	for _, ts := range ws.Library.Topos {
		b.WriteString("<li><a href=\"/" + html.EscapeString(ts.Slug) + "/\">" + html.EscapeString(ts.Title) + "</a></li>")
	}
	b.WriteString("</ul></body>")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handlePDF(w http.ResponseWriter, r *http.Request) {
	key := s.soleKey
	if !s.standalone {
		key = r.PathValue("topo")
		if !s.topoKeyExists(key) {
			http.NotFound(w, r)
			return
		}
	}
	v := s.view(key)
	v.mu.RLock()
	p, wanted := v.pdfPath, v.wanted
	v.mu.RUnlock()
	// sans --pdf, rien ne tient le PDF à jour : un PDF obsolète n'est jamais servi comme à jour
	if p == "" || (!s.opts.PDF && !v.pdfFresh()) {
		if s.opts.PDF && !wanted {
			s.requestBuild(v)
		}
		msg := "PDF absent ou obsolète : demandez-le depuis l'éditeur (Aperçu ▾, « PDF complet »)."
		if s.opts.PDF {
			msg = "PDF en cours de construction : rechargez dans un instant."
		}
		http.Error(w, msg, http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, p)
}

// mediaURL donne l'adresse d'une image à partir de son chemin absolu : confinée à son
// dossier de site (/media/site/<site>/…) ou de topo (/media/topo/<topo>/…) dans une
// bibliothèque, au dossier du topo (/media/…) pour un topo autonome. Chaîne vide si
// l'image est ailleurs.
func (s *Server) mediaURL(abs string) string {
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	prefix := "/media/"
	if !s.standalone {
		if len(parts) < 3 || (parts[0] != model.SitesDir && parts[0] != model.ToposDir) {
			return ""
		}
		kind := "site"
		if parts[0] == model.ToposDir {
			kind = "topo"
		}
		prefix = "/media/" + kind + "/" + urlEscape(parts[1]) + "/"
		parts = parts[2:]
	}
	for i, p := range parts {
		parts[i] = urlEscape(p)
	}
	return prefix + strings.Join(parts, "/")
}

// handleMedia sert une image du topo autonome (chemin relatif à son dossier).
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if !s.standalone {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, s.dir, r.PathValue("path"))
}

// handleMediaSite sert une image d'un site (confinée à son dossier).
func (s *Server) handleMediaSite(w http.ResponseWriter, r *http.Request) {
	site, rel := r.PathValue("site"), r.PathValue("path")
	if s.standalone { // un dossier « site/ » du topo autonome
		s.serveMedia(w, r, s.dir, "site/"+site+"/"+rel)
		return
	}
	if !model.ValidSlug(site) || !isFile(filepath.Join(s.dir, model.SitesDir, site, model.SiteFile)) {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, filepath.Join(s.dir, model.SitesDir, site), rel)
}

// handleMediaTopo sert une image d'un topo (confinée à son dossier).
func (s *Server) handleMediaTopo(w http.ResponseWriter, r *http.Request) {
	topo, rel := r.PathValue("topo"), r.PathValue("path")
	if s.standalone {
		s.serveMedia(w, r, s.dir, "topo/"+topo+"/"+rel)
		return
	}
	if !model.ValidSlug(topo) || !isFile(filepath.Join(s.dir, model.ToposDir, topo, "topo.yaml")) {
		http.NotFound(w, r)
		return
	}
	s.serveMedia(w, r, filepath.Join(s.dir, model.ToposDir, topo), rel)
}

// maxMediaWidth : plus grande réduction servie par /media/…?w=N (dernier palier de
// MEDIA_TIERS, common.js : la photo d'un secteur zoomée).
const maxMediaWidth = 4096

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request, root, rel string) {
	if !model.IsRaster(rel) {
		http.NotFound(w, r)
		return
	}
	full, err := SafeJoin(root, rel)
	if err != nil {
		http.Error(w, "chemin refusé", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	// ?w=N : réduction JPEG (cache d'images, plafonds de pixels vérifiés avant décodage) :
	// l'éditeur n'affiche jamais un original (mediaAt, common.js), trop lourd pour un téléphone.
	if ws := r.URL.Query().Get("w"); ws != "" {
		n, err := strconv.Atoi(ws)
		if err != nil || n < 32 || n > maxMediaWidth {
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
