package editor

import (
	"encoding/json"
	"net/http"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// Bornes de /api/simplify : celles de /api/smooth pour la taille du corps et des points,
// et une tolérance raisonnable (au-dessous de 0,1 px l'arrondi à 4 décimales des
// coordonnées domine ; au-dessus de 1000 px la photo entière est « simplifiée »).
const (
	simplifyMinTol = 0.1
	simplifyMaxTol = 1000
	simplifyMaxPx  = 1e6 // dimension maximale annoncée de la photo
)

type simplifyRequest struct {
	W      float64       `json:"w"` // dimensions de la photo, en pixels
	H      float64       `json:"h"`
	Points [][2]float64  `json:"points"`
	Nodes  []model.Node  `json:"nodes"`
	Belays []model.Belay `json:"belays"`
	// Keep : autres points à garder (jonctions des autres départs, model.Start.At).
	Keep      []int   `json:"keep"`
	Tolerance float64 `json:"tolerance"` // écart maximal admis, en pixels de la photo
}

type simplifyResponse struct {
	Points [][2]float64  `json:"points"`
	Nodes  []model.Node  `json:"nodes"`
	Belays []model.Belay `json:"belays"` // relais renumérotés (mêmes types)
	// Keep : les indices de Keep dans le nouveau tracé, dans le même ordre.
	Keep []int `json:"keep"`
	// MaxError : écart maximal mesuré entre l'ancienne et la nouvelle courbe, en pixels de la photo.
	MaxError float64 `json:"max_error"`
	// Segs : la courbe effective du nouveau tracé (comme /api/smooth), pour l'aperçu.
	Segs []smoothSeg `json:"segs"`
}

// handleSimplify remplace un tracé par une courbe équivalente à moins de points
// (geom.Simplify) : extrémités, relais et nœuds corner conservés, écart max <= tolerance.
func (s *scope) handleSimplify(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req simplifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if !(req.W > 0 && req.W <= simplifyMaxPx && req.H > 0 && req.H <= simplifyMaxPx) {
		apiError(w, 400, "dimensions de la photo invalides")
		return
	}
	if !(req.Tolerance >= simplifyMinTol && req.Tolerance <= simplifyMaxTol) {
		apiError(w, 400, "tolérance hors de [%v, %v] px", simplifyMinTol, simplifyMaxTol)
		return
	}
	if len(req.Points) > 5000 {
		apiError(w, 400, "tracé trop gros")
		return
	}
	if len(req.Points) < 2 {
		apiError(w, 400, "un tracé d'au moins 2 points est attendu")
		return
	}
	if len(req.Belays) > len(req.Points) || len(req.Nodes) > len(req.Points) {
		apiError(w, 400, "relais ou nœuds en trop")
		return
	}
	for _, b := range req.Belays {
		if b.At < 0 || b.At >= len(req.Points) || (b.Type != "" && !belay.Valid(b.Type)) {
			apiError(w, 400, "relais invalide")
			return
		}
	}
	for _, is := range model.CheckNodes(req.Nodes, len(req.Points), 0) {
		if !is.Warning {
			apiError(w, 400, "%v", is.Err)
			return
		}
	}
	pts := make([]geom.Point, len(req.Points))
	for i, p := range req.Points {
		pts[i] = geom.Point{X: clamp(p[0]), Y: clamp(p[1])}
	}
	if len(req.Keep) > len(req.Points) {
		apiError(w, 400, "points à garder en trop")
		return
	}
	must := make([]int, 0, len(req.Belays)+len(req.Keep))
	for _, b := range req.Belays {
		must = append(must, b.At)
	}
	for _, k := range req.Keep {
		if k < 0 || k >= len(req.Points) {
			apiError(w, 400, "point à garder invalide")
			return
		}
		must = append(must, k)
	}
	res := geom.Simplify(pts, render.GeomNodes(req.Nodes), must, req.W, req.H, req.Tolerance)

	out := simplifyResponse{Points: make([][2]float64, len(res.Points)), Nodes: []model.Node{}, Belays: []model.Belay{}, Keep: []int{}, MaxError: model.Round4(res.MaxErr)}
	for _, k := range req.Keep {
		out.Keep = append(out.Keep, res.Index[k])
	}
	for i, p := range res.Points {
		out.Points[i] = [2]float64{p.X, p.Y}
	}
	for _, nd := range res.Nodes {
		m := model.Node{At: nd.At, Type: model.NodeCorner}
		switch nd.Kind {
		case geom.KindSmooth:
			m.Type = model.NodeSmooth
		case geom.KindSymmetric:
			m.Type = model.NodeSymmetric
		}
		if nd.HasIn {
			m.In = &[2]float64{nd.In.X, nd.In.Y}
		}
		if nd.HasOut {
			m.Out = &[2]float64{nd.Out.X, nd.Out.Y}
		}
		out.Nodes = append(out.Nodes, m)
	}
	// relais renumérotés ; un seul par point (le premier), comme le modèle
	seen := map[int]bool{}
	for _, b := range req.Belays {
		if ni, ok := res.Index[b.At]; ok && !seen[ni] {
			seen[ni] = true
			out.Belays = append(out.Belays, model.Belay{At: ni, Type: b.Type})
		}
	}
	// la courbe du nouveau tracé, pour l'aperçu (même calcul que /api/smooth)
	out.Segs = segsJSON(geom.SmoothNodes(res.Points, render.GeomNodes(out.Nodes), req.W/req.H), geom.Spans(res.Points, req.W/req.H))
	writeJSON(w, 200, out)
}
