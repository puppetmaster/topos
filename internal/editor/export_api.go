package editor

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/model"
)

// Site à télécharger, sans compte ni publication : POST /api/export-site {pdf} (ou
// /api/t/{topo}/export-site) construit le site du topo comme « Publier » (BuildSite), le met
// dans une archive zip du cache du serveur et répond { url, name, files, bytes, ms } ;
// GET /api/site.zip télécharge l'archive. Rien n'est écrit dans le dossier du topo ni envoyé
// en ligne : on dépose ensuite le contenu de l'archive chez l'hébergeur web de son choix.
// Service hébergé : refusé (le service publie lui-même, avec son thème).

func (s *scope) exportDir() string { return filepath.Join(s.cacheDir, "export-"+s.v.key) }

func (s *scope) handleSiteExport(w http.ResponseWriter, r *http.Request) {
	if s.opts.Publisher != nil {
		apiError(w, http.StatusForbidden, "le service hébergé publie le site lui-même : bouton « Publier »")
		return
	}
	if s.v.provisional != "" {
		apiError(w, 400, "aperçu provisoire : aucun topo n'utilise ce site ; créez un topo pour obtenir son site")
		return
	}
	var q struct {
		PDF bool `json:"pdf"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if q.PDF && !typstAvailable() {
		apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour joindre le PDF")
		return
	}
	if !s.v.exportMu.TryLock() {
		apiError(w, http.StatusConflict, "le site de ce topo est déjà en cours de préparation")
		return
	}
	defer s.v.exportMu.Unlock()
	start := time.Now()
	out, cleanup, err := BuildSite(r.Context(), BuildOptions{Dir: s.dir, PDF: q.PDF, Cache: s.cache, TmpDir: s.cacheDir,
		TypstTimeout: s.opts.TypstTimeout, AllowExternalTheme: s.opts.AllowExternalTheme})
	if err != nil {
		switch {
		case r.Context().Err() != nil:
			return // le client est parti
		case errors.Is(err, exec.ErrNotFound):
			apiError(w, http.StatusNotImplemented, "typst est introuvable : installez-le pour joindre le PDF")
		default:
			s.logf("site à télécharger de %s : %v", s.v.key, err)
			apiError(w, http.StatusUnprocessableEntity, "%s", scrubPaths(err.Error()))
		}
		return
	}
	defer cleanup()
	slug := s.exportSlug()
	dir := s.exportDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		apiError(w, 500, "%v", scrubPaths(err.Error()))
		return
	}
	files, size, err := writeTreeZip(filepath.Join(dir, "site.zip"), out, slug+"-site")
	if err != nil {
		apiError(w, 500, "%v", scrubPaths(err.Error()))
		return
	}
	s.logf("site à télécharger de %s : %d fichiers en %s", s.v.key, files, time.Since(start).Round(time.Millisecond))
	writeJSON(w, 200, map[string]any{
		// adresse relative au topo courant : l'éditeur y ajoute /t/<topo> (ctxURL)
		"url":  "/api/site.zip?v=" + strconv.FormatInt(time.Now().UnixMilli(), 36),
		"name": slug + "-site.zip", "files": files, "bytes": size, "ms": time.Since(start).Milliseconds(),
	})
}

func (s *scope) handleSiteZip(w http.ResponseWriter, r *http.Request) {
	p := filepath.Join(s.exportDir(), "site.zip")
	if _, err := os.Stat(p); err != nil {
		apiError(w, http.StatusNotFound, "aucun site préparé : Aperçu ▾, « Télécharger le site »")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+s.exportSlug()+`-site.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p)
}

// exportSlug : nom du topo dans le nom de l'archive (le dossier, à défaut).
func (s *scope) exportSlug() string {
	if t, err := model.Load(s.dir); err == nil && t.Slug != "" {
		return t.Slug
	}
	if n := model.Slugify(filepath.Base(s.dir)); n != "" {
		return n
	}
	return "topo"
}

// writeTreeZip met tout le dossier dir dans l'archive out, sous le dossier base ; images et
// PDF, déjà compressés, sont stockés tels quels. Renvoie le nombre de fichiers et leur taille.
func writeTreeZip(out, dir, base string) (files int, size int64, err error) {
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	src0, err := os.OpenRoot(dir) // lecture confinée au dossier construit
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = src0.Close() }()
	zw := zip.NewWriter(f)
	now := time.Now()
	err = fs.WalkDir(src0.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return nil // liens : jamais suivis
		}
		method := zip.Deflate
		switch strings.ToLower(path.Ext(rel)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".avif", ".gif", ".pdf", ".woff", ".woff2", ".zip", ".gz", ".br":
			method = zip.Store
		}
		src, err := src0.Open(rel)
		if err != nil {
			return err
		}
		defer func() { _ = src.Close() }()
		dst, err := zw.CreateHeader(&zip.FileHeader{Name: base + "/" + rel, Method: method, Modified: now})
		if err != nil {
			return err
		}
		n, err := io.Copy(dst, src)
		files++
		size += n
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, 0, err
	}
	if err := f.Close(); err != nil {
		return 0, 0, err
	}
	return files, size, os.Rename(tmp, out)
}
