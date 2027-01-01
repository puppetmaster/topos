package model

import (
	"math"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/i18n"
)

// FormatAccess : premier format qui connaît `trail:` (site.yaml) et `foot:` (secteurs).
const FormatAccess = 9

// Bornes d'un sentier : l'éditeur allège la trace importée (GeoMath.simplify).
const (
	MinTrailPoints = 2
	MaxTrailPoints = 500
)

// Trail : sentier d'approche, du parking au pied de la falaise : points [lat, lon] en WGS 84.
type Trail [][2]float64

// Validate : nombre de points et coordonnées. Un sentier vide est valide (pas de sentier).
func (tr Trail) Validate() error {
	if len(tr) == 0 {
		return nil
	}
	if len(tr) < MinTrailPoints || len(tr) > MaxTrailPoints {
		return i18n.Errorf("sentier : %d points, de %d à %d", len(tr), MinTrailPoints, MaxTrailPoints)
	}
	for _, p := range tr {
		if err := CheckLocation(p[0], p[1]); err != nil {
			return i18n.Errorf("sentier : %w", err)
		}
	}
	return nil
}

// Length : longueur du sentier en mètres (à plat).
func (tr Trail) Length() float64 {
	const radius, rad = 6371008.8, math.Pi / 180
	sum := 0.0
	for i := 1; i < len(tr); i++ {
		a, b := tr[i-1], tr[i]
		s, t := math.Sin((b[0]-a[0])*rad/2), math.Sin((b[1]-a[1])*rad/2)
		sum += 2 * radius * math.Asin(math.Min(1, math.Sqrt(s*s+math.Cos(a[0]*rad)*math.Cos(b[0]*rad)*t*t)))
	}
	return sum
}

// setTrail écrit `trail:` (liste compacte de points, 5 décimales : environ 1 m) ; vide : clé retirée.
func setTrail(root *yaml.Node, tr Trail) {
	if len(tr) == 0 {
		mapDel(root, "trail")
		return
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, p := range tr {
		pt := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, v := range p {
			pt.Content = append(pt.Content, scalarNode(strconv.FormatFloat(v, 'f', 5, 64), "!!float"))
		}
		seq.Content = append(seq.Content, pt)
	}
	mapSet(root, "trail", seq, siteKeyOrder)
}

// FormatNeeded : format qu'exigent les clés propres au site (1 s'il n'utilise aucune nouveauté) ; ses secteurs ont le leur.
func (st *Site) FormatNeeded() int {
	if st.Poster != nil {
		return FormatPoster
	}
	if len(st.Trail) > 0 {
		return FormatAccess
	}
	if st.Panorama != nil {
		return AnnotFormat(st.Panorama.Annotations)
	}
	return 1
}
