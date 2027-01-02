// Package render définit l'interface des rendus et les calculs communs au PDF
// et au site (tracés lissés, couleurs de bande).
package render

import (
	"context"
	"math"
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
	// NoSystemFonts : les couvertures n'utilisent que les polices du thème (service hébergé : les polices
	// de la machine ne sont pas celles des utilisateurs).
	NoSystemFonts bool
	// Print : PDF pour une imprimerie (nil : PDF à l'écran). Voir Print.
	Print *Print
}

// Print : réglages du PDF pour une imprimerie (reliure dos carré collé) : pages intérieures
// avec fond perdu et marge de reliure, et couverture à plat (4e, dos, 1re) dans un second fichier.
type Print struct {
	Bleed   float64 // fond perdu autour de chaque page, en mm
	Binding float64 // marge ajoutée côté dos (la reliure collée en mange une partie), en mm
	Spine   float64 // épaisseur du dos, en mm (0 : nombre de feuilles × Paper)
	Paper   float64 // épaisseur d'une feuille, en mm (calcul du dos)
	PDFX    bool    // aussi en PDF/X-4 CMJN (Ghostscript nécessaire)
	ICC     string  // profil CMJN du PDF/X-4 (vide : FOGRA39 s'il est trouvé, sinon celui de Ghostscript)
	// Low : rempli par le rendu : photos qui seront floues sur le papier (fichier trop petit).
	Low []LowPhoto
}

// LowPhoto : une photo de secteur trop petite pour sa taille imprimée.
type LowPhoto struct {
	Sector string `json:"sector"`
	Photo  string `json:"photo"` // sous-secteur, légende ou identifiant
	DPI    int    `json:"dpi"`   // points par pouce à cette taille
	Width  int    `json:"width"` // pixels de large du fichier
	Want   int    `json:"want"`  // pixels conseillés
}

// Réglages par défaut d'un PDF pour l'imprimerie.
const (
	PrintBleed   = 3.0 // fond perdu usuel des imprimeries
	PrintBinding = 4.0 // dos carré collé
	PrintPaper   = 0.1 // papier couché 115 g environ
)

// Renderer produit une sortie à partir d'un topo.
type Renderer interface {
	Render(ctx context.Context, rc *Context) error
}

// LineView est un tracé prêt à dessiner.
type LineView struct {
	Route     *model.Route
	Color     string
	TextColor string
	Fade      *Fade // cotation à cheval sur deux niveaux : le tracé passe de Color à Fade.Color (nil sinon)
	Dotted    bool  // trait en pointillés (Dash == dotted)
	// Width, Dash, Halo : style effectif du tracé (EffLineStyle) : facteur d'épaisseur,
	// solid | dotted | dashed, liseré auto | none | #rrggbb.
	Width float64
	Dash  string
	Halo  string
	Segs  []geom.Bezier
	// Starts : autres départs de la voie (model.Line.Starts), chacun de son pied à la
	// jonction avec Segs ; dessinés comme le tracé, sans pastille ni relais.
	Starts [][]geom.Bezier
	Relays []Relay    // relais intermédiaires puis relais final, du pied au sommet
	Label  geom.Point // centre de la pastille numérotée (après placement : voir placeBadges)
	// NumPos : centre du numéro écrit seul (overlay lines, voir PlaceNums) ; zéro sinon.
	NumPos geom.Point
	// Recalls : centres des étiquettes de rappel (model.Line.Labels), sur le tracé ; même
	// pastille que Label, sans trait de rappel ni sens interdit.
	Recalls []geom.Point
	// Leader : la pastille a été écartée de son emplacement d'origine (Foot : pied du
	// tracé, ou position souhaitée) : un trait de rappel les relie.
	Leader   bool
	Foot     geom.Point
	Grade    string     // cotation écrite sur le tracé (« ? » si inconnue ; vide : aucune, la voie porte des étiquettes de longueurs)
	GradePos geom.Point // centre de la cotation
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
	// Warned : la voie porte elle-même un avertissement (voir RouteWarned ; celui du
	// secteur ou du site n'est pas répété voie par voie). WarnSide : côté de la pastille où poser le petit sens
	// interdit (SideRight…), vide si Warned est faux.
	Warned   bool
	WarnSide string
	// Closed : voie fermée (status closed) : tracé gris (ClosedColor) en tirets, pastille
	// barrée d'une croix à la couleur des avertissements.
	Closed bool
	// WarnOwn : la voie porte elle-même un `warning` (le tracé reçoit alors un
	// liseré rouge, en plus du sens interdit).
	WarnOwn bool
	// PitchLabels : étiquettes des longueurs d'une grande voie (voir PitchLabel).
	PitchLabels []PitchLabel
	// PitchPieces : le tracé d'une grande voie découpé aux relais, chaque morceau
	// à la couleur de sa cotation ; ils recouvrent tous les segments (vide : voie
	// simple, tracée d'une seule couleur, sans halo).
	PitchPieces []PitchPiece
	// PointSegs : voir LineGeom.
	PointSegs []int
	// Common : la partie commune d'une voie qui part d'une autre (relais ou point ; nil
	// sinon), suivie de celle d'une voie qui en rejoint une autre (arrivée commune :
	// le tracé de la référence après la jonction) ; la voie ne la dessine pas
	// elle-même (c'est la référence qui le fait), elle ne sert qu'à la mettre en
	// évidence. Ses Segs ne sont pas continus quand les deux parties existent.
	Common *CommonPart
	// BadgeEasy, BadgeHard : grande voie dont les longueurs tombent dans des tranches
	// de couleur différentes : couleurs de la plus facile et de la plus dure ; le
	// liseré de la pastille passe de l'une (en bas) à l'autre (en haut). Vides sinon.
	BadgeEasy, BadgeHard string
	// Border : voie d'un secteur voisin tracée ici à titre indicatif (nil sinon) ; Route
	// est alors une copie de sa voie dont Num porte l'abréviation du secteur (« P12 »).
	Border *BorderRef
	// Ref : voie de référence d'un départ commun (nil sinon) et FromIdx : indice
	// de l'endroit de départ dans le tracé effectif de la référence.
	Ref     *model.Route
	FromIdx int
	// JoinRef : voie de référence d'une arrivée commune (nil sinon) et JoinIdx : indice
	// du point de jonction dans son tracé effectif.
	JoinRef *model.Route
	JoinIdx int
}

// ClosedColor, ClosedText : couleur du tracé et de la pastille d'une voie fermée, et
// du texte posé dessus (cotation) : un gris neutre, lisible sur la roche comme sur le papier.
const ClosedColor, ClosedText = "#8c8c8c", "#ffffff"

// EffLineStyle renvoie le style effectif d'un tracé l de la photo p : épaisseur = thème × photo ×
// tracé ; trait et liseré : ceux du tracé, sinon de la photo, sinon du thème. Une vue d'ensemble
// (overview : photo dont d'autres sont des zooms, qui reprend les tracés faits sur eux) est en
// tirets sauf trait choisi sur la photo ou le tracé. Un projet sans trait choisi sur son tracé
// reste en pointillés.
func EffLineStyle(th *theme.Theme, p *model.Photo, l *model.Line, project, overview bool) (width float64, dash, halo string) {
	levels := []*model.LineStyle{&th.Lines, p.LineStyle}
	if l != nil {
		levels = append(levels, l.Style)
	}
	width, dash, halo = 1, model.DashSolid, model.HaloAuto
	for i, s := range levels {
		if i == 1 && overview { // après le thème, avant la photo et le tracé
			dash = model.DashDashed
		}
		if s == nil {
			continue
		}
		width *= one(s.Width)
		if s.Dash != "" {
			dash = s.Dash
		}
		if s.Halo != "" {
			halo = s.Halo
		}
	}
	if project && (l == nil || l.Style == nil || l.Style.Dash == "") {
		dash = model.DashDotted
	}
	return math.Max(model.MinLineWidth, math.Min(width, model.MaxLineWidth)), dash, halo
}

// StartColor : couleur des autres départs d'une voie : celle de sa première longueur
// (grande voie en morceaux colorés), sinon celle du tracé.
func StartColor(lv LineView) string {
	if len(lv.PitchPieces) > 0 && lv.PitchPieces[0].Color != "" {
		return lv.PitchPieces[0].Color
	}
	return lv.Color
}

// CommonPart : le chemin de la référence du pied au point de départ d'une voie
// à départ commun. Pieces : ses morceaux colorés (Index = rang de la longueur ;
// vide si la référence n'est pas étiquetée), Seg0/Seg1 indexant Segs.
type CommonPart struct {
	// Color : couleur de la référence (celle du trait si Pieces est vide).
	Color  string
	Fade   *Fade
	Segs   []geom.Bezier
	Pieces []PitchPiece
}

// Mixed : la partie commune n'est pas entièrement de la couleur own (celle de la
// voie qui la partage) ; la voie la repasse alors en tirets de sa couleur,
// alternés avec ceux de la référence, pour que les deux itinéraires restent visibles.
func (c *CommonPart) Mixed(own string) bool {
	if c == nil || len(c.Segs) == 0 {
		return false
	}
	if len(c.Pieces) == 0 {
		return !strings.EqualFold(c.Color, own)
	}
	for _, pc := range c.Pieces {
		if !strings.EqualFold(pc.Color, own) {
			return true
		}
	}
	return false
}

// Runs découpe segs en morceaux continus (la partie commune de départ puis
// celle d'arrivée ne se touchent pas).
func Runs(segs []geom.Bezier) [][]geom.Bezier {
	var out [][]geom.Bezier
	start := 0
	for i := 1; i <= len(segs); i++ {
		if i == len(segs) || segs[i].P0 != segs[i-1].P1 {
			if i > start {
				out = append(out, segs[start:i])
			}
			start = i
		}
	}
	return out
}

// Scales : facteurs effectifs de taille du texte d'une photo (thème × photo ;
// 0 = 1). Name est le facteur des noms avant celui de la voie (LineInput.NameSize).
type Scales struct{ Grade, Name, Badge float64 }

// One renvoie v, ou 1 si v ≤ 0 (facteur de taille absent).
func One(v float64) float64 { return one(v) }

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
	// Starts : autres départs, chacun de son pied à sa jonction comprise (model.Start.Path).
	Starts [][][2]float64
	// Nodes : poignées imposées de certains points (nil : tous auto).
	Nodes []model.Node
	Label *[2]float64 // position imposée de la pastille, ou nil
	// Labels : étiquettes de rappel, en fraction de la longueur du tracé (voir model.Line.Labels).
	Labels []float64
	// Border : voie d'un secteur voisin (model.Border) : ni cotation ni relais sur la photo.
	Border bool
	// LabelHint : position souhaitée de la pastille (au lieu du pied) quand elle n'est
	// pas imposée ; elle peut encore s'écarter pour éviter les autres pastilles.
	LabelHint *[2]float64
	// Num : numéro écrit dans la pastille (sa largeur en dépend).
	Num      string
	Grade    string      // cotation de la voie (vide : « ? »)
	GradePos *[2]float64 // position imposée de la cotation, ou nil
	// PitchPos : positions imposées des étiquettes des longueurs (clé : numéro, 1 = L1).
	PitchPos map[int][2]float64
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
	// Joined : le dernier point rejoint une autre voie (arrivée commune, model.Line.Join) :
	// pas de relais à ce point, la voie continue par le tracé de la référence.
	Joined bool
	// Warn : la voie porte son propre avertissement (voir RouteWarned) ; Layout
	// choisit alors le côté de sa pastille où poser le sens interdit.
	Warn bool
	// PitchGrades : cotation de chaque longueur de la voie (« » : sans cotation).
	// À partir de 2 longueurs, Layout place une étiquette « L1 6a »… au milieu de
	// chaque morceau du tracé entre deux relais, et ne place plus de cotation
	// pour la voie (LineGeom.Grade vide) : les étiquettes la remplacent. nil :
	// voie simple (étiquettes désactivées, ou pas de longueurs).
	PitchGrades []string
	// PitchFirst : rang (0 = L1) de la première longueur de PitchGrades. Non nul
	// pour une voie qui part du relais k d'une autre : son tracé propre ne porte
	// que les longueurs k+1… ; avec PitchFirst > 0, une seule longueur suffit à
	// l'étiqueter.
	PitchFirst int
}

// Relay : un relais et son type (identifiant de internal/belay).
type Relay struct {
	Pos  geom.Point
	Type string
}

// ResolveRelays renvoie les relais dessinés d'un tracé : chaque relais intermédiaire
// valide, puis le dernier point, qui est toujours un relais ; ceux de type « pas de
// relais » (belay.Aucun) sont omis (ni symbole ni légende, le tracé continue). Un type vide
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
		if !belay.Drawn(t) {
			continue
		}
		out = append(out, Relay{Pos: geom.Point{X: q[0], Y: q[1]}, Type: t})
	}
	return out
}

// LineGeom est la géométrie d'un tracé : béziers lissés, centre de la
// pastille et de la cotation.
type LineGeom struct {
	Segs []geom.Bezier
	// Starts : voir LineView.
	Starts [][]geom.Bezier
	Label  geom.Point
	// Recalls : voir LineView.
	Recalls []geom.Point
	// Leader, Foot : voir LineView.
	Leader   bool
	Foot     geom.Point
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
	// PointSegs : pour chaque point j du tracé, le nombre de segments du départ
	// jusqu'à lui (Segs[:PointSegs[j]] va du premier point au point j).
	PointSegs []int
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
	var nums []string
	var lfixed []bool // pastille placée à la main (label) ?
	var pgrades [][]string
	var pranges [][][2]int
	var ppieces [][]PitchPiece
	var pfirst []int
	var psegs [][]int
	var obs []box // encombrement des relais, puis des noms écrits le long des tracés
	var ins []LineInput
	for i, l := range in {
		if len(l.Points) < 2 {
			continue
		}
		pts := make([]geom.Point, len(l.Points))
		for j, q := range l.Points {
			pts[j] = geom.Point{X: q[0], Y: q[1]}
		}
		lv := LineView{Segs: geom.SmoothNodes(pts, GeomNodes(l.Nodes), aspect), Label: pts[0], Grade: l.Grade}
		for _, sp := range l.Starts {
			if len(sp) < 2 {
				continue
			}
			q := make([]geom.Point, len(sp))
			for j, p := range sp {
				q[j] = geom.Point{X: p[0], Y: p[1]}
			}
			lv.Starts = append(lv.Starts, geom.SmoothNodes(q, nil, aspect))
		}
		if lv.Grade == "" {
			lv.Grade = "?"
		}
		if l.Border {
			lv.Grade = ""
		}
		// cotation au milieu visuel du tracé, sauf position imposée
		lv.GradePos = geom.PointAlong(lv.Segs, 0.5, aspect)
		if l.GradePos != nil {
			lv.GradePos = geom.Point{X: l.GradePos[0], Y: l.GradePos[1]}
		}
		if l.LabelHint != nil {
			lv.Label = geom.Point{X: l.LabelHint[0], Y: l.LabelHint[1]}
		}
		if l.Label != nil {
			lv.Label = geom.Point{X: l.Label[0], Y: l.Label[1]}
		}
		for _, f := range l.Labels {
			if f > 0 && f < 1 {
				lv.Recalls = append(lv.Recalls, geom.PointAlong(lv.Segs, f, aspect))
			}
		}
		if !l.Border {
			lv.Relays = ResolveRelays(l.Points, l.Belays, l.Top, l.DefaultBelay)
			if end := pts[len(pts)-1]; l.Joined && len(lv.Relays) > 0 && lv.Relays[len(lv.Relays)-1].Pos == end {
				lv.Relays = lv.Relays[:len(lv.Relays)-1] // la référence porte la suite et ses relais
			}
		}
		for _, r := range lv.Relays {
			obs = append(obs, relayBox(r.Pos, aspect, sc.Badge))
		}
		// voie étiquetée : au moins un morceau existe (sinon la cotation de la voie
		// reste) ; ses étiquettes remplacent alors la cotation de la voie
		var rg [][2]int
		allRg := pitchSegRanges(l.Points, l.Belays, lv.Segs, aspect)
		psegs = append(psegs, pointSegs(pts, len(lv.Segs), aspect))
		if len(l.PitchGrades) >= 2 || (l.PitchFirst > 0 && len(l.PitchGrades) >= 1) {
			rg = allRg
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
		ppieces = append(ppieces, pitchPieces(rg, l.PitchGrades, l.PitchFirst, len(lv.Segs)))
		pfirst = append(pfirst, l.PitchFirst)
		pgrades = append(pgrades, l.PitchGrades)
		views = append(views, lv)
		ins = append(ins, l)
		fixed = append(fixed, l.GradePos != nil)
		warned = append(warned, l.Warn)
		nums = append(nums, l.Num)
		lfixed = append(lfixed, l.Label != nil)
		idx = append(idx, i)
	}
	// cotations à position imposée : les pastilles automatiques s'en écartent (sinon une
	// pastille replacée pouvait recouvrir une cotation restée figée)
	var gradeFixed []box
	for i, lv := range views {
		if fixed[i] && lv.Grade != "" {
			gradeFixed = append(gradeFixed, gradeBox(lv.Grade, lv.GradePos, aspect, sc.Grade))
		}
	}
	// étiquettes de rappel : fixes, les pastilles automatiques s'en écartent aussi
	for i, lv := range views {
		for _, c := range lv.Recalls {
			gradeFixed = append(gradeFixed, badgeBoxNum(c, nums[i], aspect, sc.Badge))
		}
	}
	leaders := placeBadges(views, nums, lfixed, aspect, sc.Badge, gradeFixed...)
	// Priorités : positions imposées (label, grade_pos) et pastilles d'abord,
	// puis le nom le long du tracé, qui s'écarte d'elles, puis les cotations
	// et étiquettes automatiques, qui s'écartent du nom.
	var fixedBoxes []box
	for i, lv := range views {
		fixedBoxes = append(fixedBoxes, badgeBoxNum(lv.Label, nums[i], aspect, sc.Badge))
		// étiquettes de rappel : posées sur le tracé, les noms, cotations et étiquettes s'en écartent
		for _, c := range lv.Recalls {
			b := badgeBoxNum(c, nums[i], aspect, sc.Badge)
			fixedBoxes, obs = append(fixedBoxes, b), append(obs, b)
		}
		if fixed[i] && lv.Grade != "" {
			fixedBoxes = append(fixedBoxes, gradeBox(lv.Grade, lv.GradePos, aspect, sc.Grade))
		}
	}
	for i := range views {
		obs = append(obs, nameAlong(&views[i], ins[i], aspect, sc.Name*one(ins[i].NameSize), fixedBoxes)...)
	}
	sides, marks := placeWarnMarks(views, warned, aspect, obs, sc)
	placeGrades(views, fixed, aspect, append(obs, marks...), sc)
	ppos := make([]map[int][2]float64, len(ins))
	for i := range ins {
		ppos[i] = ins[i].PitchPos
	}
	labels := placePitchLabels(views, pgrades, pfirst, pranges, ppos, aspect, append(obs, marks...), sc)
	for k, lv := range views {
		out[idx[k]] = LineGeom{Segs: lv.Segs, Starts: lv.Starts, Label: lv.Label, Recalls: lv.Recalls, Leader: leaders[k], Foot: lv.Foot, Grade: lv.Grade, GradePos: lv.GradePos,
			NameText: lv.NameText, NamePath: lv.NamePath, NameScale: lv.NameScale, NameFactor: lv.NameFactor,
			GradeScale: sc.Grade, BadgeScale: sc.Badge, Relays: lv.Relays, WarnSide: sides[k], PitchLabels: labels[k], PitchPieces: ppieces[k], PointSegs: psegs[k]}
	}
	return out
}

func nameText(r *model.Route) string {
	if r.Line == nil || !r.Line.NameOnLine {
		return ""
	}
	return strings.TrimSpace(r.Name)
}

// fromFoot renvoie la position du pied (premier point effectif) d'une voie à
// départ commun et la voie racine de sa chaîne.
func fromFoot(routes []*model.Route, r *model.Route) ([2]float64, *model.Route) {
	root := r
	for i := 0; i <= model.MaxFromDepth && root.Line != nil && root.Line.From != nil; i++ {
		ref := model.RouteByNum(routes, root.Line.From.Route)
		if ref == nil || ref == root {
			break
		}
		root = ref
	}
	if root.Line != nil && len(root.Line.Points) > 0 {
		return root.Line.Points[0], root
	}
	return [2]float64{}, root
}

// BadgeRange renvoie les couleurs de la longueur la plus facile et de la plus dure
// d'une grande voie, si elles tombent dans des tranches différentes (vides sinon,
// et pour une voie d'une longueur, sauf cotation à cheval sur deux niveaux, « 8c+/9a ») :
// le liseré de sa pastille va de l'une à l'autre.
func BadgeRange(rc *Context, r *model.Route) (easy, hard string) {
	if !r.MultiPitch() {
		if r.Parsed.BandTo == "" {
			return "", ""
		}
		return rc.Theme.BandColor(r.Parsed.Band), rc.Theme.BandColor(r.Parsed.BandTo)
	}
	lo, hi := -1, -1
	var bLo, bHi, bTo string
	for _, p := range r.Pitches {
		g, ok := rc.Topo.System.Parse(p.Grade)
		if !ok || g.IsUnknown() {
			continue
		}
		if lo < 0 || g.Rank < lo {
			lo, bLo = g.Rank, g.Band
		}
		if hi < 0 || g.Rank > hi {
			hi, bHi = g.Rank, g.Band
		}
		bTo = max(bTo, g.BandTo)
	}
	bHi = max(bHi, bTo)
	if lo < 0 || bLo == bHi {
		return "", ""
	}
	return rc.Theme.BandColor(bLo), rc.Theme.BandColor(bHi)
}

// pointSegs renvoie, pour chaque point de pts, le nombre de segments lissés
// (nSegs au total) du premier point jusqu'à lui (voir LineGeom.PointSegs).
func pointSegs(pts []geom.Point, nSegs int, aspect float64) []int {
	spans := geom.Spans(pts, aspect)
	out := make([]int, len(pts))
	for j := range pts {
		for _, sp := range spans {
			if sp.To <= j {
				out[j]++
			}
		}
		out[j] = min(out[j], nSegs)
	}
	return out
}

// commonPrefix renvoie le chemin dessiné de r du pied jusqu'au point e de son
// tracé effectif, avec ses morceaux colorés (coupés en e) ; les morceaux de la
// partie commune d'une voie sont ceux de sa référence.
func commonPrefix(routes []*model.Route, by map[*model.Route]*LineView, r *model.Route, e, depth int) ([]geom.Bezier, []PitchPiece, bool) {
	lv := by[r]
	if lv == nil || depth > model.MaxFromDepth {
		return nil, nil, false
	}
	var pre []geom.Bezier
	var prePieces []PitchPiece
	if r.Line.From != nil {
		ref, idx, _, _, ok := model.Junction(routes, r)
		if !ok {
			return nil, nil, false
		}
		if e <= idx {
			return commonPrefix(routes, by, ref, e, depth+1)
		}
		if pre, prePieces, ok = commonPrefix(routes, by, ref, idx, depth+1); !ok {
			return nil, nil, false
		}
		e -= idx
	}
	if e < 0 || e >= len(lv.PointSegs) {
		return nil, nil, false
	}
	end := lv.PointSegs[e]
	segs := append(append([]geom.Bezier{}, pre...), lv.Segs[:end]...)
	pieces := append([]PitchPiece{}, prePieces...)
	for _, pc := range lv.PitchPieces {
		if pc.Seg0 < end {
			pc.Seg1 = min(pc.Seg1, end)
			pc.Seg0 += len(pre)
			pc.Seg1 += len(pre)
			pieces = append(pieces, pc)
		}
	}
	return segs, pieces, true
}

// commonSuffix renvoie le chemin dessiné de r à partir du point e de son tracé effectif
// jusqu'à son sommet (suite comprise, si r rejoint elle-même une autre voie), avec ses
// morceaux colorés (Index -1 : les longueurs de la référence ne sont pas celles de la
// voie qui la rejoint). ok faux si e tombe dans la partie commune de r avec sa
// propre référence de départ.
func commonSuffix(routes []*model.Route, by map[*model.Route]*LineView, r *model.Route, e, depth int) ([]geom.Bezier, []PitchPiece, bool) {
	lv := by[r]
	if lv == nil || depth > model.MaxFromDepth {
		return nil, nil, false
	}
	if lv.Ref != nil {
		e -= lv.FromIdx
	}
	if e < 0 || e >= len(lv.PointSegs) {
		return nil, nil, false
	}
	start := lv.PointSegs[e]
	segs := append([]geom.Bezier{}, lv.Segs[start:]...)
	var pieces []PitchPiece
	for _, pc := range lv.PitchPieces {
		if pc.Seg1 > start {
			pc.Seg0 = max(pc.Seg0, start) - start
			pc.Seg1 -= start
			pc.Index = -1
			pieces = append(pieces, pc)
		}
	}
	if lv.JoinRef != nil {
		if more, mp, ok := commonSuffix(routes, by, lv.JoinRef, lv.JoinIdx, depth+1); ok {
			segs, pieces = joinPieces(segs, pieces, lv.Color, more, mp, by[lv.JoinRef].Color, lv.Fade, by[lv.JoinRef].Fade)
		}
	}
	return segs, pieces, true
}

// joinPieces met bout à bout deux chemins et leurs morceaux colorés. Les morceaux
// couvrent tout le chemin ou sont absents (voie d'une seule couleur) : si un seul des
// deux en a, l'autre reçoit un morceau de raccord à sa couleur (ca, cb ; dégradés fa, fb).
func joinPieces(a []geom.Bezier, pa []PitchPiece, ca string, b []geom.Bezier, pb []PitchPiece, cb string, fa, fb *Fade) ([]geom.Bezier, []PitchPiece) {
	if len(pa) > 0 || len(pb) > 0 || fa != nil || fb != nil {
		if len(pa) == 0 && len(a) > 0 {
			pa = []PitchPiece{{Index: -1, Color: ca, Fade: fa, Seg1: len(a)}}
		}
		if len(pb) == 0 && len(b) > 0 {
			pb = []PitchPiece{{Index: -1, Color: cb, Fade: fb, Seg1: len(b)}}
		}
	}
	out := append([]PitchPiece{}, pa...)
	for _, pc := range pb {
		pc.Seg0 += len(a)
		pc.Seg1 += len(a)
		out = append(out, pc)
	}
	return append(append([]geom.Bezier{}, a...), b...), out
}

// Lines calcule les tracés des voies du secteur portés par la photo : pour chaque voie,
// son tracé sur cette photo (line ou lines, voir model.RoutesOnPhoto).
//
// Une voie à départ commun (line.from) ne dessine que son tracé propre, à partir
// du point de départ sur sa référence : la partie commune est dessinée une seule fois, par
// la référence (LineView.Common ne sert qu'à la mettre en évidence). Sa pastille
// est au pied de la voie commune, à côté de celle de la référence.
// BorderRef : la voie d'origine d'une voie voisine (model.Border) et son secteur.
type BorderRef struct {
	Sector *model.Sector
	Route  *model.Route
}

// BorderText : une voie voisine en clair, pour une légende : « P12 L'arête, 6a — Pilier de la Vigie »
// (num : le numéro préfixé écrit dans sa pastille).
func BorderText(num string, br *BorderRef) string {
	t := num + " " + br.Route.Name
	if g := br.Route.EffGrade(); g != "" {
		t += ", " + g
	}
	return t + " — " + br.Sector.Name
}

func Lines(rc *Context, s *model.Sector, p *model.Photo) []LineView {
	overview := s.IsOverview(p.ID)
	var routes []*model.Route
	var in []LineInput
	st := rc.Topo.SiteOf(s)
	sc := PhotoScales(rc.Theme, p)
	refs := map[*model.Route]*model.Route{}
	idxs := map[*model.Route]int{}
	jrefs := map[*model.Route]*model.Route{}
	jidxs := map[*model.Route]int{}
	seats := map[[2]float64]int{} // pied -> nombre de voies déjà posées à ce pied
	// vue de la photo : Line est le tracé de chaque voie sur cette photo ; les LineView
	// renvoyées désignent les voies d'origine (orig)
	view, _ := s.RoutesOn(p.ID) // tracés de la photo, et ceux déduits de ses zooms
	if HasDrawing(rc, p) {
		trimFeet(view, p)
	}
	orig := make(map[*model.Route]*model.Route, len(view))
	for i, v := range view {
		orig[v] = s.Routes[i]
	}
	for _, r := range view {
		l := r.Line
		if l == nil || l.Photo != p.ID || len(l.Points) < 2 {
			continue
		}
		var pitchGrades []string
		first := 0
		label := l.Label
		var hint *[2]float64
		if ref, idx, k, _, ok := model.Junction(view, r); ok {
			refs[r], idxs[r], first = ref, idx, k
			foot, root := fromFoot(view, r)
			if label == nil {
				if root.Line.Label != nil {
					foot = *root.Line.Label
				}
				n := seats[foot] + 1
				seats[foot] = n
				hint = &[2]float64{foot[0] + float64(n)*badgeSize*sc.Badge*1.08, foot[1]} // à droite de la pastille de la référence
			}
		}
		joined := false
		if ref, idx, _, ok := model.JoinAt(view, r); ok {
			jrefs[r], jidxs[r], joined = ref, idx, true
		}
		if rc.Theme.PitchLabels() && r.MultiPitch() {
			for _, pt := range r.Pitches {
				pitchGrades = append(pitchGrades, pt.Grade)
			}
			if first > len(pitchGrades) {
				first = len(pitchGrades)
			}
			pitchGrades = pitchGrades[first:]
		}
		routes = append(routes, r)
		var starts [][][2]float64
		for _, st := range l.Starts {
			if p := st.Path(l); p != nil {
				starts = append(starts, p)
			}
		}
		in = append(in, LineInput{Points: l.Points, Starts: starts, Nodes: l.Nodes, Label: label, Labels: l.Labels, LabelHint: hint, Num: r.Num, Grade: r.EffGrade(), GradePos: l.GradePos, PitchPos: l.PitchPos,
			NameText: nameText(r), NameAt: l.EffNameAt(), NameSide: l.EffNameSide(), NameSize: l.EffNameSize(),
			Belays: l.Belays, Top: l.Top, DefaultBelay: rc.Theme.BelayDefault(), Joined: joined, Warn: RouteWarned(r),
			PitchGrades: pitchGrades, PitchFirst: first})
	}
	// voies des secteurs voisins (borders) : après celles du secteur ; Route est une copie de la voie d'origine
	// (numéro préfixé de l'abréviation de son secteur, tracé de ce secteur-ci)
	borders := map[*model.Route]*BorderRef{}
	for _, b := range s.Borders {
		l := b.Line
		if l == nil || l.Photo != p.ID || len(l.Points) < 2 {
			continue
		}
		ns, ref := st.BorderRoute(b)
		if ref == nil || ns == s {
			continue
		}
		cp := *ref
		cp.Num, cp.Line, cp.Lines, cp.Pitches, cp.Warning = ns.Short()+ref.Num, l, nil, nil, ""
		borders[&cp] = &BorderRef{Sector: ns, Route: ref}
		routes = append(routes, &cp)
		in = append(in, LineInput{Points: l.Points, Nodes: l.Nodes, Label: l.Label, Labels: l.Labels, Num: cp.Num, Border: true})
	}
	var out []LineView
	for i, g := range Layout(in, p.Aspect(), PhotoScales(rc.Theme, p)) {
		r := routes[i]
		w, dash, halo := EffLineStyle(rc.Theme, p, r.Line, r.IsProject(), overview)
		lv := LineView{
			Route:     r,
			Color:     rc.Theme.BandColor(r.Parsed.Band),
			TextColor: rc.Theme.BandText(r.Parsed.Band),
			Dotted:    dash == model.DashDotted,
			Width:     w, Dash: dash, Halo: halo,
			Segs:     g.Segs,
			Starts:   g.Starts,
			Label:    g.Label,
			Recalls:  g.Recalls,
			Leader:   g.Leader,
			Foot:     g.Foot,
			Grade:    g.Grade,
			GradePos: g.GradePos,
			NameText: g.NameText, NamePath: g.NamePath, NameScale: g.NameScale, NameFactor: g.NameFactor,
			GradeScale: g.GradeScale, BadgeScale: g.BadgeScale,
		}
		lv.Relays, lv.PitchLabels, lv.PitchPieces, lv.PointSegs = g.Relays, g.PitchLabels, g.PitchPieces, g.PointSegs
		lv.Fade = newFade(rc, r.Parsed, lv.Segs, p.Aspect())
		lv.Ref, lv.FromIdx = refs[r], idxs[r]
		lv.JoinRef, lv.JoinIdx = jrefs[r], jidxs[r]
		for k := range lv.PitchPieces {
			pp := &lv.PitchPieces[k]
			pp.Color, pp.Fade = lv.Color, lv.Fade
			if pp.Grade != "" {
				pg, _ := rc.Topo.System.Parse(pp.Grade)
				pp.Color, pp.Fade = rc.Theme.BandColor(pg.Band), newFade(rc, pg, lv.Segs[pp.Seg0:pp.Seg1], p.Aspect())
			}
		}
		for k := range lv.PitchLabels {
			pl := &lv.PitchLabels[k]
			pl.Color, pl.TextColor = lv.Color, lv.TextColor
			if pl.Grade != "" {
				pg, _ := rc.Topo.System.Parse(pl.Grade)
				pl.Color, pl.TextColor = rc.Theme.BandColor(pg.Band), rc.Theme.BandText(pg.Band)
				if pg.BandTo != "" {
					pl.ColorTo = rc.Theme.BandColor(pg.BandTo)
				}
			}
		}
		if br := borders[r]; br != nil {
			lv.Border, lv.Dotted, lv.Dash = br, false, model.DashDashed
			out = append(out, lv)
			continue
		}
		lv.Warned, lv.WarnSide, lv.WarnOwn = g.WarnSide != "", g.WarnSide, WarningText(r.Warning) != ""
		lv.BadgeEasy, lv.BadgeHard = BadgeRange(rc, r)
		if r.Status == "closed" { // voie fermée : grise, en tirets, longueurs comprises
			lv.Closed, lv.Color, lv.TextColor, lv.Fade = true, ClosedColor, ClosedText, nil
			lv.Dash, lv.Dotted, lv.BadgeEasy, lv.BadgeHard = model.DashDashed, false, "", ""
			for k := range lv.PitchPieces {
				lv.PitchPieces[k].Color, lv.PitchPieces[k].Fade = ClosedColor, nil
			}
			for k := range lv.PitchLabels {
				lv.PitchLabels[k].Color, lv.PitchLabels[k].TextColor, lv.PitchLabels[k].ColorTo = ClosedColor, ClosedText, ""
			}
		}
		out = append(out, lv)
	}
	by := make(map[*model.Route]*LineView, len(out))
	for i := range out {
		by[out[i].Route] = &out[i]
	}
	for i := range out {
		lv := &out[i]
		if lv.Ref != nil {
			if segs, pieces, ok := commonPrefix(view, by, lv.Ref, lv.FromIdx, 0); ok {
				lv.Common = &CommonPart{Color: by[lv.Ref].Color, Fade: by[lv.Ref].Fade, Segs: segs, Pieces: pieces}
			}
		}
		if lv.JoinRef != nil {
			if segs, pieces, ok := commonSuffix(view, by, lv.JoinRef, lv.JoinIdx, 0); ok && len(segs) > 0 {
				if lv.Common == nil {
					lv.Common = &CommonPart{Color: by[lv.JoinRef].Color, Fade: by[lv.JoinRef].Fade}
				}
				c := lv.Common
				c.Segs, c.Pieces = joinPieces(c.Segs, c.Pieces, c.Color, segs, pieces, by[lv.JoinRef].Color, c.Fade, by[lv.JoinRef].Fade)
			}
		}
	}
	for i := range out {
		if o, ok := orig[out[i].Route]; ok {
			out[i].Route = o
		}
		if out[i].Ref != nil {
			out[i].Ref = orig[out[i].Ref]
		}
	}
	return out
}
