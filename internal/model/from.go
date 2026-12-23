package model

import (
	"github.com/puppetmaster/topos/internal/i18n"
)

// From : départ commun d'une voie avec une autre (une variante, par exemple).
// Le tracé propre de la voie (Line.Points) commence sur le tracé de la voie de
// référence Route (son numéro, dans le même secteur), à l'un de ces endroits :
//   - Belay (k ≥ 1) : son k-ième relais intermédiaire, dans l'ordre du tracé
//     effectif de la référence ;
//   - Point (j ≥ 1) : le point j de son tracé propre (Line.Points de la
//     référence, 0 = son premier point), relais ou non.
//
// Un seul des deux est renseigné. Le premier point propre de la voie coïncide
// avec cet endroit ; son chemin effectif est celui de la référence du pied
// jusque-là, puis son tracé propre.
type From struct {
	Route string `yaml:"route" json:"route"`
	Belay int    `yaml:"belay,omitempty" json:"belay,omitempty"`
	Point int    `yaml:"point,omitempty" json:"point,omitempty"`
}

// MaxFromDepth borne la longueur d'une chaîne de départs communs (garde-fou
// contre les cycles ; une seule profondeur suffit en pratique).
const MaxFromDepth = 8

// RouteByNum renvoie la voie de ce numéro dans la liste (nil si absente).
func RouteByNum(routes []*Route, num string) *Route {
	for _, r := range routes {
		if r.Num == num {
			return r
		}
	}
	return nil
}

// RouteByNum renvoie la voie de ce numéro dans le secteur (nil si absente).
func (s *Sector) RouteByNum(num string) *Route { return RouteByNum(s.Routes, num) }

// ErrFrom décrit un départ commun inutilisable.
var ErrFrom = i18n.New("départ commun invalide")

// EffectiveLine renvoie le tracé complet de r parmi routes : celui de la
// référence du pied au relais de départ, puis le tracé propre de r (le premier
// point propre remplace le relais). Sans départ commun, c'est r.Line elle-même.
// Les relais du résultat sont ceux de la référence jusqu'au relais commun inclus
// (types compris), puis les relais propres décalés ; Top est celui de r.
// Erreur (enveloppe ErrFrom) : référence absente ou sur une autre photo, relais
// inexistant, chaîne circulaire ou trop longue. Nodes n'est pas repris.
func EffectiveLine(routes []*Route, r *Route) (*Line, error) {
	return effLine(routes, r, 0, map[*Route]bool{})
}

func effLine(routes []*Route, r *Route, depth int, seen map[*Route]bool) (*Line, error) {
	l := r.Line
	if l == nil || l.From == nil {
		return l, nil
	}
	if seen[r] || depth > MaxFromDepth {
		return nil, i18n.Errorf("%w : chaîne circulaire ou trop longue (voie %s)", ErrFrom, r.Num)
	}
	seen[r] = true
	defer delete(seen, r)
	ref := RouteByNum(routes, l.From.Route)
	switch {
	case ref == r:
		return nil, i18n.Errorf("%w : la voie %q part d'elle-même", ErrFrom, l.From.Route)
	case ref == nil:
		return nil, i18n.Errorf("%w : la voie %q n'existe pas", ErrFrom, l.From.Route)
	case ref.Line == nil || len(ref.Line.Points) < 2:
		return nil, i18n.Errorf("%w : la voie %q n'a pas de tracé", ErrFrom, ref.Num)
	case ref.Line.Photo != l.Photo:
		return nil, i18n.Errorf("%w : la voie %q est sur une autre photo", ErrFrom, ref.Num)
	}
	re, err := effLine(routes, ref, depth+1, seen)
	if err != nil {
		return nil, err
	}
	idx, _, err := junction(re, ref, l.From)
	if err != nil {
		return nil, err
	}
	out := &Line{Photo: l.Photo, Top: l.Top}
	out.Points = append(append([][2]float64{}, re.Points[:idx]...), l.Points...)
	for _, b := range re.Belays {
		if b.At <= idx {
			out.Belays = append(out.Belays, b)
		}
	}
	for _, b := range l.Belays {
		out.Belays = append(out.Belays, Belay{At: b.At + idx, Type: b.Type})
	}
	return out, nil
}

// junction renvoie l'indice idx, dans le tracé effectif re de la référence ref,
// de l'endroit d'où part la voie (f), et le nombre k de relais intermédiaires de
// re jusque-là inclus : les longueurs que la voie partage avec sa référence.
func junction(re *Line, ref *Route, f *From) (idx, k int, err error) {
	ends := re.PitchEnds()
	switch {
	case f.Belay != 0 && f.Point != 0:
		return 0, 0, i18n.Errorf("%w : belay ou point, pas les deux", ErrFrom)
	case f.Point != 0:
		own := len(ref.Line.Points)
		if f.Point < 1 || f.Point > own-1 {
			return 0, 0, i18n.Errorf("%w : la voie %q n'a pas de point %d (points 1 à %d)", ErrFrom, ref.Num, f.Point, own-1)
		}
		idx = len(re.Points) - own + f.Point
		for _, e := range ends[:len(ends)-1] {
			if e <= idx {
				k++
			}
		}
		return idx, k, nil
	}
	k = f.Belay
	if k < 1 || k > len(ends)-1 {
		return 0, 0, i18n.Errorf("%w : la voie %q n'a pas de relais %d (%d relais intermédiaire(s))", ErrFrom, ref.Num, k, len(ends)-1)
	}
	return ends[k-1], k, nil
}

// Junction décrit le départ commun utilisable de r : sa voie de référence ref,
// l'indice idx de l'endroit de départ dans le tracé effectif de ref, sa position
// pos et le nombre k de longueurs partagées (relais intermédiaires de ref
// jusque-là inclus). ok faux sans départ commun ou s'il est inutilisable.
func Junction(routes []*Route, r *Route) (ref *Route, idx, k int, pos [2]float64, ok bool) {
	if r.Line == nil || r.Line.From == nil {
		return nil, 0, 0, pos, false
	}
	if _, err := EffectiveLine(routes, r); err != nil {
		return nil, 0, 0, pos, false
	}
	ref = RouteByNum(routes, r.Line.From.Route)
	re, err := EffectiveLine(routes, ref)
	if err != nil || re == nil {
		return nil, 0, 0, pos, false
	}
	if idx, k, err = junction(re, ref, r.Line.From); err != nil {
		return nil, 0, 0, pos, false
	}
	return ref, idx, k, re.Points[idx], true
}

// FromRef renvoie la voie de référence de r et le nombre k de longueurs qu'elle
// partage avec elle, si le départ commun de r est utilisable (ok faux sinon, ou
// sans départ commun).
func FromRef(routes []*Route, r *Route) (ref *Route, k int, ok bool) {
	ref, _, k, _, ok = Junction(routes, r)
	return ref, k, ok
}

// AlignFrom ramène le premier point du tracé propre de chaque voie à départ
// commun sur son point de départ (relais ou point de la référence ; au
// chargement et à l'enregistrement : un tracé légèrement décalé est recollé). Les voies dont le départ commun est
// inutilisable ne sont pas touchées (Check les signale). Renvoie le nombre de
// voies déplacées.
func AlignFrom(routes []*Route) int {
	done := map[*Route]bool{}
	n := 0
	var align func(r *Route, depth int)
	align = func(r *Route, depth int) {
		if done[r] || depth > MaxFromDepth || r.Line == nil || r.Line.From == nil {
			return
		}
		done[r] = true
		if ref := RouteByNum(routes, r.Line.From.Route); ref != nil && ref != r {
			align(ref, depth+1) // la référence d'abord : le relais dépend de ses propres points
		}
		_, _, _, p, ok := Junction(routes, r)
		if ok && len(r.Line.Points) > 0 && r.Line.Points[0] != p {
			r.Line.Points[0] = p
			n++
		}
	}
	for _, r := range routes {
		align(r, 0)
	}
	return n
}
