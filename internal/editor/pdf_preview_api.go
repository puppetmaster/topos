package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png" // taille des pages rendues
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Aperçu des pages PDF d'UN secteur, avec la position de chacun de ses blocs :
//
//	GET /api/pdf-preview/{site}/{secteur}[?ppi=N]   (ou /api/t/{topo}/pdf-preview/…)
//	  -> { pages: [{url, w, h}], elements: [pdf.Element…], displaced: [pdf.Element…], layout: [pdf.Element…], page_w_mm, page_h_mm, ms, cached, truncated }
//	GET /api/pdf-preview-img/{clé}/{p-N.png}
//
// Le secteur ENREGISTRÉ est rendu seul (Topo.ForSector : ni couverture ni pages de site),
// par Typst, en une image PNG par page (w, h en pixels) ; les éléments (pdf.Element, en
// mm depuis le coin haut gauche de la page) viennent de « typst query » sur le même
// gabarit. Les rendus sont mis en cache dans <cache>/pdf-preview/<clé> ; la clé est
// l'empreinte du contenu envoyé à Typst (données, gabarit, images, polices, résolution) :
// un secteur inchangé est servi sans recompilation. Les adresses des images sont
// relatives au serveur ; aucun chemin du disque n'est renvoyé. « displaced » : les
// illustrations posées ailleurs que là où on les voulait (Kind displaced, voir pdf.Element) ;
// « layout » : la disposition voulue que la mise en page n'a pas pu suivre (Kind layout),
// à part des blocs : elles n'ont pas de cadre.

const (
	pdfPreviewKeep    = 24               // rendus conservés dans le cache
	pdfPreviewTmpAge  = 10 * time.Minute // un dossier de travail plus ancien est abandonné
	defaultPDFPrevPPI = 80
)

var errPDFPreviewSkip = pdf.ErrSkipCompile

// pdfPreviewPage : une page rendue (nom du fichier PNG, taille en pixels).
type pdfPreviewPage struct {
	Name string `json:"name"`
	W    int    `json:"w"`
	H    int    `json:"h"`
}

// pdfPreviewURL : une page dans la réponse (adresse de l'image, taille en pixels).
type pdfPreviewURL struct {
	URL string `json:"url"`
	W   int    `json:"w"`
	H   int    `json:"h"`
}

// pdfPreviewMeta : ce qui est gardé à côté des images d'un rendu (meta.json).
type pdfPreviewMeta struct {
	Pages    []pdfPreviewPage `json:"pages"`
	Elements []pdf.Element    `json:"elements"`
	Moved    []pdf.Element    `json:"displaced,omitempty"`
	Layout   []pdf.Element    `json:"layout,omitempty"`
	PageW    float64          `json:"page_w_mm"`
	PageH    float64          `json:"page_h_mm"`
	Cut      bool             `json:"truncated,omitempty"`
}

func (s *Server) pdfPreviewBase() string { return filepath.Join(s.cacheDir, "pdf-preview") }

func (s *scope) handlePDFPreview(w http.ResponseWriter, r *http.Request) {
	site, sector := r.PathValue("site"), r.PathValue("sector")
	if !model.ValidSlug(site) || !model.ValidSlug(sector) {
		apiError(w, 400, "site ou secteur invalide")
		return
	}
	ppi := defaultPDFPrevPPI
	if v := r.URL.Query().Get("ppi"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minPreviewPPI || n > maxPreviewPPI {
			apiError(w, 400, "ppi hors de [%d, %d]", minPreviewPPI, maxPreviewPPI)
			return
		}
		ppi = n
	}
	if !typstAvailable() {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour voir l'aperçu PDF")
		return
	}
	if !s.prev.allow(time.Now()) {
		w.Header().Set("Retry-After", "2")
		apiError(w, http.StatusTooManyRequests, "trop de demandes d'aperçu, patientez un instant")
		return
	}
	s.prev.run.Lock() // un seul rendu typst à la fois, avec l'aperçu du brouillon
	defer s.prev.run.Unlock()
	if r.Context().Err() != nil {
		return
	}

	t, th, err := s.previewModel(&previewRequest{}, pdf.ScopeSector, site+"/"+sector)
	if err != nil {
		var amb *errAmbiguous
		var bad *badRequest
		switch {
		case errors.Is(err, errNotFound):
			apiError(w, 404, "secteur introuvable")
		case errors.As(err, &amb), errors.As(err, &bad):
			apiError(w, 409, "%v", err)
		default:
			apiError(w, 500, "%v", scrubPaths(err.Error()))
		}
		return
	}
	defer func() { _ = th.Close() }()
	sub := t.ForSector(site, sector)
	if sub == nil {
		apiError(w, 404, "secteur introuvable")
		return
	}
	if issues := previewIssues(sub); len(issues) > 0 {
		apiError(w, 400, "secteur invalide : %s", issues[0])
		return
	}

	base := s.pdfPreviewBase()
	if err := os.MkdirAll(base, 0o755); err != nil {
		apiError(w, 500, "%v", scrubPaths(err.Error()))
		return
	}
	s.prunePDFPreview()
	id, err := newPreviewID()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	tmp := filepath.Join(base, "tmp-"+id)
	defer func() { _ = safefs.RemoveOutput(tmp) }()
	timeout := s.opts.TypstTimeout
	if timeout <= 0 {
		timeout = defaultPreviewTO
	}
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(),
		Topo: sub, Theme: th, OutDir: tmp, Cache: s.cache, TypstTimeout: timeout,
		Logf: func(string, ...any) {}, PDFScope: "sector:" + site + "/" + sector, PreviewPPI: ppi,
	}
	start := time.Now()
	key, cached := "", false
	rd := pdf.Renderer{BeforeCompile: func(rc *render.Context) error {
		k, err := pdfPreviewKey(rc.OutDir, ppi)
		if err != nil {
			return err
		}
		key = k
		if _, err := os.Stat(filepath.Join(base, key, "meta.json")); err == nil {
			cached = true
			return errPDFPreviewSkip
		}
		return nil
	}}
	renderFn := s.prev.render
	if renderFn == nil {
		renderFn = rd.Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		switch {
		case r.Context().Err() != nil:
		case errors.Is(err, exec.ErrNotFound):
			apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour voir l'aperçu PDF")
		default:
			apiError(w, 422, "%v", scrubPaths(err.Error()))
		}
		return
	}
	if key == "" {
		apiError(w, 500, "aperçu : rendu sans empreinte")
		return
	}
	dir := filepath.Join(base, key)
	var meta pdfPreviewMeta
	if cached {
		b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err == nil {
			err = json.Unmarshal(b, &meta)
		}
		if err != nil {
			apiError(w, 500, "cache d'aperçu illisible")
			return
		}
		now := time.Now()
		_ = os.Chtimes(dir, now, now) // le plus récemment servi est gardé
	} else {
		if meta, err = s.finishPDFPreview(r, rc, sub, site, dir); err != nil {
			if r.Context().Err() == nil {
				apiError(w, 422, "%v", scrubPaths(err.Error()))
			}
			return
		}
	}
	pages := make([]pdfPreviewURL, len(meta.Pages))
	for i, p := range meta.Pages {
		pages[i] = pdfPreviewURL{URL: "/api/pdf-preview-img/" + key + "/" + p.Name, W: p.W, H: p.H}
	}
	writeJSON(w, 200, map[string]any{
		"pages": pages, "elements": meta.Elements, "displaced": nonNilEls(meta.Moved), "layout": nonNilEls(meta.Layout), "page_w_mm": meta.PageW, "page_h_mm": meta.PageH,
		"truncated": meta.Cut, "cached": cached, "ms": time.Since(start).Milliseconds(),
	})
}

// finishPDFPreview range le rendu de tmp dans le cache (<base>/<clé>) : lit les éléments,
// copie les pages et écrit meta.json en dernier (sa présence signale un rendu complet).
func (s *scope) finishPDFPreview(r *http.Request, rc *render.Context, sub *model.Topo, site, dir string) (pdfPreviewMeta, error) {
	var meta pdfPreviewMeta
	names, err := listPreviewPages(rc.OutDir)
	if err != nil || len(names) == 0 {
		return meta, errors.New("aucune page rendue")
	}
	els, err := pdf.QueryElements(r.Context(), rc)
	if err != nil {
		return meta, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return meta, err
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(rc.OutDir, n))
		if err != nil {
			return meta, err
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return meta, fmt.Errorf("page %s illisible : %w", n, err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
			return meta, err
		}
		meta.Pages = append(meta.Pages, pdfPreviewPage{Name: n, W: cfg.Width, H: cfg.Height})
	}
	for _, e := range els {
		if e.Kind == "layout" { // sans cadre : gardé quelle que soit sa page
			e.Site = site
			meta.Layout = append(meta.Layout, e)
			continue
		}
		if e.Kind == "displaced" { // sans cadre : gardé quelle que soit sa page
			e.Site = site
			meta.Moved = append(meta.Moved, e)
			continue
		}
		if e.Page >= 1 && e.Page <= len(meta.Pages) { // les pages au-delà du plafond n'ont pas d'image
			e.Site = site
			meta.Elements = append(meta.Elements, e)
		}
	}
	meta.PageW, meta.PageH = pdf.PageSizeMM(sub)
	meta.Cut = len(names) >= pdf.MaxPreviewPages
	b, err := json.Marshal(meta)
	if err != nil {
		return meta, err
	}
	return meta, os.WriteFile(filepath.Join(dir, "meta.json"), b, 0o644)
}

// nonNilEls : une liste vide plutôt que null dans la réponse JSON.
func nonNilEls(l []pdf.Element) []pdf.Element {
	if l == nil {
		return []pdf.Element{}
	}
	return l
}

// pdfPreviewKey : empreinte du contenu envoyé à Typst (données, gabarit, images, noms et
// tailles des polices) et de la résolution ; 16 caractères hexadécimaux.
func pdfPreviewKey(dir string, ppi int) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "pdf-preview/1 ppi=%d\n", ppi)
	for _, n := range []string{"data.json", "topo.typ"} {
		f, err := os.Open(filepath.Join(dir, n))
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return "", err
		}
	}
	for _, sub := range []string{"img", "fonts"} {
		var names []string
		err := filepath.WalkDir(filepath.Join(dir, sub), func(p string, d os.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			names = append(names, p)
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		sort.Strings(names)
		for _, p := range names {
			rel, _ := filepath.Rel(dir, p)
			fmt.Fprintf(h, "%s\n", filepath.ToSlash(rel))
			f, err := os.Open(p)
			if err != nil {
				return "", err
			}
			if sub == "img" { // le contenu des images ; les polices : nom et taille suffisent
				_, err = io.Copy(h, f)
			} else if st, e := f.Stat(); e == nil {
				fmt.Fprintf(h, "%d\n", st.Size())
			}
			_ = f.Close()
			if err != nil {
				return "", err
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// prunePDFPreview garde les pdfPreviewKeep rendus les plus récents et supprime les
// dossiers de travail abandonnés (tmp-…).
func (s *Server) prunePDFPreview() {
	base := s.pdfPreviewBase()
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	type dir struct {
		name string
		mod  time.Time
	}
	var keep []dir
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() {
			continue
		}
		switch {
		case previewIDRe.MatchString(e.Name()):
			keep = append(keep, dir{e.Name(), info.ModTime()})
		case strings.HasPrefix(e.Name(), "tmp-") && time.Since(info.ModTime()) > pdfPreviewTmpAge:
			_ = safefs.RemoveOutput(filepath.Join(base, e.Name()))
		}
	}
	sort.Slice(keep, func(i, j int) bool { return keep[i].mod.After(keep[j].mod) })
	for i, d := range keep {
		if i >= pdfPreviewKeep {
			_ = os.RemoveAll(filepath.Join(base, d.name))
		}
	}
}

// handlePDFPreviewImage : GET /api/pdf-preview-img/{clé}/{p-N.png} — une page rendue.
// La clé et le nom sont contrôlés par expression régulière et lus par os.Root.
func (s *Server) handlePDFPreviewImage(w http.ResponseWriter, r *http.Request) {
	key, name := r.PathValue("key"), r.PathValue("name")
	if !previewIDRe.MatchString(key) || !previewPageRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(s.pdfPreviewBase())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }() // lecture seule
	f, err := root.Open(key + "/" + name)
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
