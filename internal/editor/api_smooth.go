// Lissage des tracés (aperçu des courbes et des numéros de longueur).

package editor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// smoothLine est un tracé de la photo affichée : mêmes champs que render.LineInput.
type smoothLine struct {
	Key    string       `json:"key"`
	Points [][2]float64 `json:"points"`
	// Starts : autres départs, chacun de son pied à sa jonction comprise (model.Start.Path).
	Starts [][][2]float64 `json:"starts"`
	Label  *[2]float64    `json:"label"`
	// Labels : étiquettes de rappel (fractions du tracé, voir model.Line.Labels).
	Labels []float64 `json:"labels"`
	// Border : voie d'un secteur voisin (ni cotation ni relais).
	Border bool `json:"border"`
	// LabelHint : position souhaitée de la pastille quand elle n'est pas imposée
	// (départ commun : à côté de celle de la référence) ; Num : son texte (largeur).
	LabelHint *[2]float64 `json:"label_hint"`
	Num       string      `json:"num"`
	Grade     string      `json:"grade"`
	GradePos  *[2]float64 `json:"grade_pos"`
	// PitchPos : positions imposées des étiquettes des longueurs (voir model.Line).
	PitchPos map[int][2]float64 `json:"pitch_pos"`
	// Nodes : nœuds à poignées (absent : tous auto), voir model.Node.
	Nodes []model.Node `json:"nodes"`
	// Belays, Top : relais (obstacles du placement des cotations).
	Belays []model.Belay `json:"belays"`
	Top    string        `json:"top"`
	// Nom écrit le long du tracé : texte (vide : désactivé), centre (fraction de
	// la longueur, 0 : défaut) et côté (left|right|on).
	Name     string  `json:"name"`
	NameAt   float64 `json:"name_at"`
	NameSide string  `json:"name_side"`
	// NameSize : facteur de taille du nom propre à la voie (0 ou absent = 1).
	NameSize float64 `json:"name_size"`
	// PitchGrades, PitchFirst : longueurs d'une grande voie étiquetée (voir
	// render.LineInput) ; Warn : voie concernée par un avertissement.
	PitchGrades []string `json:"pitch_grades"`
	PitchFirst  int      `json:"pitch_first"`
	Warn        bool     `json:"warn"`
	// Joined : arrivée commune (render.LineInput) : pas de relais au dernier point.
	Joined bool `json:"joined"`
}

// pitchLabelJSON : étiquette d'une longueur (« L2 » et sa cotation), centre normalisé.
type pitchLabelJSON struct {
	Pitch int     `json:"pitch"` // numéro de la longueur (1 = L1), clé de pitch_pos
	Text  string  `json:"text"`
	Grade string  `json:"grade"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type smoothRequest struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
	// Lines : tous les tracés de la photo, dans l'ordre des voies du secteur
	// (le placement des cotations en dépend, comme à la génération).
	Lines []smoothLine `json:"lines"`
	// TextScale : facteurs de taille du texte propres à la photo (absent = 1) ;
	// le serveur les multiplie par ceux du thème.
	TextScale *model.TextScale `json:"text_scale"`
}

// smoothSeg est un segment de Bézier cubique effectif, en coordonnées normalisées
// (arrondies à 1e-6). From et To sont les indices (dans les points envoyés) de
// ses extrémités : To == From+1, sauf si des points consécutifs identiques ont
// été fusionnés (From = dernier point du groupe de départ, To = premier du
// groupe d'arrivée). Insérer un point sur ce segment se fait à l'indice To.
type smoothSeg struct {
	From int        `json:"from"`
	To   int        `json:"to"`
	P0   [2]float64 `json:"p0"`
	C1   [2]float64 `json:"c1"`
	C2   [2]float64 `json:"c2"`
	P1   [2]float64 `json:"p1"`
}

func segsJSON(segs []geom.Bezier, spans []geom.Span) []smoothSeg {
	r6 := func(p geom.Point) [2]float64 { return [2]float64{model.Round6(p.X), model.Round6(p.Y)} }
	out := make([]smoothSeg, len(segs))
	for i, s := range segs {
		out[i] = smoothSeg{P0: r6(s.P0), C1: r6(s.C1), C2: r6(s.C2), P1: r6(s.P1)}
		if i < len(spans) {
			out[i].From, out[i].To = spans[i].From, spans[i].To
		}
	}
	return out
}

type smoothResult struct {
	D string `json:"d"` // chemin SVG, en pixels de l'image
	// Starts : chemins SVG des autres départs (pixels de l'image), dans l'ordre reçu.
	Starts   []string   `json:"starts,omitempty"`
	GradePos [2]float64 `json:"grade_pos"` // centre de la cotation, normalisé
	// Segs : les segments de Bézier effectifs du tracé, en coordonnées
	// normalisées (voir smoothSeg).
	Segs []smoothSeg `json:"segs"`
	// Nom le long du tracé : ligne de base (chemin SVG polyligne, en pixels de
	// l'image, dans le sens de lecture) et facteur de taille du texte.
	NamePath  string  `json:"name_path,omitempty"`
	NameScale float64 `json:"name_scale,omitempty"` // relatif au corps de base (facteur × réduction auto)
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo).
	GradeScale float64 `json:"grade_scale"`
	BadgeScale float64 `json:"badge_scale"`
	// BadgePos : centre de la pastille après placement (voir render.placeBadges) ;
	// BadgeFoot : pied du tracé (ou position souhaitée) ; BadgeLeader : un trait de rappel les relie.
	BadgePos    [2]float64 `json:"badge_pos"`
	BadgeFoot   [2]float64 `json:"badge_foot"`
	BadgeLeader bool       `json:"badge_leader"`
	// Recalls : centres des étiquettes de rappel (render.LineGeom.Recalls).
	Recalls [][2]float64 `json:"recalls,omitempty"`
	// PitchLabels : étiquettes des longueurs (grande voie) ; elles remplacent la cotation.
	PitchLabels []pitchLabelJSON `json:"pitch_labels,omitempty"`
	// WarnSide : côté de la pastille où poser le sens interdit (l, r, t, b ; vide : aucun).
	WarnSide string `json:"warn_side,omitempty"`
}

// clampPitchPos borne les positions imposées des étiquettes des longueurs à la photo
// (au plus model.MaxPitches, les autres ignorées).
func clampPitchPos(m map[int][2]float64) map[int][2]float64 {
	if len(m) == 0 {
		return nil
	}
	out := map[int][2]float64{}
	for n, p := range m {
		if n >= 1 && n <= model.MaxPitches {
			out[n] = [2]float64{clamp(p[0]), clamp(p[1])}
		}
	}
	return out
}

func clampPair(p *[2]float64) *[2]float64 {
	if p == nil {
		return nil
	}
	return &[2]float64{clamp(p[0]), clamp(p[1])}
}

// handleSmooth renvoie, pour chaque tracé de la photo, le chemin SVG lissé et la
// position de la cotation, calculés par render.Layout : exactement ce que
// produisent le PDF et le site.
func (s *scope) handleSmooth(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req smoothRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if req.W <= 0 || req.H <= 0 || len(req.Lines) > 500 {
		apiError(w, 400, "paramètres invalides")
		return
	}
	ts := req.TextScale.Eff()
	if !ts.Valid() {
		apiError(w, 400, "text_scale hors de [%v, %v]", model.MinTextScale, model.MaxTextScale)
		return
	}
	tt, err := s.themeText()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sc := render.Scales{Grade: tt.Grade * ts.Grade, Name: tt.Name * ts.Name, Badge: tt.Badge * ts.Badge}
	in := make([]render.LineInput, len(req.Lines))
	for i, l := range req.Lines {
		if len(l.Points) > 5000 || len(l.Num) > 64 || len(l.Grade) > 64 {
			apiError(w, 400, "tracé trop gros")
			return
		}
		pts := make([][2]float64, len(l.Points))
		for j, p := range l.Points {
			pts[j] = [2]float64{clamp(p[0]), clamp(p[1])}
		}
		if len(l.Name) > 200 || !model.ValidNameSide(l.NameSide) {
			apiError(w, 400, "nom de voie ou côté invalide")
			return
		}
		if l.NameSize != 0 && !model.ValidTextScale(l.NameSize) {
			apiError(w, 400, "name_size hors de [%v, %v]", model.MinTextScale, model.MaxTextScale)
			return
		}
		if len(l.PitchGrades) > 100 || l.PitchFirst < 0 || l.PitchFirst > 100 {
			apiError(w, 400, "longueurs invalides")
			return
		}
		for _, g := range l.PitchGrades {
			if len(g) > 64 {
				apiError(w, 400, "longueurs invalides")
				return
			}
		}
		if len(l.Belays) > len(l.Points) || (l.Top != "" && !belay.Valid(l.Top)) {
			apiError(w, 400, "relais invalides")
			return
		}
		for _, b := range l.Belays {
			if b.Type != "" && !belay.Valid(b.Type) {
				apiError(w, 400, "type de relais %q inconnu", b.Type)
				return
			}
		}
		if len(l.Nodes) > len(l.Points) {
			apiError(w, 400, "trop de nœuds")
			return
		}
		for _, is := range model.CheckNodes(l.Nodes, len(l.Points), 0) {
			if !is.Warning {
				apiError(w, 400, "%v", is.Err)
				return
			}
		}
		if len(l.Labels) > model.MaxLabels {
			l.Labels = l.Labels[:model.MaxLabels]
		}
		if len(l.Starts) > model.MaxStarts {
			apiError(w, 400, "trop d'autres départs")
			return
		}
		var starts [][][2]float64
		for _, sp := range l.Starts {
			if len(sp) > 5000 {
				apiError(w, 400, "tracé trop gros")
				return
			}
			q := make([][2]float64, len(sp))
			for j, p := range sp {
				q[j] = [2]float64{clamp(p[0]), clamp(p[1])}
			}
			starts = append(starts, q)
		}
		in[i] = render.LineInput{Points: pts, Starts: starts, Nodes: l.Nodes, Label: clampPair(l.Label), Labels: l.Labels, Border: l.Border, LabelHint: clampPair(l.LabelHint), Num: l.Num, Grade: l.Grade, GradePos: clampPair(l.GradePos),
			Belays: l.Belays, Top: l.Top,
			NameText: strings.TrimSpace(l.Name), NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize,
			PitchGrades: l.PitchGrades, PitchFirst: l.PitchFirst, PitchPos: clampPitchPos(l.PitchPos), Warn: l.Warn, Joined: l.Joined}
	}
	out := make(map[string]smoothResult, len(in))
	for i, g := range render.Layout(in, req.W/req.H, sc) {
		if g.Segs == nil {
			continue
		}
		ptsG := make([]geom.Point, len(in[i].Points))
		for j, q := range in[i].Points {
			ptsG[j] = geom.Point{X: q[0], Y: q[1]}
		}
		res := smoothResult{D: pathData(g.Segs, req.W, req.H), Segs: segsJSON(g.Segs, geom.Spans(ptsG, req.W/req.H)), GradePos: [2]float64{g.GradePos.X, g.GradePos.Y},
			GradeScale: g.GradeScale, BadgeScale: g.BadgeScale,
			BadgePos: [2]float64{model.Round6(g.Label.X), model.Round6(g.Label.Y)}, BadgeFoot: [2]float64{model.Round6(g.Foot.X), model.Round6(g.Foot.Y)}, BadgeLeader: g.Leader}
		res.WarnSide = g.WarnSide
		for _, st := range g.Starts {
			res.Starts = append(res.Starts, pathData(st, req.W, req.H))
		}
		for _, c := range g.Recalls {
			res.Recalls = append(res.Recalls, [2]float64{model.Round6(c.X), model.Round6(c.Y)})
		}
		for _, pl := range g.PitchLabels {
			res.PitchLabels = append(res.PitchLabels, pitchLabelJSON{Pitch: pl.Index + 1, Text: pl.Text, Grade: pl.Grade, X: model.Round6(pl.Pos.X), Y: model.Round6(pl.Pos.Y)})
		}
		if g.NameText != "" && len(g.NamePath) >= 2 {
			res.NamePath, res.NameScale = polyData(g.NamePath, req.W, req.H), g.NameScale
		}
		out[req.Lines[i].Key] = res
	}
	writeJSON(w, 200, out)
}

// polyData écrit une polyligne en chemin SVG (« M x y L x y … »), en pixels.
func polyData(pts []geom.Point, w, h float64) string {
	var d strings.Builder
	for i, p := range pts {
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString(" L")
		}
		fmt.Fprintf(&d, "%.2f %.2f", p.X*w, p.Y*h)
	}
	return d.String()
}

func pathData(segs []geom.Bezier, w, h float64) string {
	var d strings.Builder
	f := func(p geom.Point) string { return fmt.Sprintf("%.2f %.2f", p.X*w, p.Y*h) }
	for i, sg := range segs {
		if i == 0 {
			d.WriteString("M" + f(sg.P0))
		}
		d.WriteString(" C" + f(sg.C1) + " " + f(sg.C2) + " " + f(sg.P1))
	}
	return d.String()
}
