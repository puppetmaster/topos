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
