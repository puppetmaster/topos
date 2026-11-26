package model

import (
	"sort"

	"github.com/puppetmaster/topos/internal/grade"
)

// MultiPitch indique une grande voie : au moins deux longueurs.
func (r *Route) MultiPitch() bool { return len(r.Pitches) >= 2 }

// EffGrade renvoie la cotation à afficher : celle de la voie, à défaut la
// cotation calculée des longueurs (le maximum), à défaut vide.
func (r *Route) EffGrade() string {
	if r.Grade != "" {
		return r.Grade
	}
	return r.GradeAuto
}

// EffLength renvoie la longueur à afficher en mètres : celle de la voie, à
// défaut la somme des longueurs.
func (r *Route) EffLength() int {
	if r.Length > 0 {
		return r.Length
	}
	return r.LengthAuto
}

// AutoGrade renvoie la cotation maximale des longueurs lisibles (vide si
// aucune n'est cotée).
func (r *Route) AutoGrade(sys grade.System) string {
	best, rank := "", -1
	for _, p := range r.Pitches {
		g, ok := sys.Parse(p.Grade)
		if ok && g.Rank > rank {
			best, rank = p.Grade, g.Rank
		}
	}
	return best
}

// AutoLength renvoie la somme des mètres des longueurs.
func (r *Route) AutoLength() int {
	n := 0
	for _, p := range r.Pitches {
		n += p.Length
	}
	return n
}

// PitchEnds renvoie les indices de points des relais, triés par position : les
// relais intermédiaires valides (hors pied et dernier point, sans doublon)
// puis le dernier point, qui est toujours un relais (le sommet).
func (l *Line) PitchEnds() []int {
	if l == nil || len(l.Points) < 2 {
		return nil
	}
	last := len(l.Points) - 1
	seen := map[int]bool{}
	var ends []int
	for _, b := range l.Belays {
		if b.At > 0 && b.At < last && !seen[b.At] {
			seen[b.At] = true
			ends = append(ends, b.At)
		}
	}
	sort.Ints(ends)
	return append(ends, last)
}

// NumBelays renvoie le nombre de relais du tracé, sommet compris (0 sans tracé).
func (r *Route) NumBelays() int { return len(r.Line.PitchEnds()) }

// PitchRanges renvoie, pour chaque morceau du tracé entre deux relais, les
// indices de points de départ et d'arrivée (le premier part du pied).
func (l *Line) PitchRanges() [][2]int {
	var out [][2]int
	from := 0
	for _, e := range l.PitchEnds() {
		out = append(out, [2]int{from, e})
		from = e
	}
	return out
}
