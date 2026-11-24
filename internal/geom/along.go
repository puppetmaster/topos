package geom

// PointAlong renvoie le point situé à la fraction frac (0..1) de la longueur
// d'un tracé lissé. Les longueurs sont mesurées dans l'espace réel de la photo
// (x multiplié par aspect = largeur/hauteur), pour que « le milieu » soit le
// milieu visuel, quel que soit le format de l'image.
func PointAlong(segs []Bezier, frac, aspect float64) Point {
	if len(segs) == 0 {
		return Point{}
	}
	if aspect <= 0 {
		aspect = 1
	}
	const steps = 32 // échantillons par segment : largement assez pour un libellé
	pts := make([]Point, 0, len(segs)*steps+1)
	pts = append(pts, segs[0].P0)
	for _, s := range segs {
		for i := 1; i <= steps; i++ {
			pts = append(pts, s.At(float64(i)/steps))
		}
	}
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + dist(pts[i-1].scaleX(aspect), pts[i].scaleX(aspect))
	}
	total := cum[len(cum)-1]
	if total == 0 {
		return pts[0]
	}
	target := Clamp01(frac) * total
	for i := 1; i < len(pts); i++ {
		if cum[i] >= target {
			seg := cum[i] - cum[i-1]
			if seg == 0 {
				return pts[i]
			}
			t := (target - cum[i-1]) / seg
			return pts[i-1].add(pts[i].sub(pts[i-1]).mul(t))
		}
	}
	return pts[len(pts)-1]
}
