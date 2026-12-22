package editor

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Application de bureau (desktop/) : l'éditeur s'affiche dans une fenêtre native qui
// n'a pas d'onglets. Les liens « nouvel onglet » (page web, PDF complet, OpenStreetMap,
// licence, code source) passent par cette route et s'ouvrent dans le navigateur du
// système (Options.OpenURL). Une adresse de l'éditeur ou de l'aperçu reçoit le jeton
// d'accès : le navigateur du système n'a pas le cookie de la fenêtre.
//
//	POST /api/desktop/open {url} -> {}   (seulement si Options.OpenURL est fourni)
//	POST /api/desktop/menubar {show?} -> {shown}   (barre de menu de la fenêtre ; Options.MenuBar)
//	POST /api/desktop/flushed {ok} -> {}   (enregistrements de la page vidés ; Options.Flushed)
//
// Changement de dossier : la fenêtre demande à la page de vider ses enregistrements en
// attente (croquisFlush, common.js), qui le signale par /api/desktop/flushed ; alors
// seulement la fenêtre affiche l'écran de chargement et arrête cet éditeur. Afficher
// l'écran d'abord confierait la dernière modification à la requête de départ de la page,
// qui pourrait arriver après l'arrêt.

func (s *Server) handleDesktopFlushed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide")
		return
	}
	s.opts.Flushed(req.OK)
	writeJSON(w, 200, map[string]any{})
}

func (s *Server) handleDesktopMenuBar(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Show   *bool `json:"show"`
		Toggle bool  `json:"toggle"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide")
		return
	}
	if req.Toggle {
		v := !s.opts.MenuBar(nil)
		req.Show = &v
	}
	writeJSON(w, 200, map[string]any{"shown": s.opts.MenuBar(req.Show)})
}

func (s *Server) handleDesktopOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide")
		return
	}
	u, ok := s.externalURL(req.URL)
	if !ok {
		apiError(w, 400, "adresse refusée (http, https ou mailto seulement)")
		return
	}
	if err := s.opts.OpenURL(u); err != nil {
		apiError(w, 500, "ouverture impossible : %v", err)
		return
	}
	writeJSON(w, 200, map[string]any{})
}

// externalURL valide une adresse à ouvrir dans le navigateur du système : http ou
// https, avec un hôte, ou mailto. Vers l'éditeur ou l'aperçu, le jeton est ajouté.
func (s *Server) externalURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if u.Scheme == "mailto" && u.Opaque != "" && !strings.ContainsAny(u.Opaque, "\r\n") { // lien de l'introduction : messagerie
		return u.String(), true
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	if s.token != "" && u.Scheme == "http" && (s.allowedHosts[u.Host] || s.previewHosts[u.Host]) {
		if _, port, err := net.SplitHostPort(u.Host); err == nil && (port == s.editorPort || port == s.previewPort) {
			q := u.Query()
			q.Set("token", s.token)
			u.RawQuery = q.Encode()
		}
	}
	return u.String(), true
}
