package render

import (
	"fmt"
	"math"
	"math/rand"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
)

// badgeCase construit les entrées de placeBadges : pieds (x, y), indices imposés.
func badgeCase(feet [][2]float64, fixed map[int]bool) ([]LineView, []bool) {
	lines := make([]LineView, len(feet))
	fx := make([]bool, len(feet))
	for i, f := range feet {
		lines[i].Label = geom.Point{X: f[0], Y: f[1]}
		fx[i] = fixed[i]
	}
	return lines, fx
}

func noBadgeOverlap(t *testing.T, lines []LineView, nums []string, aspect, scale float64) {
	t.Helper()
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			a, b := badgeBoxNum(lines[i].Label, nums[i], aspect, scale), badgeBoxNum(lines[j].Label, nums[j], aspect, scale)
			if a.overlap(b) > 0 {
				t.Errorf("pastilles %s et %s se chevauchent : %v / %v", nums[i], nums[j], lines[i].Label, lines[j].Label)
			}
		}
	}
}

func inPhoto(t *testing.T, lines []LineView, nums []string, aspect, scale float64) {
	t.Helper()
	for i := range lines {
		b := badgeBoxNum(lines[i].Label, nums[i], aspect, scale)
		if b.x0 < -1e-9 || b.x1 > 1+1e-9 || b.y0 < -1e-9 || b.y1 > 1+1e-9 {
			t.Errorf("pastille %s hors de la photo : %+v", nums[i], b)
		}
	}
}

func TestBadgesSpacedUnchanged(t *testing.T) {
	feet := [][2]float64{{0.1, 0.8}, {0.3, 0.82}, {0.5, 0.8}, {0.7, 0.85}}
	nums := []string{"1", "2", "3", "4"}
	lines, fx := badgeCase(feet, nil)
	lead := placeBadges(lines, nums, fx, 1.5, 1)
	for i, f := range feet {
		if lines[i].Label.X != f[0] || lines[i].Label.Y != f[1] || lead[i] {
			t.Errorf("pastille %d déplacée sans raison : %v leader=%v", i, lines[i].Label, lead[i])
		}
		if lines[i].Foot != lines[i].Label {
			t.Errorf("pied %d incohérent", i)
		}
	}
}

// Pieds serrés du type « Droit d'hauteur » (Châtelet) : 22bis/23 puis 24/25bis.
func TestBadgesTightFeetWideNumbers(t *testing.T) {
	feet := [][2]float64{{0.402, 0.93}, {0.411, 0.93}, {0.425, 0.93}, {0.43, 0.925}}
	nums := []string{"22bis", "23", "24", "25bis"}
	aspect := 1.5
	lines, fx := badgeCase(feet, nil)
	lead := placeBadges(lines, nums, fx, aspect, 1)
	noBadgeOverlap(t, lines, nums, aspect, 1)
	inPhoto(t, lines, nums, aspect, 1)
	for i := range lines {
		if d := math.Hypot(lines[i].Label.X-feet[i][0], (lines[i].Label.Y-feet[i][1])/aspect); d > 4*badgeSize {
			t.Errorf("pastille %s trop loin de son pied : %.3f", nums[i], d)
		}
	}
	any := false
	for _, l := range lead {
		any = any || l
	}
	if !any {
		t.Error("des pastilles très écartées de leur pied devraient avoir un trait de rappel")
	}
}

func TestBadgesSameFootStacksDown(t *testing.T) {
	// pieds confondus (15, 16, 16bis) : la première reste, les autres descendent en colonne
	feet := [][2]float64{{0.5, 0.8}, {0.5, 0.8}, {0.5, 0.8}}
	nums := []string{"15", "16", "16bis"}
	lines, fx := badgeCase(feet, nil)
	lead := placeBadges(lines, nums, fx, 1.3, 1)
	noBadgeOverlap(t, lines, nums, 1.3, 1)
	if lines[0].Label.X != 0.5 || lines[0].Label.Y != 0.8 || lead[0] {
		t.Errorf("la première pastille doit rester sur son pied : %v", lines[0].Label)
	}
	if !(lines[1].Label.Y > lines[0].Label.Y && lines[2].Label.Y > lines[1].Label.Y) {
		t.Errorf("les pastilles doivent descendre en colonne : %v", lines)
	}
}

func TestBadgesStaggeredFeetSpreadSideways(t *testing.T) {
	// pieds décalés de moins d'une pastille : léger écart horizontal, pas d'empilement
	feet := [][2]float64{{0.50, 0.8}, {0.52, 0.8}}
	lines, fx := badgeCase(feet, nil)
	placeBadges(lines, []string{"20", "21"}, fx, 1.3, 1)
	if lines[1].Label.Y != 0.8 || lines[1].Label.X <= 0.52 {
		t.Errorf("la seconde doit s'écarter à droite : %v", lines[1].Label)
	}
}

func TestBadgesManualLabelNeverMoves(t *testing.T) {
	feet := [][2]float64{{0.5, 0.9}, {0.505, 0.9}, {0.51, 0.9}}
	nums := []string{"3", "3'", "4"}
	lines, fx := badgeCase(feet, map[int]bool{1: true})
	placeBadges(lines, nums, fx, 1.2, 1)
	if lines[1].Label.X != 0.505 || lines[1].Label.Y != 0.9 {
		t.Fatalf("pastille imposée déplacée : %v", lines[1].Label)
	}
	noBadgeOverlap(t, lines, nums, 1.2, 1)
}

func TestBadgesTwoManualOverlapStay(t *testing.T) {
	// deux positions imposées qui se recouvrent : l'utilisateur l'a voulu, rien ne bouge
	lines, fx := badgeCase([][2]float64{{0.5, 0.5}, {0.505, 0.5}}, map[int]bool{0: true, 1: true})
	placeBadges(lines, []string{"1", "2"}, fx, 1, 1)
	if lines[0].Label.X != 0.5 || lines[1].Label.X != 0.505 {
		t.Errorf("positions imposées modifiées : %v", lines)
	}
}

func TestBadgesPhotoEdges(t *testing.T) {
	feet := [][2]float64{{0.004, 0.5}, {0.012, 0.5}, {0.02, 0.5}}
	nums := []string{"1", "2", "3"}
	lines, fx := badgeCase(feet, nil)
	placeBadges(lines, nums, fx, 1.5, 1)
	noBadgeOverlap(t, lines, nums, 1.5, 1)
	inPhoto(t, lines, nums, 1.5, 1)
	feet = [][2]float64{{0.99, 0.5}, {0.995, 0.5}}
	nums = []string{"9", "9bis"}
	lines, fx = badgeCase(feet, nil)
	placeBadges(lines, nums, fx, 1.5, 1)
	noBadgeOverlap(t, lines, nums, 1.5, 1)
	inPhoto(t, lines, nums, 1.5, 1)
}

func TestBadgesStackWhenNoRoom(t *testing.T) {
	// photo très haute : 8 pastilles ne tiennent pas sur une rangée, elles s'empilent
	var feet [][2]float64
	var nums []string
	for i := 0; i < 8; i++ {
		feet = append(feet, [2]float64{0.5, 0.97})
		nums = append(nums, fmt.Sprint(i+1))
	}
	aspect := 0.2
	lines, fx := badgeCase(feet, nil)
	placeBadges(lines, nums, fx, aspect, 6)
	noBadgeOverlap(t, lines, nums, aspect, 6)
	inPhoto(t, lines, nums, aspect, 6)
	up := false
	for _, l := range lines {
		up = up || l.Label.Y < 0.97-1e-6
	}
	if !up {
		t.Error("au pied de la photo l'empilement doit remonter")
	}
}

func TestBadgesFixedBlocksRowStacksDown(t *testing.T) {
	// une pastille imposée de chaque côté ne laisse pas de place : empilement vers le bas
	feet := [][2]float64{{0.48, 0.5}, {0.5, 0.5}, {0.52, 0.5}}
	nums := []string{"a", "1", "b"}
	lines, fx := badgeCase(feet, map[int]bool{0: true, 2: true})
	placeBadges(lines, nums, fx, 1, 1)
	if lines[1].Label.Y <= 0.5 {
		t.Errorf("la pastille coincée devait descendre : %v", lines[1].Label)
	}
}

func TestBadgesRandomProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for n := 0; n < 300; n++ {
		k := 2 + rng.Intn(9)
		aspect := 0.7 + rng.Float64()*1.3
		scale := 0.8 + rng.Float64()*0.8
		var feet [][2]float64
		var nums []string
		fixed := map[int]bool{}
		cx := 0.1 + rng.Float64()*0.8
		for i := 0; i < k; i++ {
			feet = append(feet, [2]float64{math.Max(0, math.Min(1, cx+(rng.Float64()-0.5)*0.12)), 0.6 + rng.Float64()*0.4})
			nums = append(nums, []string{"1", "12", "5bis", "16bis", "3'"}[rng.Intn(5)])
			if rng.Intn(6) == 0 {
				fixed[i] = true
			}
		}
		lines, fx := badgeCase(feet, fixed)
		placeBadges(lines, nums, fx, aspect, scale)
		again, fx2 := badgeCase(feet, fixed)
		placeBadges(again, nums, fx2, aspect, scale)
		for i := range lines {
			if lines[i].Label != again[i].Label {
				t.Fatalf("non déterministe : %v / %v", lines[i].Label, again[i].Label)
			}
			if fixed[i] && (lines[i].Label.X != feet[i][0] || lines[i].Label.Y != feet[i][1]) {
				t.Fatalf("pastille imposée déplacée")
			}
		}
		for i := range lines {
			for j := i + 1; j < len(lines); j++ {
				if fixed[i] && fixed[j] {
					continue
				}
				a, b := badgeBoxNum(lines[i].Label, nums[i], aspect, scale), badgeBoxNum(lines[j].Label, nums[j], aspect, scale)
				if a.overlap(b) > 0 {
					t.Fatalf("cas %d : %s et %s se chevauchent (%v %v)", n, nums[i], nums[j], lines[i].Label, lines[j].Label)
				}
			}
		}
	}
}

func TestBadgeWidthFactor(t *testing.T) {
	if badgeWidthFactor("7") != 1 || badgeWidthFactor("3'") != 1 {
		t.Error("1 ou 2 caractères : pastille carrée")
	}
	if !(badgeWidthFactor("16bis") > badgeWidthFactor("12b") && badgeWidthFactor("12b") > 1) {
		t.Error("la largeur doit croître avec la longueur du numéro")
	}
}

// Layout : la pastille posée à la main ne bouge pas, les autres s'écartent.
func TestLayoutBadges(t *testing.T) {
	pt := func(x, y float64) [][2]float64 { return [][2]float64{{x, y}, {x, y - 0.3}} }
	hand := [2]float64{0.5, 0.9}
	in := []LineInput{
		{Points: pt(0.49, 0.9), Num: "1"},
		{Points: pt(0.5, 0.9), Num: "2", Label: &hand},
		{Points: pt(0.51, 0.9), Num: "2bis"},
	}
	out := Layout(in, 1.5, Scales{})
	if out[1].Label.X != 0.5 || out[1].Leader {
		t.Errorf("position manuelle modifiée : %+v", out[1])
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if badgeBoxNum(out[i].Label, in[i].Num, 1.5, 1).overlap(badgeBoxNum(out[j].Label, in[j].Num, 1.5, 1)) > 0 {
				t.Errorf("chevauchement %d/%d : %v %v", i, j, out[i].Label, out[j].Label)
			}
		}
	}
	if out[0].Foot.X != 0.49 || out[2].Foot.X != 0.51 {
		t.Errorf("pieds inattendus : %v %v", out[0].Foot, out[2].Foot)
	}
}

// Une cotation à position imposée n'est jamais recouverte par une pastille placée
// automatiquement : la pastille s'en écarte (régression : cotations héritées de l'import
// cachées sous les numéros replacés).
func TestBadgeAvoidsFixedGrade(t *testing.T) {
	gp := [2]float64{0.5, 0.9}
	in := []LineInput{
		{Points: [][2]float64{{0.5, 0.9}, {0.5, 0.2}}, Num: "1", Grade: "6a", GradePos: &gp},
	}
	g := Layout(in, 1.5, Scales{})
	b := badgeBoxNum(g[0].Label, "1", 1.5, 1)
	if b.overlap(gradeBox("6a", g[0].GradePos, 1.5, 1)) > 0 {
		t.Fatalf("pastille %v sur la cotation imposée %v", g[0].Label, g[0].GradePos)
	}
	if g[0].GradePos.X != 0.5 || g[0].GradePos.Y != 0.9 {
		t.Errorf("cotation imposée déplacée : %v", g[0].GradePos)
	}
}

// étiquettes de rappel : posées sur le tracé à la fraction demandée ; la pastille automatique d'une
// autre voie dont le pied tombe dessus s'en écarte
func TestRecallLabelsOnLineAndAvoided(t *testing.T) {
	in := []LineInput{
		{Points: [][2]float64{{0.5, 0.9}, {0.5, 0.1}}, Num: "1", Labels: []float64{0.5}},
		{Points: [][2]float64{{0.5, 0.5}, {0.8, 0.1}}, Num: "2"},
	}
	g := Layout(in, 1, Scales{})
	if len(g[0].Recalls) != 1 {
		t.Fatalf("rappels : %v", g[0].Recalls)
	}
	c := g[0].Recalls[0]
	if math.Abs(c.X-0.5) > 1e-6 || math.Abs(c.Y-0.5) > 0.01 {
		t.Errorf("rappel hors du milieu du tracé : %v", c)
	}
	if badgeBoxNum(c, "1", 1, 1).overlap(badgeBoxNum(g[1].Label, "2", 1, 1)) > 0 {
		t.Errorf("la pastille de la voie 2 recouvre le rappel : %v / %v", g[1].Label, c)
	}
}
