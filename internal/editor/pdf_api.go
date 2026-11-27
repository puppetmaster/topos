package editor

import (
	"errors"
	"net/http"
	"os/exec"
	"strconv"
	"time"

	"github.com/puppetmaster/topos/internal/render/pdf"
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
