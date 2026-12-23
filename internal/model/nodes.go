package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
	"strings"
)

// Tolérances de l'alignement des poignées (avertissements seulement) : l'écriture
// à 4 décimales et le glisser à la souris ne donnent jamais un alignement exact.
const (
	nodeAlignSin   = 0.05 // sinus de l'écart angulaire toléré (≈ 3°)
	nodeAlignSlack = 3e-4 // écart perpendiculaire toléré, en fraction de la largeur de la photo
	nodeLenRel     = 0.02 // écart relatif toléré entre les longueurs d'un nœud symmetric
	nodeLenSlack   = 3e-4 // écart absolu toléré, idem
)

// NodeIssue est un problème d'un nœud ; Warning : simple avertissement.
type NodeIssue struct {
	Warning bool
	Msg     string // en français
	Err     error  // le message traduisible (i18n.Localize)
}

// CheckNodes valide les nœuds d'un tracé de npoints points : indice hors des
// points ou en double, type inconnu, poignée obligatoire manquante, valeurs non
// finies ou hors de [-1,1] (erreurs) ; alignement des poignées (smooth,
// symmetric) et égalité des longueurs (symmetric) en avertissements.
//
// aspect = largeur/hauteur de la photo : l'alignement et les longueurs se
// mesurent en pixels, pas en coordonnées normalisées. aspect <= 0 (inconnu :
// dimensions de la photo indisponibles) : ces deux contrôles sont omis.
func CheckNodes(nodes []Node, npoints int, aspect float64) []NodeIssue {
	var out []NodeIssue
	nodeIssue := func(warn bool, f string, a ...any) {
		e := i18n.Errorf(f, a...)
		out = append(out, NodeIssue{Warning: warn, Msg: e.Error(), Err: e})
	}
	nodeErrf := func(f string, a ...any) { nodeIssue(false, f, a...) }
	nodeWarnf := func(f string, a ...any) { nodeIssue(true, f, a...) }
	seen := map[int]bool{}
	for _, nd := range nodes {
		if nd.At < 0 || nd.At >= npoints {
			nodeErrf("nœud %d hors des points", nd.At)
			continue
		}
		if seen[nd.At] {
			nodeErrf("nœud %d en double", nd.At)
			continue
		}
		seen[nd.At] = true
		if !ValidNodeType(nd.Type) {
			nodeErrf("nœud %d : type %q inconnu (%s)", nd.At, nd.Type, strings.Join(NodeTypes(), "|"))
			continue
		}
		valid := true
		for _, h := range []struct {
			name string
			v    *[2]float64
		}{{"in", nd.In}, {"out", nd.Out}} {
			if h.v == nil {
				continue
			}
			for _, c := range h.v {
				if !finite(c) || math.Abs(c) > 1 {
					nodeErrf("nœud %d : %s %v : valeurs finies dans [-1, 1] attendues", nd.At, h.name, *h.v)
					valid = false
					break
				}
			}
		}
		if nd.Type != NodeCorner {
			last := npoints - 1
			if nd.At != 0 && nd.At != last && (nd.In == nil || nd.Out == nil) {
				nodeErrf("nœud %d (%s) : « in » et « out » sont obligatoires", nd.At, nd.Type)
				valid = false
			}
			if nd.At == 0 && nd.Out == nil {
				nodeErrf("nœud %d (%s, premier point) : « out » est obligatoire", nd.At, nd.Type)
				valid = false
			}
			if nd.At == last && nd.At != 0 && nd.In == nil {
				nodeErrf("nœud %d (%s, dernier point) : « in » est obligatoire", nd.At, nd.Type)
				valid = false
			}
		}
		if !valid || nd.Type == NodeCorner || aspect <= 0 || nd.In == nil || nd.Out == nil || nd.At == 0 || nd.At == npoints-1 {
			continue
		}
		// espace pixels, rapporté à la largeur (x * aspect, y)
		a := [2]float64{nd.In[0] * aspect, nd.In[1]}
		b := [2]float64{nd.Out[0] * aspect, nd.Out[1]}
		la, lb := math.Hypot(a[0], a[1]), math.Hypot(b[0], b[1])
		if la > 0 && lb > 0 {
			cross := a[0]*b[1] - a[1]*b[0]
			dot := a[0]*b[0] + a[1]*b[1]
			perp := math.Abs(cross) / math.Max(la, lb)
			if dot > 0 || (math.Abs(cross)/(la*lb) > nodeAlignSin && perp > nodeAlignSlack) {
				nodeWarnf("nœud %d (%s) : poignées non alignées et opposées", nd.At, nd.Type)
			}
		}
		if nd.Type == NodeSymmetric && math.Abs(la-lb) > nodeLenSlack && math.Abs(la-lb) > nodeLenRel*math.Max(la, lb) {
			nodeWarnf("nœud %d (symmetric) : poignées de longueurs différentes", nd.At)
		}
	}
	return out
}
