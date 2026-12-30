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
		V1955   bool   `json:"v1955"`   // la version « 1955 » proposée en plus (render.Version1955)
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&q) // corps vide ou ancien client : la principale
	if q.Booklet != "" {
		s.handleBookletBuild(w, r, q.Booklet, q.Lang)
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

// Fascicule des voies choisies d'un site (POST /api/pdf {booklet: <site>}) : construit à la demande dans le cache,
// servi par GET /api/booklet/{site}. Sans publication ni compte.

func (s *scope) bookletDir(site, lang string) string {
	d := "booklet-" + s.v.key + "_" + site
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

func (s *scope) handleBookletBuild(w http.ResponseWriter, r *http.Request, site, lang string) {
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
	if !t.PDF.Booklet {
		apiError(w, 400, "le fascicule des voies choisies n'est pas activé : cochez « Fascicule des voies choisies » dans les réglages du topo")
		return
	}
	tb := pdf.BookletTopo(t.Localized(lang), site)
	if tb == nil {
		apiError(w, 400, "aucun fascicule pour le site %q : choisissez d'abord des voies (« Voie choisie » dans la fiche d'une voie)", site)
		return
	}
	if !s.v.printMu.TryLock() {
		apiError(w, http.StatusConflict, "une construction de PDF est déjà en cours pour ce topo")
		return
	}
	defer s.v.printMu.Unlock()
	start := time.Now()
	dir := s.bookletDir(site, lang)
	if err := safefs.Adopt(dir); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var logs []string
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: tb, Theme: th, OutDir: dir, Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		PDFScope: pdf.ScopeChoices, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		s.logf("fascicule (%s) de %s : %v", site+langSuffix(lang), s.v.key, err)
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	s.logf("fascicule (%s) de %s en %s", site+langSuffix(lang), s.v.key, time.Since(start).Round(time.Millisecond))
	u := "/api/booklet/" + site + "?"
	if lang != "" {
		u += "lang=" + lang + "&"
	}
	writeJSON(w, 200, map[string]any{
		"url": u + "v=" + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"api": true, "ms": time.Since(start).Milliseconds(),
	})
}

func (s *scope) handleBooklet(w http.ResponseWriter, r *http.Request) {
	site := r.PathValue("site")
	if !model.ValidSlug(site) {
		apiError(w, 404, "fascicule introuvable")
		return
	}
	t, _, err := s.loadView(s.v)
	if err != nil {
		apiError(w, 404, "%v", err)
		return
	}
	lang, ok := bookletLang(t, r.URL.Query().Get("lang"))
	if !ok {
		apiError(w, 404, "fascicule introuvable")
		return
	}
	tb := pdf.BookletTopo(t.Localized(lang), site)
	if tb == nil {
		apiError(w, 404, "fascicule introuvable")
		return
	}
	p := filepath.Join(s.bookletDir(site, lang), tb.FileBase()+".pdf")
	if _, err := os.Stat(p); err != nil {
		apiError(w, http.StatusNotFound, "fascicule introuvable : construisez-le d'abord (Aperçu ▾)")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+tb.FileBase()+`.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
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
		apiError(w, 400, "pas de version 1955 à construire : cochez « Proposer aussi la version 1955 » (Apparence) et dessinez au moins une falaise (outil Schéma)")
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
