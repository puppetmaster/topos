package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"archive/zip"
	"encoding/json"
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

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/safefs"
)

// PDF pour une imprimerie, depuis l'éditeur : POST /api/print (ou /api/t/{topo}/print) construit les
// fichiers de `croquis build --print` dans le cache du serveur, les met dans une archive zip et répond
// { url, pages, spine, ms } ; GET /api/print.zip télécharge cette archive. Rien n'est écrit dans le
// dossier du topo ni publié sur le site : c'est un téléchargement immédiat.

// ghostscriptAvailable : gs est dans le PATH (PDF/X-4 CMJN).
func ghostscriptAvailable() bool {
	_, err := exec.LookPath("gs")
	return err == nil
}

type printReq struct {
	Bleed   *float64 `json:"bleed"`
	Binding *float64 `json:"binding"`
	Spine   float64  `json:"spine"`
	Paper   float64  `json:"paper"`
	PDFX    bool     `json:"pdfx"`
	Lang    string   `json:"lang"` // langue publiée autre que la principale (vide : la principale)
}

// printOpts : réglages de la demande, valeurs par défaut comprises ; erreur si hors bornes.
func (q printReq) printOpts() (*render.Print, error) {
	p := &render.Print{Bleed: render.PrintBleed, Binding: render.PrintBinding, Spine: q.Spine, Paper: q.Paper, PDFX: q.PDFX}
	if q.Bleed != nil {
		p.Bleed = *q.Bleed
	}
	if q.Binding != nil {
		p.Binding = *q.Binding
	}
	if p.Paper == 0 {
		p.Paper = render.PrintPaper
	}
	switch {
	case p.Bleed < 0 || p.Bleed > 10:
		return nil, i18n.New("fond perdu : de 0 à 10 mm")
	case p.Binding < 0 || p.Binding > 20:
		return nil, i18n.New("marge de reliure : de 0 à 20 mm")
	case p.Spine < 0 || p.Spine > 100:
		return nil, i18n.New("épaisseur du dos : de 0 à 100 mm")
	case p.Paper < 0.03 || p.Paper > 1:
		return nil, i18n.New("épaisseur d'une feuille : de 0,03 à 1 mm")
	}
	return p, nil
}

func (s *scope) printDir() string { return filepath.Join(s.cacheDir, "print-"+s.v.key) }

func (s *scope) handlePrintBuild(w http.ResponseWriter, r *http.Request) {
	if s.v.provisional != "" {
		apiError(w, 400, "aperçu provisoire : aucun topo n'utilise ce site ; créez un topo pour l'imprimer")
		return
	}
	var q printReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&q); err != nil {
		apiError(w, 400, "demande illisible : %v", err)
		return
	}
	opts, err := q.printOpts()
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	if !typstAvailable() {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour obtenir le PDF")
		return
	}
	if opts.PDFX && !ghostscriptAvailable() {
		apiError(w, http.StatusNotImplemented, "PDF/X-4 : Ghostscript (gs) est introuvable sur cette machine")
		return
	}
	// une construction à la fois par topo (les images en haute définition occupent la mémoire)
	if !s.v.printMu.TryLock() {
		apiError(w, http.StatusConflict, "une préparation pour l'imprimerie est déjà en cours pour ce topo")
		return
	}
	defer s.v.printMu.Unlock()
	start := time.Now()
	t, th, err := s.loadView(s.v)
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if issues := previewIssues(t); len(issues) > 0 {
		apiError(w, http.StatusUnprocessableEntity, "topo invalide : %s", issues[0])
		return
	}
	t, err = t.WithoutDrafts()
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if q.Lang != "" {
		if !slices.Contains(t.PublishedLangs()[1:], q.Lang) {
			apiError(w, 400, "langue %q non publiée par ce topo", q.Lang)
			return
		}
		t = t.Localized(q.Lang)
	}
	dir := s.printDir()
	if err := safefs.Adopt(dir); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var logs []string
	rc := &render.Context{NoSystemFonts: s.noSystemFonts(), Topo: t, Theme: th, OutDir: dir, Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }, Print: opts}
	renderFn := s.renderPDF
	if renderFn == nil {
		renderFn = (pdf.Renderer{}).Render
	}
	if err := renderFn(r.Context(), rc); err != nil {
		if r.Context().Err() != nil {
			return // le client est parti
		}
		s.logf("PDF (imprimerie) de %s : %v", s.v.key, err)
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	spec, err := os.ReadFile(filepath.Join(dir, t.FileBase()+pdf.PrintSpecs))
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	files := []string{t.FileBase() + pdf.PrintInterior, t.FileBase() + pdf.PrintCover}
	if opts.PDFX {
		for _, f := range files[:2] {
			files = append(files, strings.TrimSuffix(f, ".pdf")+pdf.PrintX4+".pdf")
		}
	}
	files = append(files, t.FileBase()+pdf.PrintSpecs)
	if err := writePrintZip(filepath.Join(dir, "imprimerie.zip"), dir, t.FileBase()+"-imprimerie", files); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	pages, _ := strconv.Atoi(specValue(string(spec), "Pages intérieures : "))
	s.logf("PDF (imprimerie) de %s en %s", s.v.key, time.Since(start).Round(time.Millisecond))
	// adresse relative au topo courant : l'éditeur y ajoute /t/<topo> (ctxURL)
	url := "/api/print.zip?v=" + strconv.FormatInt(time.Now().UnixMilli(), 36)
	if q.Lang != "" {
		url += "&lang=" + q.Lang
	}
	writeJSON(w, 200, map[string]any{
		"url": url, "name": t.FileBase() + "-imprimerie.zip", "pages": pages, "spine": pdf.SpineWidth(pages, opts),
		"spec": string(spec), "low": append([]render.LowPhoto{}, opts.Low...), "ms": time.Since(start).Milliseconds(),
	})
}

// specValue : début de la valeur d'une ligne du récapitulatif (« Pages intérieures : 80 (…) » → « 80 »).
func specValue(spec, prefix string) string {
	for line := range strings.SplitSeq(spec, "\n") {
		if v, ok := strings.CutPrefix(line, prefix); ok {
			v, _, _ = strings.Cut(v, " ")
			return v
		}
	}
	return ""
}

// writePrintZip : archive des fichiers de dir, rangés dans le dossier base de l'archive. Les PDF sont
// déjà compressés : ils sont stockés tels quels (archive faite en un instant).
func writePrintZip(out, dir, base string, files []string) (err error) {
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	zw := zip.NewWriter(f)
	for _, name := range files {
		src, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		method := zip.Store
		if strings.HasSuffix(name, ".txt") {
			method = zip.Deflate
		}
		dst, err := zw.CreateHeader(&zip.FileHeader{Name: base + "/" + name, Method: method, Modified: time.Now()})
		if err == nil {
			_, err = io.Copy(dst, src)
		}
		_ = src.Close()
		if err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

func (s *scope) handlePrintZip(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadView(s.v)
	if err != nil {
		apiError(w, http.StatusUnprocessableEntity, "%v", err)
		return
	}
	if lang := r.URL.Query().Get("lang"); lang != "" {
		if _, tl, err := s.langTopo(lang); err == nil {
			t = tl
		}
	}
	p := filepath.Join(s.printDir(), "imprimerie.zip")
	if _, err := os.Stat(p); err != nil {
		apiError(w, http.StatusNotFound, "aucun fichier pour l'imprimerie : préparez-les d'abord (Aperçu ▾, « Pour l'imprimerie »)")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+t.FileBase()+`-imprimerie.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}
