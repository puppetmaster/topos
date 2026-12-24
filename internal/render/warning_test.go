package render

import (
	"reflect"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

func wr(num, warning string) *model.Route {
	return &model.Route{Num: num, Name: "V" + num, Warning: warning}
}

func TestSectorWarningsAccumulateAndGroup(t *testing.T) {
	st := &model.Site{Name: "S", Warning: "Falaise fermée."}
	sec := &model.Sector{Name: "X", Warning: "Secteur interdit.", Routes: []*model.Route{
		wr("10", "Escalade interdite du 15/02 au 15/06."), wr("11", ""), wr("12", "Escalade interdite du 15/02 au 15/06."), wr("13", "  Autre.  "),
	}}
	got := SectorWarnings(st, sec)
	want := []WarningItem{
		{Scope: ScopeSite, Text: "Falaise fermée."},
		{Scope: ScopeSector, Text: "Secteur interdit."},
		{Scope: ScopeRoute, Text: "Escalade interdite du 15/02 au 15/06.", Nums: []string{"10", "12"}},
		{Scope: ScopeRoute, Text: "Autre.", Nums: []string{"13"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	for i, w := range []string{"", "", "Voies 10, 12", "Voie 13"} {
		if p := got[i].Prefix("fr"); p != w {
			t.Errorf("préfixe %d = %q, attendu %q", i, p, w)
		}
	}
	if p := got[2].Prefix("en"); p != "Routes 10, 12" {
		t.Errorf("préfixe en = %q", p)
	}
	// sans site (topo hérité), sans rien
	if got := SectorWarnings(nil, &model.Sector{Routes: []*model.Route{wr("1", "")}}); len(got) != 0 {
		t.Errorf("avertissement inventé : %+v", got)
	}
}

func TestWarningNoRepeatAcrossLevels(t *testing.T) {
	st := &model.Site{Warning: "Interdit."}
	sec := &model.Sector{Warning: "Interdit.", Routes: []*model.Route{wr("1", "Interdit."), wr("2", "Autre.")}}
	got := SectorWarnings(st, sec)
	if len(got) != 2 || got[0].Scope != ScopeSite || got[1].Scope != ScopeRoute || got[1].Text != "Autre." {
		t.Fatalf("un texte identique est répété : %+v", got)
	}
}

func TestRouteWarnedAndFlags(t *testing.T) {
	st := &model.Site{}
	sec := &model.Sector{Routes: []*model.Route{wr("1", ""), wr("2", "Non.")}}
	st.Sectors = []*model.Sector{sec}
	if RouteWarned(sec.Routes[0]) || !RouteWarned(sec.Routes[1]) {
		t.Error("voie concernée mal détectée")
	}
	if !SectorHasWarning(st, sec) || !SiteHasWarning(st) {
		t.Error("secteur ou site non marqué")
	}
	sec.Routes[1].Warning = ""
	if SectorHasWarning(st, sec) || SiteHasWarning(st) {
		t.Error("avertissement fantôme")
	}
	sec.Warning = "Tout le secteur."
	// interdiction du secteur : son bandeau suffit, pas de sens interdit voie par voie
	if RouteWarned(sec.Routes[0]) || !SectorHasWarning(st, sec) || !SiteHasWarning(st) {
		t.Error("avertissement de secteur : voie marquée, ou secteur non signalé")
	}
	st.Warning, sec.Warning = "Tout le site.", ""
	if RouteWarned(sec.Routes[0]) || !SiteHasWarning(st) {
		t.Error("avertissement de site : voie marquée, ou site non signalé")
	}
	st.Warning, sec.Warning = "", "Tout le secteur."
	// rien ne dépend de la date : le texte est toujours renvoyé tel quel
	if got := SectorWarnings(st, sec); len(got) != 1 || got[0].Text != "Tout le secteur." {
		t.Errorf("%+v", got)
	}
}

func TestWarnMarksDoNotOverlap(t *testing.T) {
	// pastilles serrées au pied de la photo, dont une au bord droit
	pts := [][2]float64{{0.30, 0.92}, {0.36, 0.92}, {0.42, 0.92}, {0.985, 0.92}, {0.03, 0.5}}
	var in []LineInput
	for _, p := range pts {
		in = append(in, LineInput{Points: [][2]float64{p, {p[0], 0.2}}, Grade: "6a", Warn: true})
	}
	out := Layout(in, 1.5, Scales{})
	var marks []box
	for i, g := range out {
		if g.WarnSide == "" {
			t.Fatalf("tracé %d sans côté", i)
		}
		m := warnMarkBox(geom.Point{X: pts[i][0], Y: pts[i][1]}, g.WarnSide, 1.5, 1)
		if !m.inside() {
			t.Errorf("tracé %d : sens interdit hors de la photo (%v côté %s)", i, m, g.WarnSide)
		}
		for j, o := range marks {
			if o.overlap(m) > 0 {
				t.Errorf("sens interdits %d et %d superposés", j, i)
			}
		}
		for j, q := range pts {
			if j != i {
				if b := warnBadgeBox(geom.Point{X: q[0], Y: q[1]}, 1.5, 1); b.overlap(m) > 0 {
					t.Errorf("sens interdit %d sur la pastille %d", i, j)
				}
			}
		}
		marks = append(marks, m)
	}
	// sans avertissement : aucun côté, et la géométrie est celle d'avant
	for i := range in {
		in[i].Warn = false
	}
	for i, g := range Layout(in, 1.5, Scales{}) {
		if g.WarnSide != "" {
			t.Errorf("tracé %d : côté sans avertissement", i)
		}
		if !reflect.DeepEqual(g.GradePos, Layout(in, 1.5, Scales{})[i].GradePos) {
			t.Error("non déterministe")
		}
	}
}
