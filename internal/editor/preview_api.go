package editor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// Aperçu PDF fidèle : le brouillon de la page courante (secteur, topo ou thème,
// non enregistré) est appliqué EN MÉMOIRE au topo enregistré, puis rendu par
// Typst en images PNG (une par page). Rien n'est écrit dans le dossier du topo :
// les images vont dans un dossier par requête du cache du serveur.
//
//	POST /api/preview            -> { pages: [url…], ms, truncated }
//	GET  /api/preview/{id}/{p-NN.png}
//
// Un seul rendu à la fois par espace (et au plus N typst à la fois pour tout le processus,
// voir pdf.SetTypstMax) : une requête plus récente annule la précédente (le
// processus typst est tué) ; l'ancienne reçoit 409 {cancelled: true}.

const (
	maxPreviewBody    = 2 << 20 // brouillon (secteur ≤ 4 Mio à l'enregistrement, mais l'aperçu n'a pas d'image)
	previewKeepDirs   = 4       // dossiers de rendu conservés
	previewMaxPerWin  = 40      // requêtes acceptées par fenêtre
	previewWindow     = 10 * time.Second
	defaultPreviewPPI = 110
	minPreviewPPI     = 40
	maxPreviewPPI     = 220
	defaultPreviewTO  = 60 * time.Second
)

var (
	previewIDRe   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	previewPageRe = regexp.MustCompile(`^p-[0-9]{1,3}\.png$`)
)

// previewState : état de l'aperçu (un rendu à la fois, le plus récent gagne).
type previewState struct {
	mu sync.Mutex // protège cancels, hits
	// cancels, hits : par compte (Options.Identify ; « » : croquis serve, une seule personne).
	// Un compte n'annule que ses propres rendus et n'use que son propre débit : dans un
	// espace hébergé, un membre ne bloque pas les aperçus des autres.
	cancels map[string]*previewRun
	hits    map[string][]time.Time
	run     sync.Mutex // un seul rendu à la fois
	// measureMu : une seule mesure des photos (/api/photo-widths) à la fois.
	measureMu sync.Mutex

	// render est le moteur de rendu (typst par défaut ; remplaçable dans les tests).
	render func(ctx context.Context, rc *render.Context) error
}

// previewRequest : brouillon à rendre. Sector suit la requête d'enregistrement
// d'un secteur, Topo celle de la page Topo, Theme celle de la page Apparence ; tous
// sont facultatifs (un absent = l'état enregistré).
type previewRequest struct {
	Scope  string                `json:"scope"` // front | sample | sector:<slug> | sector:<site>/<slug> | page:<site>/<page>
	PPI    int                   `json:"ppi"`
	Sector *saveRequest          `json:"sector"`
	Topo   *topoSaveRequest      `json:"topo"`
	Theme  *model.ThemeOverrides `json:"theme"`
	// Site : brouillon de la page d'un site (même forme que son enregistrement, plus
	// l'identifiant du site) ; périmètre front ou sample.
	Site *previewSite `json:"site"`
	// Page : texte en cours d'une page libre (périmètre page:<site>/<page>), non enregistré.
	Page *previewPage `json:"page"`
	// Intro : texte en cours de l'introduction (onglet Pages du topo), périmètre front.
	Intro *string `json:"intro"`
}

type previewPage struct {
	Text string `json:"text"`
}

type previewSite struct {
	Slug string `json:"slug"`
	siteSaveRequest
}

func (s *Server) previewBase() string { return filepath.Join(s.cacheDir, "preview") }

// allow limite le débit des requêtes d'aperçu du compte who.
func (p *previewState) allow(who string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hits == nil {
		p.hits = map[string][]time.Time{}
	}
	for k, hs := range p.hits { // fenêtres périmées (comptes partis) : oubliées
		keep := hs[:0]
		for _, h := range hs {
			if now.Sub(h) < previewWindow {
				keep = append(keep, h)
			}
		}
		if len(keep) == 0 {
			delete(p.hits, k)
		} else {
			p.hits[k] = keep
		}
	}
	if len(p.hits[who]) >= previewMaxPerWin {
		return false
	}
	p.hits[who] = append(p.hits[who], now)
	return true
}

// previewRun : un rendu en cours (son annulation).
type previewRun struct{ cancel context.CancelFunc }

// supersede annule le rendu en cours du compte who (le plus récent gagne) et enregistre
// cancel à sa place ; done l'oublie quand le rendu est fini.
func (p *previewState) supersede(who string, cancel context.CancelFunc) (done func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancels == nil {
		p.cancels = map[string]*previewRun{}
	}
	if c := p.cancels[who]; c != nil {
		c.cancel()
	}
	run := &previewRun{cancel: cancel}
	p.cancels[who] = run
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.cancels[who] == run {
			delete(p.cancels, who)
		}
	}
}

func cancelled(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]any{"error": "rendu annulé (une requête plus récente a pris le relais)", "cancelled": true})
}

// handlePreview : POST /api/preview.
func (s *scope) handlePreview(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPreviewBody)
	var req previewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			apiError(w, http.StatusRequestEntityTooLarge, "brouillon trop volumineux (%d Mio au plus)", maxPreviewBody>>20)
			return
		}
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	kind, slug, err := pdf.ParseScope(req.Scope)
	if err != nil || kind == "" {
		apiError(w, 400, "périmètre invalide (front, sample ou sector:<slug>)")
		return
	}
	if req.Sector != nil && kind != pdf.ScopeSector {
		apiError(w, 400, "un brouillon de secteur exige le périmètre sector:<slug>")
		return
	}
	if req.Page != nil && kind != pdf.ScopePage {
		apiError(w, 400, "un brouillon de page exige le périmètre page:<site>/<page>")
		return
	}
	// l'introduction n'est rendue que par le périmètre front : ailleurs, le brouillon sauterait la vérification des secteurs
	if req.Intro != nil && kind != pdf.ScopeFront {
		apiError(w, 400, "un brouillon d'introduction exige le périmètre front")
		return
	}
	ppi := req.PPI
	if ppi == 0 {
		ppi = defaultPreviewPPI
	}
	if ppi < minPreviewPPI || ppi > maxPreviewPPI {
		apiError(w, 400, "ppi hors de [%d, %d]", minPreviewPPI, maxPreviewPPI)
		return
	}
	who := s.requester(r)
	if !s.prev.allow(who, time.Now()) {
		w.Header().Set("Retry-After", "2")
		apiError(w, http.StatusTooManyRequests, "trop de demandes d'aperçu, patientez un instant")
		return
	}

	// La plus récente (du même compte) gagne : on annule son rendu en cours avant d'attendre son tour.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer s.prev.supersede(who, cancel)()
	s.prev.run.Lock()
	defer s.prev.run.Unlock()
	if ctx.Err() != nil {
		cancelled(w)
		return
	}

	t, th, err := s.previewModel(&req, kind, slug)
	if err != nil {
		previewModelError(w, err)
		return
	}
	defer func() { _ = th.Close() }()
	// un texte (page libre seule, introduction) : les erreurs des secteurs n'empêchent pas son aperçu.
	// L'introduction ne dépend que de topo.yaml (titre, langue…) : on ne vérifie que cela.
	issues := previewIssues(t)
	if req.Intro != nil {
		issues = previewIssuesMeta(t)
	}
	if len(issues) > 0 && kind != pdf.ScopePage {
		apiError(w, 400, "brouillon invalide : %s", issues[0])
		return
	}

	id, err := newPreviewID()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	base := s.previewBase()
	if err := os.MkdirAll(base, 0o755); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	out := filepath.Join(base, id)
	timeout := s.opts.TypstTimeout
	if timeout <= 0 {
		timeout = defaultPreviewTO
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: t, Theme: th, OutDir: out, Cache: s.cache, TypstTimeout: timeout,
		Logf: func(string, ...any) {}, PDFScope: req.Scope, PreviewPPI: ppi,
	}
	start := time.Now()
	if err := safefs.Adopt(out); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	renderFn := s.prev.render
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(ctx, rc); err != nil {
		_ = s.removePreviewDir(id)
		if ctx.Err() != nil {
			cancelled(w)
			return
		}
		apiError(w, 422, "%v", err)
		return
	}
	if ctx.Err() != nil {
		_ = s.removePreviewDir(id)
		cancelled(w)
		return
	}
	pages, err := listPreviewPages(out)
	if err != nil || len(pages) == 0 {
		_ = s.removePreviewDir(id)
		apiError(w, 500, "aucune page rendue")
		return
	}
	s.prunePreview(id)
	urls := make([]string, 0, len(pages))
	v := strconv.FormatInt(time.Now().UnixMilli(), 36)
	for _, p := range pages {
		urls = append(urls, "/api/preview/"+id+"/"+p+"?v="+v)
	}
	writeJSON(w, 200, map[string]any{
		"pages": urls, "ms": time.Since(start).Milliseconds(), "truncated": len(pages) >= pdf.MaxPreviewPages,
	})
}

// previewModelError répond à une erreur de previewModel.
func previewModelError(w http.ResponseWriter, err error) {
	var amb *errAmbiguous
	var bad *badRequest
	var inv *model.InvalidError
	switch {
	case errors.Is(err, errNotFound):
		apiError(w, 404, "secteur introuvable")
	case errors.As(err, &amb):
		apiError(w, 409, "%v", err)
	case errors.As(err, &bad), errors.As(err, &inv):
		apiError(w, 400, "%v", err)
	default:
		apiError(w, 500, "%v", err)
	}
}

// handlePhotoWidths : POST /api/photo-widths (même corps que /api/preview, périmètre
// sector:…). Largeur de chaque photo du secteur dans le PDF, en points, mesurée par
// Typst sur le brouillon (typst query, rien n'est rendu) : l'éditeur dessine tracés,
// cotations et pastilles à ces tailles, comme le PDF. Une mesure à la fois.
func (s *scope) handlePhotoWidths(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxPreviewBody)
	var req previewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	kind, slug, err := pdf.ParseScope(req.Scope)
	if err != nil || kind != pdf.ScopeSector {
		apiError(w, 400, "périmètre invalide (sector:<slug>)")
		return
	}
	s.prev.measureMu.Lock()
	defer s.prev.measureMu.Unlock()
	if r.Context().Err() != nil {
		return
	}
	t, th, err := s.previewModel(&req, kind, slug)
	if err != nil {
		previewModelError(w, err)
		return
	}
	defer func() { _ = th.Close() }()
	if issues := previewIssues(t); len(issues) > 0 {
		apiError(w, 400, "brouillon invalide : %s", issues[0])
		return
	}
	id, err := newPreviewID()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	base := filepath.Join(s.cacheDir, "measure")
	if err := os.MkdirAll(base, 0o755); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	out := filepath.Join(base, id)
	if err := safefs.Adopt(out); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = removeCacheDir(base, id) }()
	timeout := s.opts.TypstTimeout
	if timeout <= 0 {
		timeout = defaultPreviewTO
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: t, Theme: th, OutDir: out, Cache: s.cache, TypstTimeout: timeout,
		Logf: func(string, ...any) {}, PDFScope: req.Scope, PreviewPPI: minPreviewPPI}
	widths := map[string]float64{}
	if err := (pdf.Renderer{PhotoWidths: widths}).Render(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // client parti (ou attente du plafond abandonnée)
		}
		apiError(w, 422, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"widths": widths})
}

// previewModel construit, en mémoire, le topo et le thème du brouillon. Le thème
// renvoyé appartient à l'appelant (Close).
func (s *scope) previewModel(req *previewRequest, kind, slug string) (*model.Topo, *theme.Theme, error) {
	saved, _, err := s.loadTopo()
	if err != nil {
		return nil, nil, err
	}
	d := &model.Draft{}
	site, secSlug := "", slug
	if a, b, ok := strings.Cut(slug, "/"); ok {
		site, secSlug = a, b
	}
	if req.Sector != nil {
		_, sec, err := s.sectorPath(saved, site, secSlug)
		if err != nil {
			return nil, nil, err
		}
		edit, err := s.sectorEdit(saved, sec, req.Sector)
		if err != nil {
			return nil, nil, err
		}
		b, err := model.SectorYAML(sec.Path, edit)
		if err != nil {
			return nil, nil, err
		}
		d.Sectors = map[string][]byte{sec.Path: b}
	} else if kind == pdf.ScopeSector {
		if _, _, err := s.sectorPath(saved, site, secSlug); err != nil {
			return nil, nil, err
		}
	}
	if kind == pdf.ScopePage {
		st := saved.Site(site)
		if st == nil {
			return nil, nil, errNotFound
		}
		var pg *model.SitePage
		for i := range st.Pages {
			if st.Pages[i].Slug == secSlug {
				pg = &st.Pages[i]
			}
		}
		if pg == nil {
			return nil, nil, errNotFound
		}
		if req.Page != nil {
			if len(req.Page.Text) > model.MaxPageBytes {
				return nil, nil, badReqf("texte trop long (%d Ko au plus)", model.MaxPageBytes>>10)
			}
			d.Pages = map[string]string{pg.Abs: req.Page.Text}
		}
	}
	if req.Intro != nil {
		if req.Topo != nil {
			return nil, nil, badReqf("brouillon de l'introduction et de la page Topo à la fois")
		}
		if len(*req.Intro) > model.MaxIntroBytes {
			return nil, nil, badReqf("introduction trop longue (%d Ko au plus)", model.MaxIntroBytes>>10)
		}
		d.Intro = req.Intro
	}
	if s.v.provisional != "" {
		// topo provisoire (site dans aucun topo) : son topo.yaml n'existe qu'en mémoire
		if req.Topo != nil {
			return nil, nil, badReqf("ce site n'est dans aucun topo : il n'y a pas de page du topo à prévisualiser")
		}
		d.TopoYAML = s.provisionalTopoYAML(s.v.provisional)
	}
	if req.Topo != nil {
		te, st, se, err := s.splitTopoEdit(saved, req.Topo)
		if err != nil {
			return nil, nil, err
		}
		b, intro, err := model.TopoYAML(s.dir, te)
		if err != nil {
			return nil, nil, err
		}
		d.TopoYAML, d.Intro = b, intro
		if se != nil {
			sb, err := model.SiteYAML(s.dir, st, *se)
			if err != nil {
				return nil, nil, err
			}
			d.Sites = map[string][]byte{st.Path: sb}
		}
	}
	if req.Site != nil {
		st := saved.Site(req.Site.Slug)
		if st == nil {
			return nil, nil, errNotFound
		}
		if st.Implicit {
			return nil, nil, badReqf("un site implicite n'a pas de site.yaml : son brouillon est celui de la page Topo")
		}
		se, err := s.siteEditFrom(st, &req.Site.siteSaveRequest)
		if err != nil {
			return nil, nil, err
		}
		sb, err := model.SiteYAML(s.siteBase(st), st, se)
		if err != nil {
			return nil, nil, err
		}
		if d.Sites == nil {
			d.Sites = map[string][]byte{}
		}
		d.Sites[st.Path] = sb
	}
	t, err := model.LoadDraft(s.dir, d)
	if err != nil {
		return nil, nil, &badRequest{err: err}
	}
	var ov model.ThemeOverrides
	if req.Theme != nil {
		ov = *req.Theme
	}
	th, err := theme.Draft(s.dir, s.themeName(t), s.opts.AllowExternalTheme, ov)
	if err != nil {
		return nil, nil, err
	}
	return t, th, nil
}

func newPreviewID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// listPreviewPages liste les images rendues (p-01.png…), dans l'ordre des pages.
func listPreviewPages(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }() // lecture seule
	d, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = d.Close() }()
	entries, err := d.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && previewPageRe.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	// typst complète les numéros au nombre de chiffres du total : p-1…p-9 ou p-01…p-12
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) < len(out[j])
		}
		return out[i] < out[j]
	})
	return out, nil
}

func (s *Server) removePreviewDir(id string) error { return removeCacheDir(s.previewBase(), id) }

// removeCacheDir supprime le dossier de rendu id de base (et son marqueur).
func removeCacheDir(base, id string) error {
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()                   // suppression terminée
	_ = root.Remove(filepath.Base(safefs.MarkerPath(id))) // marqueur voisin du dossier
	return safefs.RemoveAll(root, id)
}

// prunePreview supprime les anciens dossiers de rendu : seuls les previewKeepDirs
// plus récents (dont keep) subsistent.
func (s *Server) prunePreview(keep string) {
	entries, err := os.ReadDir(s.previewBase())
	if err != nil {
		return
	}
	type dir struct {
		name string
		mod  time.Time
	}
	var dirs []dir
	for _, e := range entries {
		if !e.IsDir() || !previewIDRe.MatchString(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			dirs = append(dirs, dir{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].mod.After(dirs[j].mod) })
	for i, d := range dirs {
		if i >= previewKeepDirs && d.name != keep {
			_ = s.removePreviewDir(d.name)
		}
	}
}

// clearPreview supprime tous les rendus (arrêt du serveur).
func (s *Server) clearPreview() {
	_ = os.RemoveAll(s.previewBase())
}

// handlePreviewImage : GET /api/preview/{id}/{name} — une page rendue. Le nom
// est contrôlé par expression régulière et lu par os.Root : rien hors du
// dossier d'aperçu n'est atteignable.
func (s *Server) handlePreviewImage(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	if !previewIDRe.MatchString(id) || !previewPageRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	servePreviewPage(w, r, s.previewBase(), id, name)
}

// servePreviewPage sert la page rendue base/dir/name (PNG) ; dir et name sont déjà contrôlés par
// expression régulière, et os.Root empêche de sortir de base. Aperçus HTML et PDF.
func servePreviewPage(w http.ResponseWriter, r *http.Request, base, dir, name string) {
	root, err := os.OpenRoot(base)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }() // lecture seule
	f, err := root.Open(dir + "/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, name, st.ModTime(), f)
}
