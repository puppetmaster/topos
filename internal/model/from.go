package model

import (
	"errors"
	"slices"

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

// ErrJoin décrit une arrivée commune inutilisable.
var ErrJoin = i18n.New("arrivée commune invalide")

// EffectiveLine renvoie le tracé complet de r parmi routes : celui de la
// référence du pied au relais de départ, puis le tracé propre de r (le premier
// point propre remplace le relais), puis, avec une arrivée commune (Join), la
// suite du tracé de la référence après le point de jonction (le dernier point
// propre le remplace). Sans départ ni arrivée commune, c'est r.Line elle-même.
// Les relais du résultat sont ceux de la référence jusqu'au relais commun inclus
// (types compris), puis les relais propres décalés, puis ceux de la référence
// d'arrivée à partir de la jonction ; Top est celui de r, ou celui de la
// référence d'arrivée. Erreur (enveloppe ErrFrom ou ErrJoin) : référence absente
// ou sur une autre photo, relais ou point inexistant, chaîne circulaire ou trop
// longue. Nodes n'est pas repris.
func EffectiveLine(routes []*Route, r *Route) (*Line, error) {
	l, _, err := effLine(routes, r, 0, map[*Route]bool{})
	return l, err
}

// effLine renvoie aussi off, l'indice du premier point propre de r dans le tracé effectif.
func effLine(routes []*Route, r *Route, depth int, seen map[*Route]bool) (*Line, int, error) {
	l := r.Line
	if l == nil || (l.From == nil && l.Join == nil) {
		return l, 0, nil
	}
	if seen[r] || depth > MaxFromDepth {
		return nil, 0, i18n.Errorf("%w : chaîne circulaire ou trop longue (voie %s)", ErrFrom, r.Num)
	}
	seen[r] = true
	defer delete(seen, r)
	out := &Line{Photo: l.Photo, Top: l.Top, Points: slices.Clone(l.Points), Belays: slices.Clone(l.Belays)}
	off := 0
	if l.From != nil {
		_, re, idx, err := refJunction(routes, r, l.From, ErrFrom, depth, seen)
		if err != nil {
			return nil, 0, err
		}
		out.Points = append(slices.Clone(re.Points[:idx]), l.Points...)
		out.Belays = nil
		for _, b := range re.Belays {
			if b.At <= idx {
				out.Belays = append(out.Belays, b)
			}
		}
		for _, b := range l.Belays {
			out.Belays = append(out.Belays, Belay{At: b.At + idx, Type: b.Type})
		}
		off = idx
	}
	if l.Join != nil {
		_, re, idx, err := refJunction(routes, r, l.Join, ErrJoin, depth, seen)
		if err != nil {
			return nil, 0, err
		}
		last := len(out.Points) - 1
		out.Points = append(out.Points, re.Points[idx+1:]...)
		for _, b := range re.Belays {
			if b.At >= idx && b.At < len(re.Points)-1 && b.At-idx+last > 0 {
				out.Belays = append(out.Belays, Belay{At: b.At - idx + last, Type: b.Type})
			}
		}
		out.Top = re.Top
	}
	return out, off, nil
}

// refJunction vérifie la référence de f (départ ou arrivée commune de r, erreur enveloppant
// kind) et renvoie son tracé effectif re et l'indice idx, dans re, de l'endroit désigné.
func refJunction(routes []*Route, r *Route, f *From, kind error, depth int, seen map[*Route]bool) (*Route, *Line, int, error) {
	ref := RouteByNum(routes, f.Route)
	switch {
	case ref == r:
		if errors.Is(kind, ErrJoin) {
			return nil, nil, 0, i18n.Errorf("%w : la voie %q se rejoint elle-même", kind, f.Route)
		}
		return nil, nil, 0, i18n.Errorf("%w : la voie %q part d'elle-même", kind, f.Route)
	case ref == nil:
		return nil, nil, 0, i18n.Errorf("%w : la voie %q n'existe pas", kind, f.Route)
	case ref.Line == nil || len(ref.Line.Points) < 2:
		return nil, nil, 0, i18n.Errorf("%w : la voie %q n'a pas de tracé", kind, ref.Num)
	case ref.Line.Photo != r.Line.Photo:
		return nil, nil, 0, i18n.Errorf("%w : la voie %q est sur une autre photo", kind, ref.Num)
	}
	re, roff, err := effLine(routes, ref, depth+1, seen)
	if err != nil {
		return nil, nil, 0, err
	}
	idx, _, err := junction(re, roff, ref, f, kind)
	if err != nil {
		return nil, nil, 0, err
	}
	return ref, re, idx, nil
}

// junction renvoie l'indice idx, dans le tracé effectif re de la référence ref
// (dont le premier point propre est à l'indice off), de l'endroit désigné par f,
// et le nombre k de relais intermédiaires de re jusque-là inclus : pour un départ
// commun, les longueurs que la voie partage avec sa référence.
func junction(re *Line, off int, ref *Route, f *From, kind error) (idx, k int, err error) {
	ends := re.PitchEnds()
	switch {
	case f.Belay != 0 && f.Point != 0:
		return 0, 0, i18n.Errorf("%w : belay ou point, pas les deux", kind)
	case f.Point != 0:
		own := len(ref.Line.Points)
		if f.Point < 1 || f.Point > own-1 {
			return 0, 0, i18n.Errorf("%w : la voie %q n'a pas de point %d (points 1 à %d)", kind, ref.Num, f.Point, own-1)
		}
		idx = off + f.Point
		for _, e := range ends[:len(ends)-1] {
			if e <= idx {
				k++
			}
		}
		return idx, k, nil
	}
	k = f.Belay
	if k < 1 || k > len(ends)-1 {
		return 0, 0, i18n.Errorf("%w : la voie %q n'a pas de relais %d (%d relais intermédiaire(s))", kind, ref.Num, k, len(ends)-1)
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
	ref, re, idx, err := refJunction(routes, r, r.Line.From, ErrFrom, 0, map[*Route]bool{r: true})
	if err != nil {
		return nil, 0, 0, pos, false
	}
	for _, e := range re.PitchEnds() {
		if e <= idx && e < len(re.Points)-1 {
			k++
		}
	}
	return ref, idx, k, re.Points[idx], true // k : relais intermédiaires de re jusqu'à idx inclus
}

// JoinAt décrit l'arrivée commune utilisable de r : sa voie de référence ref,
// l'indice idx du point de jonction dans le tracé effectif de ref et sa position
// pos. ok faux sans arrivée commune ou si elle est inutilisable.
func JoinAt(routes []*Route, r *Route) (ref *Route, idx int, pos [2]float64, ok bool) {
	if r.Line == nil || r.Line.Join == nil {
		return nil, 0, pos, false
	}
	ref, re, idx, err := refJunction(routes, r, r.Line.Join, ErrJoin, 0, map[*Route]bool{r: true})
	if err != nil {
		return nil, 0, pos, false
	}
	return ref, idx, re.Points[idx], true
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
// chargement et à l'enregistrement : un tracé légèrement décalé est recollé), et
// le dernier point de chaque voie à arrivée commune sur son point de jonction.
// Les voies dont le départ ou l'arrivée commune est inutilisable ne sont pas
// touchées (Check les signale). Renvoie le nombre de points déplacés.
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
	// arrivées communes : le dernier point propre recollé sur le point de jonction (la
	// référence d'abord, son propre dernier point pouvant bouger)
	joined := map[*Route]bool{}
	var join func(r *Route, depth int)
	join = func(r *Route, depth int) {
		if joined[r] || depth > MaxFromDepth || r.Line == nil || r.Line.Join == nil {
			return
		}
		joined[r] = true
		if ref := RouteByNum(routes, r.Line.Join.Route); ref != nil && ref != r {
			join(ref, depth+1)
		}
		if _, _, p, ok := JoinAt(routes, r); ok && len(r.Line.Points) > 1 && r.Line.Points[len(r.Line.Points)-1] != p {
			r.Line.Points[len(r.Line.Points)-1] = p
			n++
		}
	}
	for _, r := range routes {
		join(r, 0)
	}
	return n
}
