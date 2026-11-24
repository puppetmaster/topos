package editor

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Gestion des secteurs : actions immédiates (non annulables), confirmées côté
// client. Chacune est protégée comme les autres écritures (Host, Origin, jeton,
// JSON exigé) ; les écritures de topo.yaml et du dossier des secteurs sont
// sérialisées par le verrou de topo.yaml.

// topoLock sérialise les actions de gestion des secteurs.
func (s *Server) topoLock() func() {
	return s.lockSector(filepath.Join(s.dir, "topo.yaml"))
}

type sectorsReq struct {
	Name      string   `json:"name"`
	Slugs     []string `json:"slugs"`
	TopoMTime int64    `json:"topo_mtime,string"`
}

func decodeSectorsReq(w http.ResponseWriter, r *http.Request) (sectorsReq, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req sectorsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return req, false
	}
	return req, true
}

// sectorRels renvoie les chemins relatifs (« sectors/x.yaml ») des secteurs
// chargés, dans l'ordre du topo.
func (s *Server) sectorRels(secs []*model.Sector) ([]string, error) {
	var out []string
	for _, sec := range secs {
		rel, err := filepath.Rel(s.dir, sec.Path)
		if err != nil {
			return nil, ErrEscape
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, nil
}

func (s *Server) topoMTime() int64 {
	if st, err := os.Stat(filepath.Join(s.dir, "topo.yaml")); err == nil {
		return st.ModTime().UnixNano()
	}
	return 0
}

func (s *Server) sectorsOK(w http.ResponseWriter, extra map[string]any) {
	m := map[string]any{"topoMTime": strconv.FormatInt(s.topoMTime(), 10)}
	for k, v := range extra {
		m[k] = v
	}
	writeJSON(w, 200, m)
}

func (s *Server) failSectors(w http.ResponseWriter, err error) {
	apiWriteError(w, err, "rechargez la page pour récupérer les modifications de topo.yaml")
}

// handleSectorCreate : POST /api/sectors {name} — crée sectors/NN-slug.yaml (secteur
// vide) et, si topo.yaml a une liste `sectors:`, l'y ajoute.
func (s *Server) handleSectorCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	name, err := model.ValidSectorName(req.Name)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if t.Sector(model.Slugify(name)) != nil {
		apiError(w, 400, "un secteur « %s » existe déjà", model.Slugify(name))
		return
	}
	rel, err := model.CreateSector(s.dir, name, false)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	if len(t.Order) > 0 {
		files, err := s.sectorRels(t.Sectors)
		if err == nil {
			_, err = model.SaveTopoOrder(s.dir, append(files, rel), req.TopoMTime)
		}
		if err != nil {
			s.removeFile(rel) // sans entrée dans `sectors:`, le fichier ne serait pas chargé
			s.failSectors(w, err)
			return
		}
	}
	s.invalidateLoad()
	s.sectorsOK(w, map[string]any{"slug": model.SectorSlug(filepath.Base(rel)), "file": rel})
}

// removeFile retire un fichier que l'éditeur vient de créer (retour arrière).
func (s *Server) removeFile(rel string) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	_ = safefs.RemoveAll(root, rel)
}

// handleSectorDelete : POST /api/sector/{slug}/delete {name} — « name » doit être
// le nom exact du secteur (confirmation). Le fichier est déplacé dans
// <topo>/.corbeille/, jamais supprimé ; il est retiré de `sectors:` s'il y figure.
func (s *Server) handleSectorDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sec, err := s.sectorPath(t, r.PathValue("slug"))
	if err != nil {
		apiError(w, 404, "secteur introuvable")
		return
	}
	if req.Name != sec.Name {
		apiError(w, 400, "confirmation : le nom saisi ne correspond pas au nom du secteur")
		return
	}
	if len(t.Sectors) <= 1 {
		apiError(w, 400, "un topo doit garder au moins un secteur")
		return
	}
	defer s.lockSector(sec.Path)() // pas d'enregistrement du secteur pendant le déplacement
	rel, err := filepath.Rel(s.dir, sec.Path)
	if err != nil {
		apiError(w, 500, "%v", ErrEscape)
		return
	}
	rel = filepath.ToSlash(rel)
	var before []string
	if len(t.Order) > 0 {
		if before, err = s.sectorRels(t.Sectors); err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		var after []string
		for _, f := range before {
			if f != rel {
				after = append(after, f)
			}
		}
		if _, err := model.SaveTopoOrder(s.dir, after, req.TopoMTime); err != nil {
			s.failSectors(w, err)
			return
		}
	}
	trashed, err := model.TrashSector(s.dir, rel)
	if err != nil {
		if before != nil {
			_, _ = model.SaveTopoOrder(s.dir, before, 0) // retour arrière
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, map[string]any{"trashed": trashed})
}

// handleSectorOrder : POST /api/sectors/order {slugs} — nouvel ordre des
// secteurs (permutation des secteurs existants), écrit dans `sectors:` de
// topo.yaml (créée si absente) ; contrôle de conflit sur topo.yaml.
func (s *Server) handleSectorOrder(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSectorsReq(w, r)
	if !ok {
		return
	}
	if req.TopoMTime == 0 {
		apiError(w, 400, "topo_mtime manquant")
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if len(req.Slugs) != len(t.Sectors) {
		apiError(w, 400, "la liste doit contenir exactement les %d secteurs existants", len(t.Sectors))
		return
	}
	seen := map[string]bool{}
	var secs []*model.Sector
	for _, slug := range req.Slugs {
		sec := t.Sector(slug)
		if sec == nil || seen[sec.Slug] {
			apiError(w, 400, "secteur %q inconnu ou en double", slug)
			return
		}
		seen[sec.Slug] = true
		secs = append(secs, sec)
	}
	files, err := s.sectorRels(secs)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if _, err := model.SaveTopoOrder(s.dir, files, req.TopoMTime); err != nil {
		s.failSectors(w, err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, nil)
}
