package geom

import (
	"math"
	"testing"
)

func lineSegs(pts []Point, aspect float64) []Bezier { return SmoothAspect(pts, aspect) }

func TestOffsetAlongStraight(t *testing.T) {
	const aspect = 0.75 // photo en portrait
	// ligne verticale du pied (bas) vers le haut, au milieu de la photo
	segs := lineSegs([]Point{{0.5, 0.9}, {0.5, 0.1}}, aspect)
	const off, tl = 0.03, 0.2
	path := OffsetAlong(segs, aspect, 0.5, off, tl)
	if len(path) < 3 {
		t.Fatalf("trop peu de points : %d", len(path))
	}
	// "gauche" en montant = x plus petit ; l'écart est constant (en largeur)
	for _, p := range path {
		if math.Abs(p.X-(0.5-off)) > 1e-6 {
			t.Fatalf("x = %v, attendu %v", p.X, 0.5-off)
		}
	}
	// longueur du tronçon = tl (en fraction de largeur : y/aspect)
	var l float64
	for i := 1; i < len(path); i++ {
		l += math.Hypot(path[i].X-path[i-1].X, (path[i].Y-path[i-1].Y)/aspect)
	}
	if math.Abs(l-tl) > 1e-6 {
		t.Errorf("longueur = %v, attendu %v", l, tl)
	}
	// le sens est celui du tracé (vers le haut) et centré au milieu
	if path[0].Y <= path[len(path)-1].Y {
		t.Error("le tronçon doit monter (Y décroissant)")
	}
	if mid := (path[0].Y + path[len(path)-1].Y) / 2; math.Abs(mid-0.5) > 1e-6 {
		t.Errorf("centre = %v, attendu 0.5", mid)
	}
	// à droite : x plus grand
	for _, p := range OffsetAlong(segs, aspect, 0.5, -off, tl) {
		if math.Abs(p.X-(0.5+off)) > 1e-6 {
			t.Fatalf("droite : x = %v", p.X)
		}
	}
}

func TestOffsetAlongPerpendicularDiagonal(t *testing.T) {
	const aspect = 1.5
	segs := lineSegs([]Point{{0.2, 0.8}, {0.7, 0.2}}, aspect)
	base := OffsetAlong(segs, aspect, 0.5, 0, 0.3)
	off := OffsetAlong(segs, aspect, 0.5, 0.04, 0.3)
	if len(base) != len(off) {
		t.Fatal("longueurs différentes")
	}
	// direction de la ligne dans l'espace réel
	dx, dy := 0.5, -0.6/aspect
	l := math.Hypot(dx, dy)
	for i := range base {
		ex, ey := off[i].X-base[i].X, (off[i].Y-base[i].Y)/aspect
		if d := math.Hypot(ex, ey); math.Abs(d-0.04) > 1e-6 {
			t.Fatalf("écart = %v", d)
		}
		if dot := (ex*dx + ey*dy) / l; math.Abs(dot) > 1e-6 {
			t.Fatalf("pas perpendiculaire : %v", dot)
		}
		// à gauche de la marche (vers le haut-droite) : composante x négative
		if ex >= 0 {
			t.Fatalf("pas à gauche : %v", ex)
		}
	}
}

func TestOffsetAlongClampedAndEmpty(t *testing.T) {
	segs := lineSegs([]Point{{0.5, 0.9}, {0.5, 0.7}}, 1)
	p := OffsetAlong(segs, 1, 0.5, 0, 1) // texte beaucoup plus long que le tracé
	if len(p) == 0 || math.Abs(p[0].Y-0.9) > 1e-9 || math.Abs(p[len(p)-1].Y-0.7) > 1e-9 {
		t.Errorf("tronçon non borné au tracé : %v", p)
	}
	if OffsetAlong(nil, 1, 0.5, 0, 0.1) != nil || OffsetAlong(segs, 1, 0.5, 0, 0) != nil {
		t.Error("attendu nil")
	}
}
