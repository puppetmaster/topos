package editor

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/safefs"
)

// PDF complet à la demande : POST /api/pdf (ou /api/t/{topo}/pdf).
//
// Sans --pdf, le serveur ne tient pas le PDF des topos à jour. Cette route construit
// celui de CE topo (rebuildPDF, le moteur de --pdf) ou attend la construction déjà en
// cours, puis répond { url, ms } : l'adresse du PDF sur le port d'aperçu (GET /topo.pdf
// ou /<topo>/topo.pdf, en lecture seule). La requête dure le temps de la construction
// (une dizaine de secondes pour quarante pages). Un PDF déjà à jour est renvoyé tout
// de suite ; un PDF obsolète (fichiers modifiés depuis) est reconstruit.

// typstAvailable : typst est dans le PATH (sans lui, aucun PDF).
func typstAvailable() bool {
	_, err := pdf.TypstPath()
	return err == nil
}

func (s *scope) handlePDFBuild(w http.ResponseWriter, r *http.Request) {
	if s.v.provisional != "" {
		apiError(w, 400, "aperçu provisoire : aucun topo n'utilise ce site ; créez un topo pour obtenir son PDF")
		return
	}
	var q struct {
		Lang    string `json:"lang"`    // langue publiée autre que la principale (vide : la principale)
		Booklet string `json:"booklet"` // site dont on veut le fascicule des voies choisies (vide : le PDF complet)
		Poster  string `json:"poster"`  // site dont on veut l'affiche
		V1955   bool   `json:"v1955"`   // la version « 1955 » proposée en plus (render.Version1955)
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&q) // corps vide ou ancien client : la principale
	if q.Booklet != "" {
		s.handleSitePieceBuild(w, r, bookletPiece, q.Booklet, q.Lang)
		return
	}
	if q.Poster != "" {
		s.handleSitePieceBuild(w, r, posterPiece, q.Poster, q.Lang)
		return
	}
	if q.V1955 {
		s.handle1955Build(w, r, q.Lang)
		return
	}
	if q.Lang != "" {
		s.handleLangPDFBuild(w, r, q.Lang)
		return
	}
	start := time.Now()
	if err := s.ensurePDF(r.Context(), s.v); err != nil {
		switch {
		case r.Context().Err() != nil:
			return // le client est parti
		case errors.Is(err, exec.ErrNotFound):
			apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour obtenir le PDF")
		case errors.Is(err, errPDFChanging):
			apiError(w, http.StatusConflict, "%v", err)
		default:
			apiError(w, http.StatusUnprocessableEntity, "%v", err)
		}
		return
	}
	s.v.mu.RLock()
	gen := s.v.pdfFor
	s.v.mu.RUnlock()
	writeJSON(w, 200, map[string]any{
		"url": "/topo.pdf?v=" + strconv.FormatInt(gen, 36) + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"ms":  time.Since(start).Milliseconds(),
	})
}

// PDF complet dans une autre langue publiée (POST /api/pdf {lang}) : construit à la demande dans le cache, servi
// par GET /api/pdf/{lang} (en lecture seule). Une construction à la fois par topo, comme pour l'imprimerie.

func (s *scope) langPDFDir(lang string) string {
	return filepath.Join(s.cacheDir, "pdf-"+s.v.key+"."+lang)
}

// langTopo : le topo de la vue, sans ses brouillons, dans lang (une langue publiée autre que la principale).
func (s *scope) langTopo(lang string) (*model.Topo, *model.Topo, error) {
	t, _, err := s.loadView(s.v)
	if err != nil {
		return nil, nil, err
	}
	if !slices.Contains(t.PublishedLangs()[1:], lang) {
		return nil, nil, i18n.Errorf("langue %q non publiée par ce topo", lang)
	}
	return t, t.Localized(lang), nil
}

func (s *scope) handleLangPDFBuild(w http.ResponseWriter, r *http.Request, lang string) {
	if !typstAvailable() && s.renderPDF == nil {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour obtenir le PDF")
		return
	}
	t, th, err := s.loadView(s.v)
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if !slices.Contains(t.PublishedLangs()[1:], lang) {
		apiError(w, 400, "langue %q non publiée par ce topo", lang)
		return
	}
	if issues := previewIssues(t); len(issues) > 0 {
		apiError(w, http.StatusUnprocessableEntity, "topo invalide : %s", issues[0])
		return
	}
	if t, err = t.WithoutDrafts(); err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if !s.v.printMu.TryLock() {
		apiError(w, http.StatusConflict, "une construction de PDF est déjà en cours pour ce topo")
		return
	}
	defer s.v.printMu.Unlock()
	start := time.Now()
	dir := s.langPDFDir(lang)
	if err := safefs.Adopt(dir); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var logs []string
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: t.Localized(lang), Theme: th, OutDir: dir, Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		s.logf("PDF (%s) de %s : %v", lang, s.v.key, err)
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	s.logf("PDF (%s) de %s en %s", lang, s.v.key, time.Since(start).Round(time.Millisecond))
	// adresse relative au topo courant : l'éditeur y ajoute /t/<topo> (ctxURL)
	writeJSON(w, 200, map[string]any{
		"url": "/api/pdf/" + lang + "?v=" + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"api": true, "ms": time.Since(start).Milliseconds(),
	})
}

func (s *scope) handleLangPDF(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !model.ValidLangCode(lang) {
		apiError(w, 404, "PDF introuvable")
		return
	}
	_, tl, err := s.langTopo(lang)
	if err != nil {
		apiError(w, 404, "%v", err)
		return
	}
	p := filepath.Join(s.langPDFDir(lang), tl.FileBase()+".pdf")
	if _, err := os.Stat(p); err != nil {
		apiError(w, http.StatusNotFound, "PDF introuvable : construisez-le d'abord (Aperçu ▾)")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+tl.FileBase()+`.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}

// Fascicule des voies choisies et affiche d'un site (POST /api/pdf {booklet: <site>} ou {poster: <site>}) : construits à la
// demande dans le cache, servis par GET /api/booklet/{site} et /api/poster/{site}. Sans publication ni compte.

// sitePiece : un petit PDF tiré d'un site. route : son adresse et son dossier de cache ; name : pour le journal ; topo : ce
// qu'il rend (nil : rien pour ce site) ; refuse : pourquoi le demander est une erreur, avant ou après topo.
type sitePiece struct {
	route, name, scope string
	topo               func(t *model.Topo, site string) *model.Topo
	off                func(t *model.Topo) string // message si le topo n'en propose pas du tout ("" : il en propose)
	none               string                     // message (site) si ce site n'en a pas
	missing            string                     // message s'il n'est pas construit
}

var bookletPiece = sitePiece{route: "booklet", name: "fascicule", scope: pdf.ScopeChoices, topo: pdf.BookletTopo,
	off: func(t *model.Topo) string {
		if t.PDF.Booklet {
			return ""
		}
		return i18n.K("le fascicule des voies choisies n'est pas activé : cochez « Fascicule des voies choisies » dans les réglages du topo")
	},
	none:    i18n.K("aucun fascicule pour le site %q : choisissez d'abord des voies (« Voie choisie » dans la fiche d'une voie)"),
	missing: i18n.K("fascicule introuvable : construisez-le d'abord (Aperçu ▾)"),
}

var posterPiece = sitePiece{route: "poster", name: "affiche", scope: pdf.ScopePoster, topo: (*model.Topo).PosterTopo,
	off:     func(*model.Topo) string { return "" },
	none:    i18n.K("aucune affiche pour le site %q : demandez-la dans les informations du site"),
	missing: i18n.K("affiche introuvable : construisez-la d'abord (Aperçu ▾)"),
}

func (s *scope) pieceDir(p sitePiece, site, lang string) string {
	d := p.route + "-" + s.v.key + "_" + site
	if lang != "" {
		d += "." + lang
	}
	return filepath.Join(s.cacheDir, d)
}

// bookletLang : langue demandée du fascicule, "" pour la principale (ou si lang est la principale) ;
// ok faux si le topo ne publie pas cette langue.
func bookletLang(t *model.Topo, lang string) (string, bool) {
	if lang == "" || lang == t.Lang {
		return "", true
	}
	return lang, slices.Contains(t.PublishedLangs()[1:], lang)
}

func (s *scope) handleSitePieceBuild(w http.ResponseWriter, r *http.Request, p sitePiece, site, lang string) {
	if !typstAvailable() && s.renderPDF == nil {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour obtenir le PDF")
		return
	}
	t, th, err := s.loadView(s.v)
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if issues := previewIssues(t); len(issues) > 0 {
		apiError(w, http.StatusUnprocessableEntity, "topo invalide : %s", issues[0])
		return
	}
	if t, err = t.WithoutDrafts(); err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	lang, ok := bookletLang(t, lang)
	if !ok {
		apiError(w, 400, "langue %q non publiée par ce topo", lang)
		return
	}
	if msg := p.off(t); msg != "" {
		apiError(w, 400, "%v", i18n.New(msg))
		return
	}
	tb := p.topo(t.Localized(lang), site)
	if tb == nil {
		apiError(w, 400, p.none, site)
		return
	}
	if !s.v.printMu.TryLock() {
		apiError(w, http.StatusConflict, "une construction de PDF est déjà en cours pour ce topo")
		return
	}
	defer s.v.printMu.Unlock()
	start := time.Now()
	dir := s.pieceDir(p, site, lang)
	if err := safefs.Adopt(dir); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var logs []string
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: tb, Theme: th, OutDir: dir, Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		PDFScope: p.scope, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		s.logf("%s (%s) de %s : %v", p.name, site+langSuffix(lang), s.v.key, err)
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	s.logf("%s (%s) de %s en %s", p.name, site+langSuffix(lang), s.v.key, time.Since(start).Round(time.Millisecond))
	u := "/api/" + p.route + "/" + site + "?"
	if lang != "" {
		u += "lang=" + lang + "&"
	}
	writeJSON(w, 200, map[string]any{
		"url": u + "v=" + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"api": true, "ms": time.Since(start).Milliseconds(),
	})
}

func (s *scope) handleBooklet(w http.ResponseWriter, r *http.Request) {
	s.serveSitePiece(w, r, bookletPiece)
}

func (s *scope) handlePoster(w http.ResponseWriter, r *http.Request) {
	s.serveSitePiece(w, r, posterPiece)
}

func (s *scope) serveSitePiece(w http.ResponseWriter, r *http.Request, p sitePiece) {
	site := r.PathValue("site")
	if !model.ValidSlug(site) {
		apiError(w, 404, "PDF introuvable")
		return
	}
	t, _, err := s.loadView(s.v)
	if err != nil {
		apiError(w, 404, "%v", err)
		return
	}
	lang, ok := bookletLang(t, r.URL.Query().Get("lang"))
	if !ok {
		apiError(w, 404, "PDF introuvable")
		return
	}
	tb := p.topo(t.Localized(lang), site)
	if tb == nil {
		apiError(w, 404, "PDF introuvable")
		return
	}
	file := filepath.Join(s.pieceDir(p, site, lang), tb.FileBase()+".pdf")
	if _, err := os.Stat(file); err != nil {
		apiError(w, http.StatusNotFound, "%v", i18n.New(p.missing))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+tb.FileBase()+`.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, file)
}

// Version « 1955 » du topo complet (POST /api/pdf {v1955, lang}) : construite à la demande dans le cache, servie par
// GET /api/pdf-1955. Une construction à la fois par topo, comme les autres.

func (s *scope) dir1955(lang string) string {
	return filepath.Join(s.cacheDir, "pdf1955-"+s.v.key+"."+cmp.Or(lang, "_"))
}

func (s *scope) handle1955Build(w http.ResponseWriter, r *http.Request, lang string) {
	if !typstAvailable() && s.renderPDF == nil {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour obtenir le PDF")
		return
	}
	t, th, err := s.loadView(s.v)
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if issues := previewIssues(t); len(issues) > 0 {
		apiError(w, http.StatusUnprocessableEntity, "topo invalide : %s", issues[0])
		return
	}
	if t, err = t.WithoutDrafts(); err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	lang, ok := bookletLang(t, lang)
	if !ok {
		apiError(w, 400, "langue %q non publiée par ce topo", lang)
		return
	}
	if !s.v.printMu.TryLock() {
		apiError(w, http.StatusConflict, "une construction de PDF est déjà en cours pour ce topo")
		return
	}
	defer s.v.printMu.Unlock()
	start := time.Now()
	dir := s.dir1955(lang)
	var logs []string
	rc, closeTheme, err := render.Version1955(&render.Context{NoSystemFonts: s.noSystemFonts(), Topo: t.Localized(lang), Theme: th, OutDir: dir, Cache: s.cache,
		TypstTimeout: s.opts.TypstTimeout, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }})
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer closeTheme()
	if rc == nil {
		apiError(w, 400, "pas de version 1955 à construire : cochez « Proposer aussi la version 1955 » (Apparence) et dessinez au moins une falaise (dans un secteur : « + Ajouter › Dessin de la falaise »)")
		return
	}
	if err := safefs.Adopt(dir); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		s.logf("PDF 1955%s de %s : %v", langSuffix(lang), s.v.key, err)
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	s.logf("PDF 1955%s de %s en %s", langSuffix(lang), s.v.key, time.Since(start).Round(time.Millisecond))
	u := "/api/pdf-1955?"
	if lang != "" {
		u += "lang=" + lang + "&"
	}
	writeJSON(w, 200, map[string]any{
		"url": u + "v=" + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"api": true, "ms": time.Since(start).Milliseconds(),
	})
}

func (s *scope) handle1955(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadView(s.v)
	if err != nil {
		apiError(w, 404, "%v", err)
		return
	}
	lang, ok := bookletLang(t, r.URL.Query().Get("lang"))
	if !ok {
		apiError(w, 404, "PDF introuvable")
		return
	}
	name := t.Localized(lang).FileBase() + ".pdf"
	p := filepath.Join(s.dir1955(lang), name)
	if _, err := os.Stat(p); err != nil {
		apiError(w, http.StatusNotFound, "PDF introuvable : construisez-le d'abord (Aperçu ▾)")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+strings.TrimSuffix(name, ".pdf")+`-1955.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}

// langSuffix : " en" après le site, pour les journaux ("" : langue principale).
func langSuffix(lang string) string {
	if lang == "" {
		return ""
	}
	return ", " + lang
}
