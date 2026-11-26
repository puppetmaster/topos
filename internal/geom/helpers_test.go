package geom

import "math"

// Aide utilisée par les seuls tests (déplacée hors du code de production).
func segDist(p, a, b Point) float64 { return math.Sqrt(segDist2(p, a, b)) }
