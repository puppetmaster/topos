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
	// pointe effilée par défaut : sommet au bout du tracé, barbes en arrière ; le trait finit sous la pointe
	if len(gs[0].Heads) != 1 || len(gs[0].Heads[0].Fill) != 1 {
		t.Fatalf("pointe : %+v", gs[0].Heads)
	}
	if a := gs[0].Heads[0].Fill[0]; a[0] != [2]float64{0.3, 0.5} || !(a[1][0] < 0.3 && a[3][0] < 0.3) {
		t.Errorf("pointe : %v", a)
	}
	if end := gs[0].Segs[len(gs[0].Segs)-1].P1; !(end.X < 0.3) {
		t.Errorf("le trait doit finir sous la pointe : %+v", end)
	}
	if gs[1].Heads != nil || gs[1].Style != model.StyleTrail || len(gs[1].Segs) != 2 {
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

func TestAnnotBelayDoubleAndZones(t *testing.T) {
	at := [2]float64{0.5, 0.5}
	z := [][2]float64{{0.6, 0.1}, {0.9, 0.1}, {0.9, 0.4}}
	list := []model.Annotation{
		{Kind: model.AnnotPath, Style: model.StyleBoth, Points: [][2]float64{{0.1, 0.5}, {0.3, 0.5}}},
		{Kind: model.AnnotPath, Style: model.StyleAbsei, Points: [][2]float64{{0.1, 0.5}, {0.1, 0.9}}},
		{Kind: model.AnnotPath, Points: [][2]float64{{0.2, 0.5}, {0.3, 0.9}}, Text: "Accès"},
		{Kind: model.AnnotPath, Points: [][2]float64{{0.4, 0.5}, {0.5, 0.9}}, Text: "Accès"},
		{Kind: model.AnnotBelay, Belay: "rappel", At: &at, Text: "2 × 30 m"},
		{Kind: model.AnnotBelay, Belay: "arbre", At: &at},
		{Kind: model.AnnotZone, Points: z, Fill: model.FillTint, Color: "#1565c0", Text: "Pied de voie glissant"},
		{Kind: model.AnnotZone, Points: z, Text: "Faucon"},
	}
	gs := AnnotLayout(list, 2)
	if hs := gs[0].Heads; len(hs) != 2 || hs[1].Fill[0][0] != [2]float64{0.1, 0.5} || !(hs[1].Fill[0][1][0] > 0.1) {
		t.Errorf("double flèche : %+v", hs)
	}
	var got []string
	for _, it := range AnnotLegend(gs, "fr") {
		got = append(got, it.Kind+":"+it.Belay+":"+it.Label+":"+it.Detail)
	}
	want := "belay:rappel:Rappel:2 × 30 m|belay:arbre:Arbre:|path::Descente en rappel:|path::Accès:|zone::Zone:Pied de voie glissant|zone::Zone interdite:Faucon"
	if strings.Join(got, "|") != want {
		t.Errorf("légende :\n%s\nattendu\n%s", strings.Join(got, "|"), want)
	}
	if ws := AnnotZoneWarnings(gs, "fr"); len(ws) != 1 || ws[0] != "Zone interdite : Faucon" {
		t.Errorf("seule la zone interdite avertit : %v", ws)
	}
	if bs := AnnotBelays(gs); strings.Join(bs, ",") != "rappel,arbre" {
		t.Errorf("relais : %v", bs)
	}
}

// Un linkup est toujours expliqué par la légende ; un arbre, jamais ; un trait simple, s'il porte un libellé.
func TestAnnotLinkupAndLand(t *testing.T) {
	at := [2]float64{0.5, 0.5}
	seg := [][2]float64{{0.1, 0.5}, {0.3, 0.5}}
	gs := AnnotLayout([]model.Annotation{
		{Kind: model.AnnotPath, Style: model.StyleLink, Points: seg},
		{Kind: model.AnnotPath, Style: model.StylePlain, Points: seg},
		{Kind: model.AnnotPath, Style: model.StylePlain, Points: seg, Text: "Vire"},
		{Kind: model.AnnotPicto, Picto: "sapin", At: &at, Text: "gros pin"},
		{Kind: model.AnnotPicto, Picto: "echelle", At: &at},
	}, 2)
	if len(gs) != 5 || len(gs[0].Heads) != 1 || gs[1].Heads != nil || gs[0].Color != "#8e24aa" {
		t.Fatalf("géométrie : %+v", gs)
	}
	var got []string
	for _, it := range AnnotLegend(gs, "fr") {
		got = append(got, it.Kind+":"+it.Style+it.Picto+":"+it.Label)
	}
	if want := "picto:echelle:Échelle|path:linkup:Linkup possible|path:trait:Vire"; strings.Join(got, "|") != want {
		t.Errorf("légende :\n%s\nattendu\n%s", strings.Join(got, "|"), want)
	}
	if ps := AnnotPictos(gs); strings.Join(ps, ",") != "sapin,echelle" {
		t.Errorf("dessins publiés : %v", ps)
	}
}
