package model

import (
	"errors"
	"fmt"
)

// From : départ commun d'une voie avec une autre. Le tracé propre de la voie
// (Line.Points) commence au relais Belay (k ≥ 1 : k-ième relais intermédiaire,
// dans l'ordre du tracé) de la voie de référence Route (son numéro, dans le même
// secteur) ; son premier point coïncide avec ce relais. Le chemin effectif de la
// voie est celui de la référence du pied à ce relais, puis son tracé propre.
type From struct {
	Route string `yaml:"route" json:"route"`
	Belay int    `yaml:"belay" json:"belay"`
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
var ErrFrom = errors.New("départ commun invalide")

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
		return nil, fmt.Errorf("%w : chaîne circulaire ou trop longue (voie %s)", ErrFrom, r.Num)
	}
	seen[r] = true
	defer delete(seen, r)
	ref := RouteByNum(routes, l.From.Route)
	switch {
	case ref == nil || ref == r:
		return nil, fmt.Errorf("%w : la voie %q n'existe pas", ErrFrom, l.From.Route)
	case ref.Line == nil || len(ref.Line.Points) < 2:
		return nil, fmt.Errorf("%w : la voie %q n'a pas de tracé", ErrFrom, ref.Num)
	case ref.Line.Photo != l.Photo:
		return nil, fmt.Errorf("%w : la voie %q est sur une autre photo", ErrFrom, ref.Num)
	}
	re, err := effLine(routes, ref, depth+1, seen)
	if err != nil {
		return nil, err
	}
	ends := re.PitchEnds()
	k := l.From.Belay
	if k < 1 || k > len(ends)-1 {
		return nil, fmt.Errorf("%w : la voie %q n'a pas de relais %d (%d relais intermédiaire(s))", ErrFrom, ref.Num, k, len(ends)-1)
	}
	idx := ends[k-1]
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

// FromRef renvoie la voie de référence de r et le numéro k de son relais de
// départ, si le départ commun de r est utilisable (ok faux sinon, ou sans
// départ commun).
func FromRef(routes []*Route, r *Route) (ref *Route, k int, ok bool) {
	if r.Line == nil || r.Line.From == nil {
		return nil, 0, false
	}
	if _, err := EffectiveLine(routes, r); err != nil {
		return nil, 0, false
	}
	return RouteByNum(routes, r.Line.From.Route), r.Line.From.Belay, true
}

// FromBelayPoint renvoie la position du relais k de la voie de référence ref
// (relais intermédiaire k du tracé effectif de ref).
func FromBelayPoint(routes []*Route, ref *Route, k int) ([2]float64, bool) {
	re, err := EffectiveLine(routes, ref)
	if err != nil || re == nil {
		return [2]float64{}, false
	}
	ends := re.PitchEnds()
	if k < 1 || k > len(ends)-1 {
		return [2]float64{}, false
	}
	return re.Points[ends[k-1]], true
}

// AlignFrom ramène le premier point du tracé propre de chaque voie à départ
// commun sur le relais de sa référence (au chargement et à l'enregistrement : un
// tracé légèrement décalé est recollé). Les voies dont le départ commun est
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
		ref, k, ok := FromRef(routes, r)
		if !ok || len(r.Line.Points) == 0 {
			return
		}
		p, ok := FromBelayPoint(routes, ref, k)
		if ok && r.Line.Points[0] != p {
			r.Line.Points[0] = p
			n++
		}
	}
	for _, r := range routes {
		align(r, 0)
	}
	return n
}

// ExpectedPitches renvoie le nombre de longueurs que doit décrire r : celui des
// relais de son tracé effectif, sommet compris (0 : pas de tracé utilisable).
func ExpectedPitches(routes []*Route, r *Route) int {
	l, err := EffectiveLine(routes, r)
	if err != nil || l == nil {
		return 0
	}
	return len(l.PitchEnds())
}
