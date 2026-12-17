package editor

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/puppetmaster/topos/internal/model"
)

// Styles d'annotation enregistrés : la clé `annot_styles:` de topo.yaml, partagée par
// toutes les photos et tous les panoramas du topo.

func (s *scope) handleAnnotStylesGet(w http.ResponseWriter, _ *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	list := t.AnnotStyles
	if list == nil {
		list = []model.AnnotStyle{}
	}
	writeJSON(w, 200, map[string]any{"styles": list})
}

func (s *scope) handleAnnotStylesSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Styles []model.AnnotStyle `json:"styles"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	unlock := s.topoLock()
	mt, err := model.SaveTopoAnnotStyles(s.dir, req.Styles, 0)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	list := req.Styles
	if list == nil {
		list = []model.AnnotStyle{}
	}
	writeJSON(w, 200, map[string]any{"styles": list, "topo_mtime": strconv.FormatInt(mt, 10)})
}
