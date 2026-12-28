package render

import (
	"slices"
	"strings"
)

// ProfileBar : une voie dans le profil de la paroi (disposition legend) : sous son pied, une barre
// d'autant plus haute que la voie est dure.
type ProfileBar struct {
	X     float64 `json:"x"`     // position du pied, en fraction de la largeur de la photo
	Level float64 `json:"level"` // hauteur, de MinProfileLevel (la plus facile de la photo) à 1 (la plus dure)
	Num   string  `json:"num"`
	Grade string  `json:"grade"`
	Color string  `json:"color"`
	Text  string  `json:"text"` // couleur lisible sur Color
	// ColorTo : cotation à cheval sur deux niveaux : couleur du second, au sommet de la barre
	ColorTo string `json:"color_to,omitempty"`
}

// MinProfileLevel : hauteur de la barre de la voie la plus facile de la photo (et de toutes, si elles
// ont la même difficulté).
const MinProfileLevel = 0.25

// Profile : les barres du profil de la paroi d'une photo, de gauche à droite. Seules comptent les voies
// du secteur à la cotation connue (ni voies voisines, ni voies fermées).
func Profile(lvs []LineView) []ProfileBar {
	var out []ProfileBar
	var ranks []int
	for _, lv := range lvs {
		r := lv.Route
		if lv.Border != nil || lv.Closed || r == nil || r.Parsed.IsUnknown() {
			continue
		}
		out = append(out, ProfileBar{X: lv.Foot.X, Num: r.Num, Grade: r.EffGrade(), Color: lv.Color, Text: lv.TextColor})
		if lv.BadgeEasy == lv.Color {
			out[len(out)-1].ColorTo = lv.BadgeHard
		}
		ranks = append(ranks, r.Parsed.Rank)
	}
	if len(out) == 0 {
		return nil
	}
	lo, hi := slices.Min(ranks), slices.Max(ranks)
	for i := range out {
		out[i].Level = 0.6 // toutes de même difficulté
		if hi > lo {
			out[i].Level = MinProfileLevel + (1-MinProfileLevel)*float64(ranks[i]-lo)/float64(hi-lo)
		}
	}
	slices.SortStableFunc(out, func(a, b ProfileBar) int {
		switch {
		case a.X < b.X:
			return -1
		case a.X > b.X:
			return 1
		}
		return strings.Compare(a.Num, b.Num)
	})
	return out
}
