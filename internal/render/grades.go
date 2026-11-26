package render

import (
	"math"
	"sort"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
)

// Encombrement approximatif d'une cotation écrite sur un tracé, en fraction de
// la largeur de la photo. Les deux rendus (PDF et site) utilisent une taille de
// texte proche de ces valeurs ; une petite marge évite les contacts.
const (
	gradeHeight    = 0.020 // hauteur d'une ligne de cotation
	gradeCharWidth = 0.012 // largeur moyenne d'un caractère
	badgeSize      = 0.026 // pastille numérotée (carré)
	relaySize      = 0.020 // symbole de relais (carré), à l'échelle des pastilles
)

// Fractions de longueur essayées, du milieu vers les extrémités du tracé.
var gradeFracs = []float64{0.5, 0.44, 0.56, 0.38, 0.62, 0.32, 0.68, 0.26, 0.74, 0.2, 0.8}

type box struct{ x0, y0, x1, y1 float64 }

func (a box) overlap(b box) float64 {
	w := math.Min(a.x1, b.x1) - math.Max(a.x0, b.x0)
	h := math.Min(a.y1, b.y1) - math.Max(a.y0, b.y0)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// boxes travaillent en coordonnées normalisées (0..1 sur chaque axe) ; aspect
// = largeur/hauteur convertit les tailles exprimées en fraction de largeur.
// scale : facteur de taille du texte (1 = taille de base).
func gradeBox(text string, c geom.Point, aspect, scale float64) box {
	hw := scale * gradeCharWidth * float64(utf8.RuneCountInString(text)) / 2
	hh := scale * gradeHeight * aspect / 2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

func badgeBox(c geom.Point, aspect, scale float64) box {
	hw, hh := scale*badgeSize/2, scale*badgeSize*aspect/2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

func relayBox(c geom.Point, aspect, scale float64) box {
	hw, hh := scale*relaySize/2, scale*relaySize*aspect/2
	return box{c.X - hw, c.Y - hh, c.X + hw, c.Y + hh}
}

// placeGrades positionne les cotations le long de leur tracé en évitant les
// chevauchements entre elles et avec les pastilles numérotées. Les positions
// imposées (fixed[i]) ne bougent pas et servent d'obstacles, de même que extra
// (noms de voies écrits le long des tracés).
func placeGrades(lines []LineView, fixed []bool, aspect float64, extra []box, sc Scales) {
	if aspect <= 0 {
		aspect = 1
	}
	obstacles := append([]box(nil), extra...) // noms écrits le long des tracés
	for i, lv := range lines {
		obstacles = append(obstacles, badgeBox(lv.Label, aspect, sc.Badge))
		if fixed[i] && lv.Grade != "" { //nolint:gosec // G602 : fixed a la longueur de lines (render.go)
			obstacles = append(obstacles, gradeBox(lv.Grade, lv.GradePos, aspect, sc.Grade))
		}
	}
	// de gauche à droite : un ordre stable donne des résultats prévisibles
	order := make([]int, 0, len(lines))
	for i := range lines {
		if !fixed[i] && lines[i].Grade != "" { //nolint:gosec // G602 : fixed a la longueur de lines (render.go)
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return lines[order[a]].GradePos.X < lines[order[b]].GradePos.X
	})
	for _, i := range order {
		lv := &lines[i]
		cost := func(p geom.Point) float64 {
			b := gradeBox(lv.Grade, p, aspect, sc.Grade)
			c := 0.0
			for _, o := range obstacles {
				c += o.overlap(b)
			}
			return c
		}
		best, bestCost := lv.GradePos, math.Inf(1)
		// 1. sur le trait, du milieu vers les extrémités
		for _, f := range gradeFracs {
			p := geom.PointAlong(lv.Segs, f, aspect)
			if c := cost(p); c < bestCost {
				best, bestCost = p, c
			}
			if bestCost == 0 {
				break // première place libre, au plus près du milieu
			}
		}
		// 2. aucune place libre sur le trait (un long nom l'occupe, voies
		// serrées) : à côté du trait, à gauche puis à droite, toujours du
		// milieu vers les extrémités
		if bestCost > 0 {
			dx := gradeBox(lv.Grade, geom.Point{}, aspect, sc.Grade).x1 + gradeSideGap
		side:
			for _, f := range gradeFracs {
				on := geom.PointAlong(lv.Segs, f, aspect)
				for _, d := range []float64{-dx, dx} {
					p := geom.Point{X: on.X + d, Y: on.Y}
					if p.X < 0 || p.X > 1 {
						continue
					}
					if c := cost(p); c < bestCost {
						best, bestCost = p, c
						if c == 0 {
							break side
						}
					}
				}
			}
		}
		lv.GradePos = best
		obstacles = append(obstacles, gradeBox(lv.Grade, best, aspect, sc.Grade))
	}
}

// gradeSideGap : écart entre le trait et une cotation déportée à côté de lui.
const gradeSideGap = 0.004
