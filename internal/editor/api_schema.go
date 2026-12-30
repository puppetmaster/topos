// Schéma d'une photo : son dessin (le même que dans le PDF et sur le site) et une ébauche d'après la photo.

package editor

import (
	"encoding/json"
	"image"
	"net/http"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/schema"
)

type schemaDrawRequest struct {
	W     float64            `json:"w"`
	H     float64            `json:"h"`
	Items []model.SchemaItem `json:"items"`
	// Trails : sentiers de la photo (annotations), dessinés avec le schéma.
	Trails [][][2]float64 `json:"trails"`
}

// handleSchemaDraw renvoie le SVG d'un schéma en cours d'édition : fond transparent, végétation un peu voilée pour que
// la photo se devine dessous.
func (s *scope) handleSchemaDraw(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req schemaDrawRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if !(req.W > 0 && req.H > 0 && req.W < 1e6 && req.H < 1e6) {
		apiError(w, 400, "dimensions de photo invalides")
		return
	}
	if err := model.ValidateSchema(req.Items); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var trails []model.Annotation
	for _, t := range req.Trails {
		trails = append(trails, model.Annotation{Kind: model.AnnotPath, Points: t})
	}
	if err := model.ValidateAnnotations(trails); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]string{"svg": schema.SVG(req.Items, req.Trails, req.W/req.H, schema.Options{ForestOpacity: 0.7})})
}

// schemaPhotoWidth : largeur de l'image étudiée pour l'ébauche (réduite encore par schema.Propose).
const schemaPhotoWidth = 800

// handleSchemaPropose renvoie une ébauche du schéma d'une photo du secteur : végétation et crête, à corriger. Rien
// n'est enregistré.
func (s *scope) handleSchemaPropose(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	var req struct {
		Photo string `json:"photo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	_, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	p := sec.Photo(req.Photo)
	if p == nil {
		apiError(w, 400, "photo %q inconnue", req.Photo)
		return
	}
	img, err := s.smallImage(p.Abs)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var routes [][][2]float64
	view, _ := sec.RoutesOn(p.ID)
	for _, rt := range view {
		if rt.Line != nil {
			routes = append(routes, rt.Line.Points)
		}
	}
	items := schema.Propose(img, routes)
	if items == nil {
		items = []model.SchemaItem{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// smallImage : l'image src réduite, lue par le cache d'images (mêmes limites de mémoire que l'affichage).
func (s *scope) smallImage(src string) (image.Image, error) {
	v, err := s.cache.Resize(src, schemaPhotoWidth, 85)
	if err != nil {
		return nil, err
	}
	img, err := s.cache.Image(v)
	if err != nil {
		return nil, i18n.Errorf("image illisible : %w", err)
	}
	return img, nil
}
