package render

import (
	"math"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
)

func TestLayoutNameAlong(t *testing.T) {
	in := []LineInput{{
		Points:   [][2]float64{{0.5, 0.9}, {0.5, 0.1}},
		NameText: "La TD-", NameAt: 0.6, NameSide: "left",
	}, {
		Points: [][2]float64{{0.2, 0.9}, {0.2, 0.1}}, // sans nom
	}}
	g := Layout(in, 1, Scales{})
	if g[1].NameText != "" || g[1].NamePath != nil {
		t.Error("voie sans nom : pas de chemin attendu")
	}
	n := g[0]
	if n.NameText != "La TD-" || len(n.NamePath) < 2 || n.NameScale != 1 {
		t.Fatalf("nom : %+v", n)
	}
	// à gauche de la ligne verticale, lu de bas en haut
	for _, p := range n.NamePath {
		if !(p.X < 0.5) {
			t.Fatalf("pas à gauche du tracé : %v", p)
		}
	}
	if n.NamePath[0].Y <= n.NamePath[len(n.NamePath)-1].Y {
		t.Error("le texte doit se lire de bas en haut")
	}
	// à droite : la ligne de base est plus loin du trait (les lettres s'élèvent vers lui)
	in[0].NameSide = "right"
	r := Layout(in, 1, Scales{})[0]
	if !(r.NamePath[0].X > 0.5) {
		t.Errorf("côté droit : %v", r.NamePath[0])
	}
	in[0].NameSide = "on"
	o := Layout(in, 1, Scales{})[0]
	if math.Abs(o.NamePath[0].X-0.5) > 0.02 {
		t.Errorf("sur le trait : %v", o.NamePath[0])
	}
}

func TestLayoutNameShrinks(t *testing.T) {
	g := Layout([]LineInput{{
		Points:   [][2]float64{{0.5, 0.6}, {0.5, 0.4}}, // 0,2 de long
		NameText: "Un nom de voie beaucoup trop long pour ce tracé",
	}}, 1, Scales{})[0]
	if g.NameScale >= 1 || g.NameScale < nameMinScale {
		t.Errorf("échelle = %v", g.NameScale)
	}
}

func TestLayoutNameFlippedWhenUpsideDown(t *testing.T) {
	// tracé qui part vers la gauche : le texte serait à l'envers, on le retourne
	g := Layout([]LineInput{{
		Points:   [][2]float64{{0.9, 0.5}, {0.1, 0.5}},
		NameText: "Trav",
	}}, 1, Scales{})[0]
	p := g.NamePath
	if p[0].X >= p[len(p)-1].X {
		t.Errorf("texte à l'envers : %v -> %v", p[0], p[len(p)-1])
	}
	// « à gauche » du tracé (sens pied->haut) = en bas quand on va vers la gauche
	if !(p[0].Y > 0.5) {
		t.Errorf("côté gauche attendu sous la ligne (y>0.5) : %v", p[0])
	}
}

func TestNameIsObstacleForGrades(t *testing.T) {
	// sans nom, la cotation reste au milieu ; avec un nom centré à côté, elle se déplace
	mk := func(name string) LineGeom {
		return Layout([]LineInput{{
			Points: [][2]float64{{0.5, 0.9}, {0.5, 0.1}}, Grade: "6a",
			NameText: name, NameAt: 0.5, NameSide: "left",
		}}, 1, Scales{})[0]
	}
	free := mk("")
	if math.Abs(free.GradePos.Y-0.5) > 1e-3 {
		t.Fatalf("cotation libre déplacée : %v", free.GradePos)
	}
	named := mk("Le nom")
	if math.Abs(named.GradePos.Y-0.5) < 0.01 {
		t.Errorf("la cotation devrait éviter le nom : %v", named.GradePos)
	}
}

// Un trait qui monte en penchant à gauche (comme « La TD- ») se lit vers le
// haut, à la manière du dos d'un livre ; seul un tronçon franchement orienté
// vers la gauche ou vers le bas est retourné.
func TestNameFlipThreshold(t *testing.T) {
	cases := []struct {
		ang  float64
		flip bool
	}{
		{-90, false},  // vertical vers le haut
		{-110, false}, // monte en penchant à gauche de 20°
		{-170, false}, // monte à peine, vers la gauche : toujours vers le haut
		{-60, false},  // monte vers la droite
		{0, false},    // horizontal vers la droite
		{180, false},  // horizontal vers la gauche : rien ne monte ni ne descend
		{90, true},    // descend
		{120, true},   // descend vers la gauche
		{30, true},    // descend vers la droite
	}
	for _, c := range cases {
		if got := nameFlip(c.ang); got != c.flip {
			t.Errorf("nameFlip(%v) = %v, want %v", c.ang, got, c.flip)
		}
	}
}

func nameLen(p []geom.Point) float64 {
	var l float64
	for i := 1; i < len(p); i++ {
		l += math.Hypot(p[i].X-p[i-1].X, p[i].Y-p[i-1].Y)
	}
	return l
}

func TestLayoutNameSizeScalesPathAndGap(t *testing.T) {
	mk := func(sc Scales, size float64) LineGeom {
		return Layout([]LineInput{{
			Points:   [][2]float64{{0.5, 0.95}, {0.5, 0.05}},
			NameText: "Le nom", NameAt: 0.5, NameSide: "left", NameSize: size,
		}}, 1, sc)[0]
	}
	base := mk(Scales{}, 0)
	big := mk(Scales{}, 2)
	if r := nameLen(big.NamePath) / nameLen(base.NamePath); math.Abs(r-2) > 0.05 {
		t.Errorf("longueur du chemin x%v, attendu x2", r)
	}
	if big.NameScale != 2 || big.NameFactor != 2 || base.NameScale != 1 {
		t.Errorf("échelles : %v/%v %v", big.NameScale, big.NameFactor, base.NameScale)
	}
	// écart au trait proportionnel à la taille : le nom « touche » toujours le tracé
	if r := (0.5 - big.NamePath[0].X) / (0.5 - base.NamePath[0].X); math.Abs(r-2) > 0.02 {
		t.Errorf("écart x%v, attendu x2", r)
	}
	// photo × voie se multiplient
	if g := mk(Scales{Name: 1.5}, 2); math.Abs(g.NameFactor-3) > 1e-9 {
		t.Errorf("facteur = %v", g.NameFactor)
	}
}

func TestLayoutNameBigShrinksToFit(t *testing.T) {
	g := Layout([]LineInput{{
		Points:   [][2]float64{{0.5, 0.6}, {0.5, 0.4}},
		NameText: "Un nom assez long", NameSize: 3,
	}}, 1, Scales{})[0]
	if g.NameScale >= 3 || g.NameScale/g.NameFactor < nameMinScale {
		t.Errorf("échelle = %v (facteur %v)", g.NameScale, g.NameFactor)
	}
}

// pas de repli : aucun segment ne repart en arrière par rapport au précédent
func nameFolded(path []geom.Point, aspect float64) bool {
	for i := 2; i < len(path); i++ {
		ax, ay := path[i-1].X-path[i-2].X, (path[i-1].Y-path[i-2].Y)/aspect
		bx, by := path[i].X-path[i-1].X, (path[i].Y-path[i-1].Y)/aspect
		if ax*bx+ay*by < 0 {
			return true
		}
	}
	return false
}

func nameLenA(path []geom.Point, aspect float64) float64 {
	var l float64
	for i := 1; i < len(path); i++ {
		l += math.Hypot(path[i].X-path[i-1].X, (path[i].Y-path[i-1].Y)/aspect)
	}
	return l
}

func TestLayoutNameTightBendAndHairpin(t *testing.T) {
	for name, pts := range map[string][][2]float64{
		"coude serré": {{0.3, 0.9}, {0.3, 0.55}, {0.33, 0.5}, {0.7, 0.48}},
		"demi-tour":   {{0.4, 0.9}, {0.4, 0.3}, {0.43, 0.3}, {0.43, 0.9}},
	} {
		for _, side := range []string{"left", "right", "on"} {
			g := Layout([]LineInput{{Points: pts, NameText: "Génération Edlinger", NameAt: 0.5, NameSide: side}}, 1.5, Scales{})[0]
			if len(g.NamePath) < 2 || nameFolded(g.NamePath, 1.5) {
				t.Errorf("%s/%s : chemin du nom replié (%d points)", name, side, len(g.NamePath))
			}
			if l, want := nameLenA(g.NamePath, 1.5), 19*nameCharWidth*g.NameScale; l < want {
				t.Errorf("%s/%s : chemin plus court que le texte : %.4f < %.4f", name, side, l, want)
			}
		}
	}
}

// un tracé droit n'est pas modifié par le nettoyage : même chemin que la parallèle brute
func TestLayoutNameStraightUnchanged(t *testing.T) {
	pts := [][2]float64{{0.5, 0.9}, {0.52, 0.1}}
	g := Layout([]LineInput{{Points: pts, NameText: "La TD-", NameAt: 0.6, NameSide: "left"}}, 1.3, Scales{})[0]
	segs := g.Segs
	pathLen := math.Min(6*nameCharWidth*1.25, geom.Length(segs, 1.3))
	raw := geom.OffsetAlong(segs, 1.3, 0.6, nameGap, pathLen)
	if len(raw) != len(g.NamePath) {
		t.Fatalf("%d points au lieu de %d", len(g.NamePath), len(raw))
	}
	for i := range raw { // sens inversé ? non : le tracé monte, pas de retournement
		if raw[i] != g.NamePath[i] {
			t.Fatalf("point %d : %v != %v", i, g.NamePath[i], raw[i])
		}
	}
}
