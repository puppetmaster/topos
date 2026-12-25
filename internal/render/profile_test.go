package render

import (
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/model"
)

// Profil de la paroi : de gauche à droite, voies du secteur à la cotation connue seulement ; la plus
// facile à MinProfileLevel, la plus dure à 1 ; toutes à mi-hauteur si elles se valent.
func TestProfile(t *testing.T) {
	r := func(num, g string) *model.Route {
		rt := &model.Route{Num: num, Grade: g}
		sys, _ := grade.Get("french")
		var ok bool
		if rt.Parsed, ok = sys.Parse(g); !ok {
			rt.Parsed = grade.Grade{Raw: g, Rank: -1}
		}
		return rt
	}
	lv := func(rt *model.Route, x float64) LineView {
		return LineView{Route: rt, Foot: geom.Point{X: x, Y: 1}, Color: "#123456", TextColor: "#ffffff"}
	}
	closed := lv(r("9", "6a"), 0.05)
	closed.Closed = true
	got := Profile([]LineView{lv(r("2", "7a"), 0.6), lv(r("1", "5a"), 0.2), lv(r("3", "?"), 0.4), closed, lv(r("4", "6a"), 0.9)})
	if len(got) != 3 || got[0].Num != "1" || got[1].Num != "2" || got[2].Num != "4" {
		t.Fatalf("barres : %+v", got)
	}
	if got[0].Level != MinProfileLevel || got[1].Level != 1 || !(got[2].Level > got[0].Level && got[2].Level < 1) {
		t.Errorf("hauteurs : %+v", got)
	}
	if got[1].Grade != "7a" || got[1].Color != "#123456" || got[1].Text != "#ffffff" || got[1].X != 0.6 {
		t.Errorf("barre : %+v", got[1])
	}
	if same := Profile([]LineView{lv(r("1", "6a"), 0.1), lv(r("2", "6a"), 0.5)}); same[0].Level != same[1].Level {
		t.Errorf("même difficulté : %+v", same)
	}
	if Profile(nil) != nil {
		t.Error("profil vide attendu")
	}
}
