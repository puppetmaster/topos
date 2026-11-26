package render

import (
	"fmt"
	"math"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

// Étiquettes « L1 », « L2 »… des longueurs d'une grande voie, posées à côté du
// milieu de chaque morceau du tracé.
const (
	// pitchLabelScale : taille de l'étiquette relative à celle des cotations.
	pitchLabelScale = 0.8
	// pitchLabelGap : écart entre le trait et l'étiquette.
	pitchLabelGap = 0.005
	// curveObstacle : demi-côté (fraction de la largeur) des petits obstacles
	// qui représentent les traits des tracés.
	curveObstacle = 0.002
)

// PitchLabel est l'étiquette d'une longueur : Text (« L1 »), centre Pos, et les
// segments lissés du morceau, Segs[Seg0:Seg1] du tracé.
type PitchLabel struct {
	Text       string
	Pos        geom.Point
	Seg0, Seg1 int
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

// placePitchLabels pose les étiquettes des longueurs des tracés à plusieurs
// longueurs (pitches[i] = nombre de longueurs du tracé i). Elles évitent les
// obstacles (relais, pastilles, cotations, noms) et les traits des tracés ;
// hide les supprime.
func placePitchLabels(lines []LineView, in []LineInput, pitches []int, aspect float64, obstacles []box, sc Scales) [][]PitchLabel {
	out := make([][]PitchLabel, len(lines))
	any := false
	for _, n := range pitches {
		if n >= 2 {
			any = true
		}
	}
	if !any {
		return out
	}
	obs := append([]box(nil), obstacles...)
	for _, lv := range lines {
		obs = append(obs, badgeBox(lv.Label, aspect, sc.Badge))
		obs = append(obs, gradeBox(lv.Grade, lv.GradePos, aspect, sc.Grade))
		for _, sg := range lv.Segs {
			for i := 0; i <= 16; i++ {
				p := sg.At(float64(i) / 16)
				obs = append(obs, box{p.X - curveObstacle, p.Y - curveObstacle*aspect, p.X + curveObstacle, p.Y + curveObstacle*aspect})
			}
		}
	}
	ls := sc.Grade * pitchLabelScale
	fracs := []float64{0.5, 0.42, 0.58, 0.34, 0.66, 0.26, 0.74}
	for i, lv := range lines {
		n := pitches[i]
		if n < 2 {
			continue
		}
		ranges := pitchSegRanges(in[i].Points, in[i].Belays, lv.Segs, aspect)
		for j := 0; j < n && j < len(ranges); j++ {
			r := ranges[j]
			if r[1] <= r[0] {
				continue
			}
			text := fmt.Sprintf("L%d", j+1)
			sub := lv.Segs[r[0]:r[1]]
			cost := func(p geom.Point) float64 {
				b := gradeBox(text, p, aspect, ls)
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
			hw := gradeBox(text, geom.Point{}, aspect, ls).x1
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
			out[i] = append(out[i], PitchLabel{Text: text, Pos: best, Seg0: r[0], Seg1: r[1]})
			obs = append(obs, gradeBox(text, best, aspect, ls))
		}
	}
	return out
}
