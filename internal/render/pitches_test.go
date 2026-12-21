package render

import (
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// gvLine : grande voie à n longueurs (cotations 5a, 5b… ; la 2e sans cotation).
func gvLine(x float64, n int) LineInput {
	var gr []string
	for i := 0; i < n; i++ {
		gr = append(gr, string(rune('5'))+string(rune('a'+i)))
	}
	if n > 1 {
		gr[1] = ""
	}
	return LineInput{
		Points:      [][2]float64{{x, 0.9}, {x, 0.7}, {x, 0.5}, {x, 0.3}, {x, 0.1}},
		Belays:      []model.Belay{{At: 3}, {At: 1}}, // dans le désordre : triés par position
		Grade:       "6a",
		PitchGrades: gr,
	}
}

func TestPitchLabels(t *testing.T) {
	// deux grandes voies voisines : étiquettes placées sans chevauchement
	got := Layout([]LineInput{gvLine(0.3, 3), gvLine(0.34, 3)}, 1.5, Scales{})
	for i, g := range got {
		if len(g.PitchLabels) != 3 {
			t.Fatalf("tracé %d : %d étiquettes", i, len(g.PitchLabels))
		}
		for j, pl := range g.PitchLabels {
			if want := "L" + string(rune('1'+j)); pl.Text != want || pl.Index != j {
				t.Errorf("tracé %d : étiquette %d = %q (%d), attendu %q", i, j, pl.Text, pl.Index, want)
			}
			if want := []string{"5a", "", "5c"}[j]; pl.Grade != want {
				t.Errorf("tracé %d : cotation de L%d = %q, attendu %q", i, j+1, pl.Grade, want)
			}
			if pl.Seg1 <= pl.Seg0 || pl.Seg1 > len(g.Segs) {
				t.Errorf("tracé %d : segments %d..%d", i, pl.Seg0, pl.Seg1)
			}
			// les morceaux se suivent : L1 en bas (y grand), L3 en haut
			if j > 0 && pl.Pos.Y >= g.PitchLabels[j-1].Pos.Y {
				t.Errorf("tracé %d : L%d n'est pas au-dessus de L%d", i, j+1, j)
			}
		}
	}
	var boxes []box
	for _, g := range got {
		for _, pl := range g.PitchLabels {
			boxes = append(boxes, pitchBox(pl.Text, pl.Grade, pl.Pos, 1.5, 1))
		}
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if boxes[i].overlap(boxes[j]) > 0 {
				t.Errorf("étiquettes %d et %d se chevauchent", i, j)
			}
		}
	}
	// pas de cotation de voie : les étiquettes la remplacent ; pas non plus sur les relais
	for _, g := range got {
		if g.Grade != "" {
			t.Errorf("cotation de voie %q posée malgré les étiquettes", g.Grade)
		}
		for _, r := range g.Relays {
			rb := relayBox(r.Pos, 1.5, 1)
			for _, b := range boxes {
				if rb.overlap(b) > 0 {
					t.Error("étiquette sur un relais")
				}
			}
		}
	}
}

func TestPitchLabelsOnlyForMultiPitch(t *testing.T) {
	for _, n := range []int{0, 1} {
		if g := Layout([]LineInput{gvLine(0.3, n)}, 1.5, Scales{}); len(g[0].PitchLabels) != 0 {
			t.Errorf("%d longueur : %d étiquettes", n, len(g[0].PitchLabels))
		}
	}
	// plus de longueurs que de relais : seuls les morceaux existants sont étiquetés
	if g := Layout([]LineInput{gvLine(0.3, 5)}, 1.5, Scales{}); len(g[0].PitchLabels) != 3 {
		t.Errorf("5 longueurs pour 3 relais : %d étiquettes", len(g[0].PitchLabels))
	}
}

// Sans étiquettes (PitchGrades nil, thème pitches.labels: false) ou sans morceau
// à étiqueter, la voie garde sa cotation comme une voie simple.
func TestPitchLabelsOffKeepsRouteGrade(t *testing.T) {
	in := gvLine(0.3, 3)
	in.PitchGrades = nil
	g := Layout([]LineInput{in}, 1.5, Scales{})[0]
	if g.Grade != "6a" || len(g.PitchLabels) != 0 {
		t.Errorf("labels désactivées : cotation %q, %d étiquettes", g.Grade, len(g.PitchLabels))
	}
	// aucun relais : un seul morceau, étiqueté (L1) ; la cotation de voie disparaît
	in = gvLine(0.3, 3)
	in.Belays = nil
	if g := Layout([]LineInput{in}, 1.5, Scales{})[0]; len(g.PitchLabels) != 1 || g.Grade != "" {
		t.Errorf("sans relais : %d étiquettes, cotation %q", len(g.PitchLabels), g.Grade)
	}
	// tracé trop court pour avoir un morceau : la cotation reste
	in = gvLine(0.3, 3)
	in.Points = in.Points[:2]
	in.Belays = nil
	if g := Layout([]LineInput{in}, 1.5, Scales{})[0]; g.Grade == "" && len(g.PitchLabels) == 0 {
		t.Error("ni cotation ni étiquette")
	}
}

func TestPitchPieces(t *testing.T) {
	g := Layout([]LineInput{gvLine(0.3, 3)}, 1.5, Scales{})[0]
	if len(g.PitchPieces) != 3 {
		t.Fatalf("%d morceaux", len(g.PitchPieces))
	}
	// les morceaux se suivent sans trou ni chevauchement et couvrent tous les segments
	next := 0
	for j, p := range g.PitchPieces {
		if p.Seg0 != next || p.Seg1 <= p.Seg0 || p.Index != j {
			t.Errorf("morceau %d : %+v (suivant attendu %d)", j, p, next)
		}
		next = p.Seg1
	}
	if next != len(g.Segs) {
		t.Errorf("couvre %d segments sur %d", next, len(g.Segs))
	}
	if g.PitchPieces[0].Grade != "5a" || g.PitchPieces[1].Grade != "" {
		t.Errorf("cotations : %+v", g.PitchPieces)
	}
}

func TestPitchPiecesFillsGaps(t *testing.T) {
	// longueur dégénérée au milieu : un morceau de raccord (couleur de la voie) comble le trou
	got := pitchPieces([][2]int{{0, 2}, {0, 0}, {3, 5}}, []string{"5a", "6a", "6b"}, 0, 6)
	want := []PitchPiece{{Index: 0, Grade: "5a", Seg0: 0, Seg1: 2}, {Index: -1, Seg0: 2, Seg1: 3}, {Index: 2, Grade: "6b", Seg0: 3, Seg1: 5}, {Index: -1, Seg0: 5, Seg1: 6}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("morceau %d : %+v, attendu %+v", i, got[i], want[i])
		}
	}
	if pitchPieces(nil, nil, 0, 4) != nil {
		t.Error("voie simple : aucun morceau attendu")
	}
}

func TestPitchLabelsFixedPos(t *testing.T) {
	// L2 placée à la main : elle reste où elle est, les autres l'évitent
	a := gvLine(0.3, 3)
	a.PitchPos = map[int][2]float64{2: {0.36, 0.5}}
	g := Layout([]LineInput{a}, 1.5, Scales{})[0]
	if len(g.PitchLabels) != 3 {
		t.Fatalf("%d étiquettes", len(g.PitchLabels))
	}
	if p := g.PitchLabels[1].Pos; p.X != 0.36 || p.Y != 0.5 {
		t.Errorf("L2 imposée : %+v", p)
	}
	fixed := pitchBox("L2", "", g.PitchLabels[1].Pos, 1.5, 1)
	for _, j := range []int{0, 2} {
		pl := g.PitchLabels[j]
		if pitchBox(pl.Text, pl.Grade, pl.Pos, 1.5, 1).overlap(fixed) > 0 {
			t.Errorf("%s recouvre L2 imposée", pl.Text)
		}
	}
	// départ commun : la première étiquette propre est L2, sa position imposée suit son numéro
	b := LineInput{Points: [][2]float64{{0.5, 0.6}, {0.5, 0.3}, {0.5, 0.1}}, PitchGrades: []string{"7a"}, PitchFirst: 1,
		PitchPos: map[int][2]float64{2: {0.6, 0.35}, 7: {0.1, 0.1}}}
	g = Layout([]LineInput{b}, 1.5, Scales{})[0]
	if len(g.PitchLabels) != 1 || g.PitchLabels[0].Text != "L2" || g.PitchLabels[0].Pos.X != 0.6 || g.PitchLabels[0].Pos.Y != 0.35 {
		t.Errorf("dérivée : %+v", g.PitchLabels)
	}
}
