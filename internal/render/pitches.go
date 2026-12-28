package render

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"math"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

// Étiquettes des longueurs d'une grande voie : une par morceau du tracé (entre
// deux relais), « L2 » au-dessus de la cotation de la longueur (« L2 » seul si
// elle n'en a pas), posée à côté du milieu du morceau. Elle remplace la
// cotation de la voie sur la photo.
const (
	// pitchLabelScale : taille de « L2 » quand il est seul, relative à celle des
	// cotations.
	pitchLabelScale = 0.8
	// pitchNumScale : taille de « L2 » au-dessus de la cotation (taille normale).
	pitchNumScale = 0.7
	// pitchLabelGap : écart entre le trait et l'étiquette.
	pitchLabelGap = 0.005
	// curveObstacle : demi-côté (fraction de la largeur) des petits obstacles
	// qui représentent les traits des tracés.
	curveObstacle = 0.002
)

// PitchLabel est l'étiquette d'une longueur : Text (« L1 »), Grade (cotation de
// la longueur, vide si elle n'en a pas), centre Pos, et les segments lissés du
// morceau, Segs[Seg0:Seg1] du tracé. Index est le rang de la longueur (0 = L1).
// Color et TextColor (couleur de la cotation de la longueur, ou de la voie
// sans cotation) sont remplis par Lines.
type PitchLabel struct {
	Text, Grade      string
	Index            int
	Color, TextColor string
	ColorTo          string // couleur de la seconde moitié d'une cotation à cheval sur deux niveaux (vide sinon)
	Pos              geom.Point
	Seg0, Seg1       int
}

// pitchBox : encombrement d'une étiquette de longueur centrée en c (« L2 »
// au-dessus de la cotation, ou « L2 » seul).
func pitchBox(text, grade string, c geom.Point, aspect, scale float64) box {
	if grade == "" {
		return gradeBox(text, c, aspect, scale*pitchLabelScale)
	}
	w := math.Max(pitchNumScale*float64(utf8.RuneCountInString(text)), float64(utf8.RuneCountInString(grade)))
	hw := scale * gradeCharWidth * w / 2
	hh := scale * gradeHeight * aspect * (1 + pitchNumScale + 0.1) / 2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

// pitchRanges convertit les morceaux du tracé (indices de points) en intervalles
// de segments lissés, en ignorant les morceaux dégénérés.
func pitchSegRanges(pts [][2]float64, belays []model.Belay, segs []geom.Bezier, aspect float64) [][2]int {
	line := &model.Line{Points: pts, Belays: belays}
	gp := make([]geom.Point, len(pts))
	for i, q := range pts {
		gp[i] = geom.Point{X: q[0], Y: q[1]}
	}
	spans := geom.Spans(gp, aspect)
	var out [][2]int
	for _, r := range line.PitchRanges() {
		k0, k1 := -1, -1
		for k, sp := range spans {
			if sp.From >= r[0] && sp.To <= r[1] {
				if k0 < 0 {
					k0 = k
				}
				k1 = k + 1
			}
		}
		if k0 < 0 || k1 > len(segs) {
			out = append(out, [2]int{0, 0})
			continue
		}
		out = append(out, [2]int{k0, k1})
	}
	return out
}

// placePitchLabels pose les étiquettes des longueurs des tracés étiquetés
// (ranges[i] = morceaux du tracé i, nil : pas d'étiquettes ; grades[i] =
// cotation de chaque longueur ; fixed[i] = positions imposées, par numéro de
// longueur). Les étiquettes automatiques évitent les obstacles (relais, pastilles,
// cotations, noms), les étiquettes imposées et les traits des tracés.
func placePitchLabels(lines []LineView, grades [][]string, firsts []int, ranges [][][2]int, fixed []map[int][2]float64, aspect float64, obstacles []box, sc Scales) [][]PitchLabel {
	out := make([][]PitchLabel, len(lines))
	any := false
	for _, r := range ranges {
		if r != nil {
			any = true
		}
	}
	if !any {
		return out
	}
	obs := append([]box(nil), obstacles...)
	for _, lv := range lines {
		obs = append(obs, badgeBox(lv.Label, aspect, sc.Badge))
		if lv.Grade != "" {
			obs = append(obs, gradeBox(lv.Grade, lv.GradePos, aspect, sc.Grade))
		}
		for _, sg := range lv.Segs {
			for i := 0; i <= 16; i++ {
				p := sg.At(float64(i) / 16)
				obs = append(obs, box{p.X - curveObstacle, p.Y - curveObstacle*aspect, p.X + curveObstacle, p.Y + curveObstacle*aspect})
			}
		}
	}
	ls := sc.Grade
	// position imposée de l'étiquette j du tracé i, s'il y en a une
	fixedAt := func(i, j int) (geom.Point, bool) {
		if i >= len(fixed) {
			return geom.Point{}, false
		}
		p, ok := fixed[i][j+firsts[i]+1]
		return geom.Point{X: p[0], Y: p[1]}, ok
	}
	for i := range lines {
		for j, r := range ranges[i] {
			if p, ok := fixedAt(i, j); ok && j < len(grades[i]) && r[1] > r[0] {
				obs = append(obs, pitchBox(fmt.Sprintf("L%d", j+firsts[i]+1), grades[i][j], p, aspect, ls))
			}
		}
	}
	fracs := []float64{0.5, 0.42, 0.58, 0.34, 0.66, 0.26, 0.74}
	for i, lv := range lines {
		for j, r := range ranges[i] {
			if j >= len(grades[i]) || r[1] <= r[0] {
				continue
			}
			text, grade := fmt.Sprintf("L%d", j+firsts[i]+1), grades[i][j]
			if p, ok := fixedAt(i, j); ok {
				out[i] = append(out[i], PitchLabel{Text: text, Grade: grade, Index: j + firsts[i], Pos: p, Seg0: r[0], Seg1: r[1]})
				continue
			}
			sub := lv.Segs[r[0]:r[1]]
			cost := func(p geom.Point) float64 {
				b := pitchBox(text, grade, p, aspect, ls)
				c := 0.0
				for _, o := range obs {
					c += o.overlap(b)
				}
				// hors de la photo : très mauvais
				if b.x0 < 0 || b.x1 > 1 || b.y0 < 0 || b.y1 > 1 {
					c += 1
				}
				return c
			}
			hw := pitchBox(text, grade, geom.Point{}, aspect, ls).x1
			best, bestCost := geom.Point{}, math.Inf(1)
		search:
			for _, f := range fracs {
				on := geom.PointAlong(sub, f, aspect)
				for _, d := range []float64{-(hw + pitchLabelGap), hw + pitchLabelGap} {
					p := geom.Point{X: on.X + d, Y: on.Y}
					if c := cost(p); c < bestCost {
						best, bestCost = p, c
						if c == 0 {
							break search
						}
					}
				}
			}
			out[i] = append(out[i], PitchLabel{Text: text, Grade: grade, Index: j + firsts[i], Pos: best, Seg0: r[0], Seg1: r[1]})
			obs = append(obs, pitchBox(text, grade, best, aspect, ls))
		}
	}
	return out
}

// PitchPiece est un morceau du tracé d'une grande voie (Segs[Seg0:Seg1]) dessiné
// à la couleur de sa cotation. Index est le rang de la longueur (0 = L1), -1 pour
// un morceau de raccord qui ne porte aucune longueur ; Grade est vide si la
// longueur n'a pas de cotation, Color (remplie par Lines) est alors celle de la voie.
type PitchPiece struct {
	Index      int
	Grade      string
	Color      string
	Fade       *Fade // longueur à cheval sur deux niveaux (nil sinon)
	Seg0, Seg1 int
}

// pitchPieces découpe les nSegs segments d'une voie en morceaux colorés : un par
// longueur (ranges), dans l'ordre du tracé, plus des morceaux de raccord (Index
// -1, couleur de la voie) pour tout segment qu'aucune longueur ne couvre, de sorte
// que le tracé n'a jamais de trou. first : rang de la première longueur décrite
// (0, ou k pour une voie dont le tracé propre part du relais k d'une autre voie).
// nil si la voie n'est pas étiquetée (ranges nil).
func pitchPieces(ranges [][2]int, grades []string, first, nSegs int) []PitchPiece {
	if ranges == nil {
		return nil
	}
	var out []PitchPiece
	next := 0
	fill := func(to int) {
		if to > next {
			out = append(out, PitchPiece{Index: -1, Seg0: next, Seg1: to})
			next = to
		}
	}
	for j, r := range ranges {
		if r[1] <= r[0] || r[0] < next || r[1] > nSegs {
			continue
		}
		fill(r[0])
		g := ""
		if j < len(grades) {
			g = grades[j]
		}
		out = append(out, PitchPiece{Index: j + first, Grade: g, Seg0: r[0], Seg1: r[1]})
		next = r[1]
	}
	fill(nSegs)
	return out
}

// HasPitchHalo indique si l'un des tracés est une grande voie dessinée en
// morceaux colorés (donc avec le halo du thème, s'il est visible).
func HasPitchHalo(lines []LineView) bool {
	for _, lv := range lines {
		if len(lv.PitchPieces) > 0 {
			return true
		}
	}
	return false
}

// HaloLegendType : identifiant de l'entrée « Grande voie » dans les légendes
// (à côté des types de relais, qui ont leur propre identifiant).
const HaloLegendType = "halo"

// HaloLegendLabel : libellé de l'entrée de légende du halo.
func HaloLegendLabel(lang string) string {
	return i18n.T(lang, "Grande voie")
}
