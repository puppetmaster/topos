// Package render définit l'interface des rendus et les calculs communs au PDF
// et au site (tracés lissés, couleurs de bande).
package render

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Context regroupe ce dont un rendu a besoin.
type Context struct {
	Topo   *model.Topo
	Theme  *theme.Theme
	OutDir string // dossier de sortie du rendu (ex. build/pdf)
	// Out est la racine (os.Root) de OutDir : toutes les écritures y passent,
	// sans suivre de lien symbolique. Le rendu la crée (vidée) s'il ne la reçoit pas.
	Out   *os.Root
	Cache *imgproc.Cache
	Logf  func(format string, a ...any)
	// TypstTimeout borne l'appel à typst (0 : TOPO_TYPST_TIMEOUT ou 5 minutes).
	TypstTimeout time.Duration
	// PDFScope restreint le PDF (aperçu de l'éditeur) : "" = document complet,
	// "front" (couverture, présentation, crédits), "sector:<slug>" ou "sample"
	// (un secteur représentatif). Voir pdf.ParseScope.
	PDFScope string
	// PreviewPPI > 0 : rend les pages en PNG (<OutDir>/p-NN.png) à cette
	// résolution au lieu d'un PDF (aperçu de l'éditeur).
	PreviewPPI int
}

// Renderer produit une sortie à partir d'un topo.
type Renderer interface {
	Name() string
	Render(ctx context.Context, rc *Context) error
}

// LineView est un tracé prêt à dessiner.
type LineView struct {
	Route     *model.Route
	Color     string
	TextColor string
	Dotted    bool
	Segs      []geom.Bezier
	Relays    []Relay    // relais intermédiaires puis relais final, du pied au sommet
	Label     geom.Point // centre de la pastille numérotée
	Grade     string     // cotation écrite sur le tracé (« ? » si inconnue ; vide : aucune, la voie porte des étiquettes de longueurs)
	GradePos  geom.Point // centre de la cotation
	// Nom écrit le long du tracé (NameText vide : aucun).
	NameText  string
	NamePath  []geom.Point // ligne de base du texte, dans le sens de lecture
	NameScale float64      // taille du texte relative à NameFontSize (facteur × réduction auto)
	// NameFactor : part de NameScale choisie par l'utilisateur (thème × photo ×
	// voie) ; NameScale / NameFactor est la réduction automatique (≤ 1).
	NameFactor float64
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo) de la taille
	// des cotations et des pastilles numérotées.
	GradeScale, BadgeScale float64
	// Warned : la voie est concernée par un avertissement (le sien, celui du
	// secteur ou du site). WarnSide : côté de la pastille où poser le petit sens
	// interdit (SideRight…), vide si Warned est faux.
	Warned   bool
	WarnSide string
	// WarnOwn : la voie porte elle-même un `warning` (le tracé reçoit alors un
	// liseré rouge ; les voies concernées par le seul avertissement de leur secteur
	// ou de leur site n'ont que le sens interdit, pour ne pas noyer la photo).
	WarnOwn bool
	// PitchLabels : étiquettes des longueurs d'une grande voie (voir PitchLabel).
	PitchLabels []PitchLabel
	// PitchPieces : le tracé d'une grande voie découpé aux relais, chaque morceau
	// à la couleur de sa cotation ; ils recouvrent tous les segments (vide : voie
	// simple, tracée d'une seule couleur, sans halo).
	PitchPieces []PitchPiece
}

// Scales : facteurs effectifs de taille du texte d'une photo (thème × photo ;
// 0 = 1). Name est le facteur des noms avant celui de la voie (LineInput.NameSize).
type Scales struct{ Grade, Name, Badge float64 }

func one(v float64) float64 {
	if v > 0 {
		return v
	}
	return 1
}

// PhotoScales renvoie les facteurs effectifs de la photo p : ceux du thème
// multipliés par ceux de la photo.
func PhotoScales(th *theme.Theme, p *model.Photo) Scales {
	ps := p.TextScale.Eff()
	return Scales{
		Grade: one(th.Text.Grade) * ps.Grade,
		Name:  one(th.Text.Name) * ps.Name,
		Badge: one(th.Text.Badge) * ps.Badge,
	}
}

// LineInput décrit un tracé tel qu'il est écrit dans le YAML (ou saisi dans
// l'éditeur) : de quoi calculer sa géométrie finale.
type LineInput struct {
	Points [][2]float64
	// Nodes : poignées imposées de certains points (nil : tous auto).
	Nodes    []model.Node
	Label    *[2]float64 // position imposée de la pastille, ou nil
	Grade    string      // cotation de la voie (vide : « ? »)
	GradePos *[2]float64 // position imposée de la cotation, ou nil
	// Nom écrit le long du tracé : texte (vide : désactivé), centre en fraction
	// de la longueur (0 : défaut) et côté (left|right|on, vide : left).
	NameText string
	NameAt   float64
	NameSide string
	// NameSize : facteur de taille du nom propre à la voie (0 = 1), multiplié
	// par Scales.Name.
	NameSize float64
	// Belays, Top, DefaultBelay : relais de la voie (voir model.Line). Le type
	// des relais sans type propre est DefaultBelay (vide : belay.Default).
	Belays       []model.Belay
	Top          string
	DefaultBelay string
	// Warn : la voie est concernée par un avertissement (voir RouteWarned) ; Layout
	// choisit alors le côté de sa pastille où poser le sens interdit.
	Warn bool
	// PitchGrades : cotation de chaque longueur de la voie (« » : sans cotation).
	// À partir de 2 longueurs, Layout place une étiquette « L1 6a »… au milieu de
	// chaque morceau du tracé entre deux relais, et ne place plus de cotation
	// pour la voie (LineGeom.Grade vide) : les étiquettes la remplacent. nil :
	// voie simple (étiquettes désactivées, ou pas de longueurs).
	PitchGrades []string
}

// Relay : un relais et son type (identifiant de internal/belay).
type Relay struct {
	Pos  geom.Point
	Type string
}

// ResolveRelays renvoie les relais d'un tracé : chaque relais intermédiaire
// valide, puis le dernier point, qui est toujours un relais. Un type vide
// prend def (belay.Default si vide ou inconnu) ; le type du relais final est
// top, à défaut celui d'un relais écrit sur le dernier point, à défaut def.
func ResolveRelays(pts [][2]float64, belays []model.Belay, top, def string) []Relay {
	if !belay.Valid(def) {
		def = belay.Default
	}
	valid := func(t string) bool { return t != "" && belay.Valid(t) }
	types := map[int]string{}
	for _, b := range belays {
		if b.At < 0 || b.At >= len(pts) {
			continue
		}
		if _, dup := types[b.At]; dup {
			continue
		}
		t := def
		if valid(b.Type) {
			t = b.Type
		}
		types[b.At] = t
	}
	last := len(pts) - 1
	var out []Relay
	for j, q := range pts {
		t, ok := types[j]
		if j == last {
			switch {
			case valid(top):
				t = top
			case !ok:
				t = def
			}
		} else if !ok {
			continue
		}
		out = append(out, Relay{Pos: geom.Point{X: q[0], Y: q[1]}, Type: t})
	}
	return out
}

// LegendTypes renvoie, dans l'ordre canonique, les types de relais à légender
// pour ces tracés : ceux qui sont utilisés, rien si seul le relais simple l'est.
func LegendTypes(lines []LineView) []string {
	used := map[string]bool{}
	for _, lv := range lines {
		for _, r := range lv.Relays {
			used[r.Type] = true
		}
	}
	var out []string
	for _, id := range belay.IDs() {
		if used[id] {
			out = append(out, id)
		}
	}
	if len(out) == 1 && out[0] == belay.Default {
		return nil
	}
	return out
}

// LineGeom est la géométrie d'un tracé : béziers lissés, centre de la
// pastille et de la cotation.
type LineGeom struct {
	Segs     []geom.Bezier
	Label    geom.Point
	Grade    string
	GradePos geom.Point
	// Nom le long du tracé : voir LineView.
	NameText  string
	NamePath  []geom.Point
	NameScale float64
	// NameFactor, GradeScale, BadgeScale : voir LineView.
	NameFactor, GradeScale, BadgeScale float64
	// Relays : voir LineView.
	Relays []Relay
	// WarnSide : voir LineView ("" sans avertissement).
	WarnSide string
	// PitchLabels : étiquettes des longueurs (vide sauf grande voie).
	PitchLabels []PitchLabel
	// PitchPieces : morceaux colorés de la grande voie (voir LineView).
	PitchPieces []PitchPiece
}

// GeomNodes convertit les nœuds du modèle en nœuds de géométrie. Un type
// inconnu (Check le refuse) est traité comme corner : poignées prises telles quelles.
func GeomNodes(nodes []model.Node) []geom.Node {
	if len(nodes) == 0 {
		return nil
	}
	out := make([]geom.Node, len(nodes))
	for i, n := range nodes {
		g := geom.Node{At: n.At, Kind: geom.KindCorner}
		switch n.Type {
		case model.NodeSmooth:
			g.Kind = geom.KindSmooth
		case model.NodeSymmetric:
			g.Kind = geom.KindSymmetric
		}
		if n.In != nil {
			g.In, g.HasIn = geom.Point{X: n.In[0], Y: n.In[1]}, true
		}
		if n.Out != nil {
			g.Out, g.HasOut = geom.Point{X: n.Out[0], Y: n.Out[1]}, true
		}
		out[i] = g
	}
	return out
}

// Layout calcule la géométrie de tous les tracés d'une photo (aspect =
// largeur/hauteur) : lissage, pastilles, et placement des cotations qui évite
// les chevauchements entre elles. C'est la seule implémentation : le PDF, le
// site et l'éditeur l'appellent. sc donne les facteurs de taille du texte
// (thème × photo, voir PhotoScales) : les boîtes d'encombrement des cotations,
// des pastilles et des noms les utilisent. Le résultat est indexé comme in ; les tracés
// de moins de 2 points ont une géométrie vide (Segs nil) et sont ignorés.
func Layout(in []LineInput, aspect float64, sc Scales) []LineGeom {
	sc = Scales{Grade: one(sc.Grade), Name: one(sc.Name), Badge: one(sc.Badge)}
	out := make([]LineGeom, len(in))
	var views []LineView
	var fixed []bool // cotation placée à la main (grade_pos) ?
	var idx []int
	var warned []bool
	var pgrades [][]string
	var pranges [][][2]int
	var ppieces [][]PitchPiece
	var obs []box // encombrement des noms écrits le long des tracés
	for i, l := range in {
		if len(l.Points) < 2 {
			continue
		}
		pts := make([]geom.Point, len(l.Points))
		for j, q := range l.Points {
			pts[j] = geom.Point{X: q[0], Y: q[1]}
		}
		lv := LineView{Segs: geom.SmoothNodes(pts, GeomNodes(l.Nodes), aspect), Label: pts[0], Grade: l.Grade}
		if lv.Grade == "" {
			lv.Grade = "?"
		}
		// cotation au milieu visuel du tracé, sauf position imposée
		lv.GradePos = geom.PointAlong(lv.Segs, 0.5, aspect)
		if l.GradePos != nil {
			lv.GradePos = geom.Point{X: l.GradePos[0], Y: l.GradePos[1]}
		}
		if l.Label != nil {
			lv.Label = geom.Point{X: l.Label[0], Y: l.Label[1]}
		}
		lv.Relays = ResolveRelays(l.Points, l.Belays, l.Top, l.DefaultBelay)
		for _, r := range lv.Relays {
			obs = append(obs, relayBox(r.Pos, aspect, sc.Badge))
		}
		// voie étiquetée : au moins un morceau existe (sinon la cotation de la voie
		// reste) ; ses étiquettes remplacent alors la cotation de la voie
		var rg [][2]int
		if len(l.PitchGrades) >= 2 {
			rg = pitchSegRanges(l.Points, l.Belays, lv.Segs, aspect)
			labelled := false
			for _, r := range rg {
				labelled = labelled || r[1] > r[0]
			}
			if labelled {
				lv.Grade = ""
			} else {
				rg = nil
			}
		}
		pranges = append(pranges, rg)
		ppieces = append(ppieces, pitchPieces(rg, l.PitchGrades, len(lv.Segs)))
		pgrades = append(pgrades, l.PitchGrades)
		views = append(views, lv)
		obs = append(obs, nameAlong(&views[len(views)-1], l, aspect, sc.Name*one(l.NameSize))...)
		fixed = append(fixed, l.GradePos != nil)
		warned = append(warned, l.Warn)
		idx = append(idx, i)
	}
	sides, marks := placeWarnMarks(views, warned, aspect, obs, sc)
	placeGrades(views, fixed, aspect, append(obs, marks...), sc)
	labels := placePitchLabels(views, pgrades, pranges, aspect, append(obs, marks...), sc)
	for k, lv := range views {
		out[idx[k]] = LineGeom{Segs: lv.Segs, Label: lv.Label, Grade: lv.Grade, GradePos: lv.GradePos,
			NameText: lv.NameText, NamePath: lv.NamePath, NameScale: lv.NameScale, NameFactor: lv.NameFactor,
			GradeScale: sc.Grade, BadgeScale: sc.Badge, Relays: lv.Relays, WarnSide: sides[k], PitchLabels: labels[k], PitchPieces: ppieces[k]}
	}
	return out
}

func nameText(r *model.Route) string {
	if r.Line == nil || !r.Line.NameOnLine {
		return ""
	}
	return strings.TrimSpace(r.Name)
}

// Lines calcule les tracés des voies du secteur portés par la photo.
func Lines(rc *Context, s *model.Sector, p *model.Photo) []LineView {
	var routes []*model.Route
	var in []LineInput
	st := rc.Topo.SiteOf(s)
	for _, r := range s.Routes {
		var pitchGrades []string
		if rc.Theme.PitchLabels() && r.MultiPitch() {
			for _, pt := range r.Pitches {
				pitchGrades = append(pitchGrades, pt.Grade)
			}
		}
		l := r.Line
		if l == nil || l.Photo != p.ID || len(l.Points) < 2 {
			continue
		}
		routes = append(routes, r)
		in = append(in, LineInput{Points: l.Points, Nodes: l.Nodes, Label: l.Label, Grade: r.EffGrade(), GradePos: l.GradePos,
			NameText: nameText(r), NameAt: l.EffNameAt(), NameSide: l.EffNameSide(), NameSize: l.EffNameSize(),
			Belays: l.Belays, Top: l.Top, DefaultBelay: rc.Theme.BelayDefault(), Warn: RouteWarned(st, s, r),
			PitchGrades: pitchGrades})
	}
	var out []LineView
	for i, g := range Layout(in, p.Aspect(), PhotoScales(rc.Theme, p)) {
		r := routes[i]
		lv := LineView{
			Route:     r,
			Color:     rc.Theme.BandColor(r.Parsed.Band),
			TextColor: rc.Theme.BandText(r.Parsed.Band),
			Dotted:    r.IsProject(),
			Segs:      g.Segs,
			Label:     g.Label,
			Grade:     g.Grade,
			GradePos:  g.GradePos,
			NameText:  g.NameText, NamePath: g.NamePath, NameScale: g.NameScale, NameFactor: g.NameFactor,
			GradeScale: g.GradeScale, BadgeScale: g.BadgeScale,
		}
		lv.Relays, lv.PitchLabels, lv.PitchPieces = g.Relays, g.PitchLabels, g.PitchPieces
		for k := range lv.PitchPieces {
			pp := &lv.PitchPieces[k]
			pp.Color = lv.Color
			if pp.Grade != "" {
				pg, _ := rc.Topo.System.Parse(pp.Grade)
				pp.Color = rc.Theme.BandColor(pg.Band)
			}
		}
		for k := range lv.PitchLabels {
			pl := &lv.PitchLabels[k]
			pl.Color, pl.TextColor = lv.Color, lv.TextColor
			if pl.Grade != "" {
				pg, _ := rc.Topo.System.Parse(pl.Grade)
				pl.Color, pl.TextColor = rc.Theme.BandColor(pg.Band), rc.Theme.BandText(pg.Band)
			}
		}
		lv.Warned, lv.WarnSide, lv.WarnOwn = g.WarnSide != "", g.WarnSide, WarningText(r.Warning) != ""
		out = append(out, lv)
	}
	return out
}
