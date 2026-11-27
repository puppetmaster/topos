package render

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

func TestAnnotLayoutAndLegend(t *testing.T) {
	at := [2]float64{0.5, 0.5}
	list := []model.Annotation{
		{Kind: model.AnnotPath, Style: model.StyleArrow, Points: [][2]float64{{0.1, 0.5}, {0.3, 0.5}}},
		{Kind: model.AnnotPath, Points: [][2]float64{{0.1, 0.9}, {0.2, 0.8}, {0.3, 0.85}}},
		{Kind: model.AnnotPicto, Picto: "faune", At: &at, Text: "arrêté"},
		{Kind: model.AnnotPicto, Picto: "interdit", At: &at},
		{Kind: model.AnnotPicto, Picto: "faune", At: &at},
		{Kind: model.AnnotZone, Points: [][2]float64{{0.6, 0.1}, {0.9, 0.1}, {0.9, 0.4}}, Text: "Faucon", Period: "15/02 – 30/06"},
		{Kind: "inconnu"},
	}
	gs := AnnotLayout(list, 2)
	if len(gs) != 6 {
		t.Fatalf("%d annotations dessinées, attendu 6 (l'invalide est ignorée)", len(gs))
	}
	a := gs[0].Arrow
	if a == nil || a[0] != [2]float64{0.3, 0.5} || !(a[1][0] < 0.3 && a[2][0] < 0.3) {
		t.Errorf("pointe : %v", a)
	}
	if gs[1].Arrow != nil || gs[1].Style != model.StyleTrail || len(gs[1].Segs) != 2 {
		t.Errorf("sentier : %+v", gs[1])
	}
	if c := gs[5].At; c[0] < 0.79 || c[0] > 0.81 || c[1] < 0.19 || c[1] > 0.21 {
		t.Errorf("centre de zone : %v", c)
	}
	lg := AnnotLegend(gs, "fr")
	var got []string
	for _, it := range lg {
		got = append(got, it.Kind+":"+it.Picto+":"+it.Label+":"+it.Detail)
	}
	want := "picto:interdit:Escalade interdite:|picto:faune:Faune protégée:arrêté|zone::Zone interdite:Faucon — 15/02 – 30/06"
	if strings.Join(got, "|") != want {
		t.Errorf("légende :\n%s\nattendu\n%s", strings.Join(got, "|"), want)
	}
	if ws := AnnotZoneWarnings(gs, "en"); len(ws) != 1 || !strings.HasPrefix(ws[0], "No-climbing zone : Faucon") {
		t.Errorf("avertissements : %v", ws)
	}
}

func TestSectorWarningsZones(t *testing.T) {
	s := &model.Sector{Photos: []model.Photo{{ID: "main", Width: 200, Height: 100, Annotations: []model.Annotation{
		{Kind: model.AnnotZone, Points: [][2]float64{{0.1, 0.1}, {0.2, 0.1}, {0.2, 0.2}}, Period: "mars – juin"},
		{Kind: model.AnnotZone, Points: [][2]float64{{0.5, 0.1}, {0.6, 0.1}, {0.6, 0.2}}}, // sans motif ni période : pas d'avertissement
	}}}}
	ws := SectorWarnings(nil, s)
	if len(ws) != 1 || ws[0].Scope != ScopeZone || ws[0].Text != "mars – juin" || ws[0].Prefix("fr") != "Zone interdite" {
		t.Fatalf("%+v", ws)
	}
	if !SectorHasWarning(nil, s) {
		t.Error("secteur non signalé")
	}
}
