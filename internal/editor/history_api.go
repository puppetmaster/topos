package editor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/model"
)

// Historique Git de l'espace de travail (voir internal/history) :
//
//	GET  /api/history/status              -> {enabled, reason, changes:[{path,state}], last}
//	GET  /api/history/log?path=&limit=    -> {versions:[{hash,…, summary}]}   (path relatif à l'espace)
//	GET  /api/history/diff?path=&hash=    -> {diff, summary}   (hash vide : modifications non versionnées)
//	POST /api/history/version {message}   -> {version}         (versionne tout l'espace)
//	POST /api/history/restore {hash,path} -> {version}         (retour d'un fichier, versionné)
//	POST /api/history/init                -> status            (active l'historique : git init)
//
// Versions automatiques : quand des modifications non versionnées n'ont plus bougé
// depuis Options.AutoVersion (3 min par défaut ; négatif : jamais), une version est
// créée avec un message qui nomme les secteurs touchés. À l'arrêt du serveur, ce qui
// reste est versionné aussi.

// DefaultAutoVersion : calme avant une version automatique.
const DefaultAutoVersion = 3 * time.Minute

// repo ouvre (à chaque appel : un git init externe est pris en compte) le dépôt de
// l'espace de travail ; nil et la raison si l'historique est indisponible.
func (s *Server) repo() (*history.Repo, error) {
	return history.Open(s.dir)
}

// histPath : chemin absolu d'un chemin relatif à l'espace de travail (confiné).
func (s *Server) histPath(rel string) (string, error) {
	rel = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "/")
	if rel == "" {
		return s.dir, nil
	}
	return SafeJoin(s.dir, rel)
}

// wsRel : chemin relatif à l'espace de travail d'un chemin relatif au dépôt.
func (s *Server) wsRel(r *history.Repo, repoRel string) string {
	abs := filepath.Join(r.Root, filepath.FromSlash(repoRel))
	if rel, err := filepath.Rel(s.dir, abs); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return repoRel
}

type histStatus struct {
	Enabled bool             `json:"enabled"`
	Reason  string           `json:"reason,omitempty"`
	CanInit bool             `json:"can_init,omitempty"` // git présent, pas de dépôt : « Activer l'historique »
	Changes []history.Change `json:"changes"`
	Last    *history.Version `json:"last,omitempty"`
}

func (s *Server) historyStatus() histStatus {
	r, err := s.repo()
	if err != nil {
		return histStatus{Reason: err.Error(), CanInit: errors.Is(err, history.ErrNotRepo), Changes: []history.Change{}}
	}
	st := histStatus{Enabled: true, Changes: []history.Change{}}
	if ch, err := r.Changes(s.dir); err == nil {
		for _, c := range ch {
			c.Path = s.wsRel(r, c.Path)
			st.Changes = append(st.Changes, c)
		}
	}
	if log, err := r.Log(s.dir, 1); err == nil && len(log) > 0 {
		st.Last = &log[0]
	}
	return st
}

func (s *Server) handleHistoryStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.historyStatus())
}

type histVersion struct {
	history.Version
	Summary string `json:"summary,omitempty"`
}

// isSectorFile : fichier de secteur (…/sectors/<x>.yaml).
func isSectorFile(rel string) bool {
	return strings.HasSuffix(rel, ".yaml") && strings.Contains("/"+filepath.ToSlash(rel), "/sectors/")
}

// sectorDiffAt : différences d'un fichier secteur apportées par la version hash.
func sectorDiffAt(repo *history.Repo, hash, abs string) (model.SectorDiff, error) {
	cur, err := repo.Show(hash, abs)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return model.SectorDiff{}, err
	}
	var prev []byte
	if p, _ := repo.Parent(hash); p != "" {
		if prev, err = repo.Show(p, abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			return model.SectorDiff{}, err
		}
	}
	return model.DiffSector(prev, cur)
}

func (s *Server) handleHistoryLog(w http.ResponseWriter, r *http.Request) {
	repo, err := s.repo()
	if err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	rel := r.URL.Query().Get("path")
	abs, err := s.histPath(rel)
	if err != nil {
		apiError(w, 403, "chemin refusé")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	log, err := repo.Log(abs, limit)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	out := []histVersion{}
	for _, v := range log {
		hv := histVersion{Version: v}
		if isSectorFile(rel) {
			if d, err := sectorDiffAt(repo, v.Hash, abs); err == nil {
				hv.Summary = d.Summary()
			}
		}
		out = append(out, hv)
	}
	writeJSON(w, 200, map[string]any{"versions": out})
}

func (s *Server) handleHistoryDiff(w http.ResponseWriter, r *http.Request) {
	repo, err := s.repo()
	if err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	rel, hash := r.URL.Query().Get("path"), r.URL.Query().Get("hash")
	if !isSectorFile(rel) {
		apiError(w, 400, "différences disponibles pour un fichier secteur seulement")
		return
	}
	abs, err := s.histPath(rel)
	if err != nil {
		apiError(w, 403, "chemin refusé")
		return
	}
	var d model.SectorDiff
	if hash == "" { // modifications non versionnées : dernière version -> fichier actuel
		var prev []byte
		if log, err := repo.Log(abs, 1); err == nil && len(log) > 0 {
			prev, _ = repo.Show(log[0].Hash, abs)
		}
		cur, err := os.ReadFile(abs)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			apiError(w, 500, "%v", err)
			return
		}
		d, err = model.DiffSector(prev, cur)
		if err != nil {
			apiError(w, 422, "%v", err)
			return
		}
	} else if d, err = sectorDiffAt(repo, hash, abs); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"diff": d, "summary": d.Summary()})
}

// author : auteur des versions créées par l'éditeur (Options.Author ; vide : l'identité
// Git de la machine).
func (s *Server) author() history.Author { return s.opts.Author }

// versionAll versionne toutes les modifications de l'espace de travail ; message vide :
// message automatique. Renvoie la version (nil si rien à versionner).
func (s *Server) versionAll(message string) (*history.Version, error) {
	repo, err := s.repo()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(message) == "" {
		ch, err := repo.Changes(s.dir)
		if err != nil {
			return nil, err
		}
		if len(ch) == 0 {
			return nil, nil
		}
		message = s.autoMessage(repo, ch)
	}
	hash, err := repo.Commit(message, s.author(), s.dir)
	if errors.Is(err, history.ErrNothing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	log, err := repo.Log("", 1)
	if err != nil || len(log) == 0 || log[0].Hash != hash {
		return &history.Version{Hash: hash, Short: hash[:7], Subject: message, Time: time.Now()}, nil
	}
	return &log[0], nil
}

// autoMessage : « Modifications : Les petites voies, Génération Edlinger, topo, 2 images ».
func (s *Server) autoMessage(repo *history.Repo, ch []history.Change) string {
	var names []string
	seen := map[string]bool{}
	images := 0
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for _, c := range ch {
		rel := s.wsRel(repo, c.Path)
		base := filepath.Base(rel)
		switch {
		case isSectorFile(rel):
			add(sectorName(filepath.Join(s.dir, filepath.FromSlash(rel)), base))
		case base == "site.yaml":
			add("site " + filepath.Base(filepath.Dir(rel)))
		case base == "topo.yaml" || base == "intro.md":
			add("topo")
		case base == "theme.yaml":
			add("apparence")
		case model.IsRaster(base):
			images++
		default:
			add(base)
		}
	}
	if images == 1 {
		names = append(names, "1 image")
	} else if images > 1 {
		names = append(names, fmt.Sprintf("%d images", images))
	}
	if len(names) > 6 {
		names = append(names[:6], fmt.Sprintf("et %d autres", len(names)-6))
	}
	return "Modifications : " + strings.Join(names, ", ")
}

// sectorName : nom d'un secteur (champ name), sinon le nom du fichier.
func sectorName(abs, fallback string) string {
	b, err := os.ReadFile(abs)
	if err != nil {
		return strings.TrimSuffix(fallback, ".yaml")
	}
	var v struct {
		Name string `yaml:"name"`
	}
	if yaml.Unmarshal(b, &v) != nil || strings.TrimSpace(v.Name) == "" {
		return strings.TrimSuffix(fallback, ".yaml")
	}
	return v.Name
}

func (s *Server) handleHistoryVersion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if len(req.Message) > 500 || strings.ContainsRune(req.Message, 0) {
		apiError(w, 400, "message trop long")
		return
	}
	v, err := s.versionAll(req.Message)
	if err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"version": v, "status": s.historyStatus()})
}

func (s *Server) handleHistoryRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hash string `json:"hash"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	repo, err := s.repo()
	if err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	abs, err := s.histPath(req.Path)
	if err != nil || abs == s.dir {
		apiError(w, 403, "chemin refusé")
		return
	}
	defer s.lockSector(abs)()
	// ce qui n'était pas encore versionné l'est d'abord : le retour ne perd rien
	if _, err := s.versionAll(""); err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	log, err := repo.Log(abs, 200)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var target *history.Version
	for i := range log {
		if strings.HasPrefix(log[i].Hash, req.Hash) && len(req.Hash) >= 7 {
			target = &log[i]
			break
		}
	}
	if target == nil {
		apiError(w, 404, "version inconnue pour ce fichier")
		return
	}
	if err := repo.Restore(target.Hash, abs); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	s.invalidateAll()
	msg := fmt.Sprintf("Retour à la version du %s (%s) : %s", target.Time.Local().Format("02/01/2006 15:04"), target.Short, filepath.ToSlash(req.Path))
	v, err := s.versionAll(msg)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"version": v, "status": s.historyStatus()})
}

func (s *Server) handleHistoryInit(w http.ResponseWriter, r *http.Request) {
	if _, err := history.Init(s.dir); err != nil {
		apiError(w, 409, "%v", err)
		return
	}
	if _, err := s.versionAll("Première version"); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, s.historyStatus())
}

// autoVersionLoop crée une version quand des modifications non versionnées n'ont plus
// changé depuis le délai de calme ; à l'arrêt (ctx annulé), versionne ce qui reste.
func (s *Server) autoVersionLoop(ctx context.Context) {
	quiet := s.opts.AutoVersion
	if quiet == 0 {
		quiet = DefaultAutoVersion
	}
	if quiet < 0 {
		return
	}
	tick := time.NewTicker(min(quiet/4, 30*time.Second))
	defer tick.Stop()
	var lastSig string
	var since time.Time
	for {
		select {
		case <-ctx.Done():
			if v, err := s.versionAll(""); err != nil && !errors.Is(err, history.ErrNotRepo) && !errors.Is(err, history.ErrNoGit) {
				s.logf("historique : %v", err)
			} else if v != nil {
				s.logf("historique : version %s — %s", v.Short, v.Subject)
			}
			return
		case <-tick.C:
		}
		sig := s.changesSignature()
		switch {
		case sig == "":
			lastSig = ""
		case sig != lastSig:
			lastSig, since = sig, time.Now()
		case time.Since(since) >= quiet:
			if v, err := s.versionAll(""); err != nil {
				s.logf("historique : %v", err)
			} else if v != nil {
				s.logf("historique : version %s — %s", v.Short, v.Subject)
			}
			lastSig = ""
		}
	}
}

// changesSignature : empreinte des modifications non versionnées (chemins et dates) ;
// vide s'il n'y en a pas ou sans historique.
func (s *Server) changesSignature() string {
	repo, err := s.repo()
	if err != nil {
		return ""
	}
	ch, err := repo.Changes(s.dir)
	if err != nil || len(ch) == 0 {
		return ""
	}
	var b strings.Builder
	for _, c := range ch {
		b.WriteString(c.State + c.Path)
		if st, err := os.Stat(filepath.Join(repo.Root, filepath.FromSlash(c.Path))); err == nil {
			b.WriteString(st.ModTime().String())
		}
		b.WriteByte(0)
	}
	return b.String()
}
