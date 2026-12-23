package render_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

var pts4 = [][2]float64{{0.1, 0.9}, {0.2, 0.7}, {0.3, 0.5}, {0.4, 0.1}}

func types(rs []render.Relay) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Type)
	}
	return strings.Join(out, ",")
}

func TestResolveRelays(t *testing.T) {
	for _, tc := range []struct {
		name    string
		belays  []model.Belay
		top     string
		def     string
		want    string
		wantPos []geom.Point
	}{
		{name: "dernier point seul", want: "relais"},
		{name: "intermédiaires et top", belays: []model.Belay{{At: 1}, {At: 2, Type: "rappel"}}, top: "moulinette", want: "relais,rappel,moulinette"},
		{name: "défaut du thème", belays: []model.Belay{{At: 1}, {At: 2, Type: "arbre"}}, def: "chaine", want: "chaine,arbre,chaine"},
		{name: "défaut inconnu ignoré", belays: []model.Belay{{At: 1}}, def: "lune", want: "relais,relais"},
		{name: "type inconnu : défaut", belays: []model.Belay{{At: 1, Type: "lune"}}, top: "lune", want: "relais,relais"},
		{name: "hors points et doublons ignorés", belays: []model.Belay{{At: 9}, {At: -1}, {At: 1, Type: "arbre"}, {At: 1, Type: "rappel"}}, want: "arbre,relais"},
		{name: "relais sur le dernier point", belays: []model.Belay{{At: 3, Type: "sommet"}}, want: "sommet"},
		{name: "top l'emporte sur un relais final", belays: []model.Belay{{At: 3, Type: "sommet"}}, top: "arbre", want: "arbre"},
	} {
		got := render.ResolveRelays(pts4, tc.belays, tc.top, tc.def)
		if types(got) != tc.want {
			t.Errorf("%s : %s, attendu %s", tc.name, types(got), tc.want)
		}
		if n := len(got); n == 0 || got[n-1].Pos != (geom.Point{X: 0.4, Y: 0.1}) {
			t.Errorf("%s : le dernier relais doit être le dernier point : %v", tc.name, got)
		}
	}
}

func TestLayoutRelayTypesAndObstacles(t *testing.T) {
	in := []render.LineInput{{Points: pts4, Grade: "6a", Belays: []model.Belay{{At: 1, Type: "rappel"}}, Top: "moulinette", DefaultBelay: "chaine"}}
	g := render.Layout(in, 1.5, render.Scales{})[0]
	if types(g.Relays) != "rappel,moulinette" {
		t.Fatalf("types : %s", types(g.Relays))
	}
	// la cotation évite un relais posé au milieu du tracé
	line := []render.LineInput{{Points: [][2]float64{{0.5, 0.9}, {0.5, 0.1}}, Grade: "6a"}}
	free := render.Layout(line, 1, render.Scales{})[0].GradePos
	pts := [][2]float64{{0.5, 0.9}, {free.X, free.Y}, {0.5, 0.1}}
	line = []render.LineInput{{Points: pts, Grade: "6a", Belays: []model.Belay{{At: 1}}}}
	moved := render.Layout(line, 1, render.Scales{})[0].GradePos
	if moved == free {
		t.Errorf("cotation posée sur un symbole de relais : %v", moved)
	}
	// l'encombrement suit l'échelle des pastilles
	big := render.Layout(line, 1, render.Scales{Badge: 3})[0]
	if len(big.Relays) != 2 || big.BadgeScale != 3 {
		t.Errorf("échelle : %+v", big)
	}
}

// Légende unique : relais des voies et des annotations fondus (un symbole par type, ordre
// canonique, « Pas de relais » absent), grande voie, projet, voie fermée, puis pictogrammes,
// chemins et zones sans doublon ni précision propre à une image.
func TestLegendItems(t *testing.T) {
	var l render.Legend
	l.AddLines([]render.LineView{
		{Route: &model.Route{}, Relays: []render.Relay{{Type: "arbre"}, {Type: "relais"}}},
		{Route: &model.Route{Status: "project"}, Dotted: true},
		{Route: &model.Route{Status: "closed"}, Relays: []render.Relay{{Type: "aucun"}}},
	}, model.OverlayFull, true)
	l.AddLines([]render.LineView{{Route: &model.Route{}, Relays: []render.Relay{{Type: "rappel"}}}}, model.OverlayLines, true) // relais non montrés
	l.AddAnnots([]render.AnnotLegendItem{
		{Kind: model.AnnotBelay, Belay: "chaine"}, {Kind: model.AnnotBelay, Belay: "arbre"},
		{Kind: model.AnnotPicto, Picto: "parking", Detail: "20 places"},
		{Kind: model.AnnotZone, Label: "Zone interdite", Color: "#d40000", Fill: "hachures", Detail: "nidification"},
		{Kind: model.AnnotZone, Label: "Zone interdite", Color: "#d40000", Fill: "hachures", Detail: "autre"},
	})
	var got []string
	for _, it := range l.Items("fr") {
		got = append(got, it.Kind+":"+it.Belay+it.Picto+"="+it.Label+"/"+it.Detail)
	}
	want := "belay:relais=Relais/,belay:chaine=Relais chaîné/,belay:arbre=Arbre/,project:=Projet/,closed:=Voie fermée/,picto:parking=Parking/,zone:=Zone interdite/"
	if strings.Join(got, ",") != want {
		t.Errorf("légende :\n%s\n%s", strings.Join(got, ","), want)
	}
}

// Un secteur dont les relais couvrent les 8 types, sur trois photos (une par overlay).
const belaySectorYAML = `name: A
photos:
  - { id: full, file: ../images/p.jpg }
  - { id: badges, file: ../images/p.jpg, overlay: badges }
  - { id: plain, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Un
    grade: 6a
    line: { photo: full, points: [[0.1, 0.9], [0.15, 0.7], [0.2, 0.5], [0.2, 0.2]], belays: [1, {at: 2, type: rappel}], top: moulinette }
  - num: "2"
    name: Deux
    grade: 7a
    line: { photo: full, points: [[0.3, 0.9], [0.35, 0.6], [0.4, 0.2]], belays: [{at: 1, type: chaine}], top: sommet }
  - num: "3"
    name: Trois
    grade: 5c
    line: { photo: full, points: [[0.5, 0.9], [0.55, 0.6], [0.6, 0.2]], belays: [{at: 1, type: non_relie}], top: arbre }
  - num: "4"
    name: Quatre
    grade: 5a
    line: { photo: full, points: [[0.7, 0.9], [0.7, 0.2]], top: a_equiper }
  - num: "5"
    name: Cinq
    grade: 6b
    line: { photo: badges, points: [[0.3, 0.9], [0.4, 0.2]], top: rappel }
  - num: "6"
    name: Six
    grade: 6c
    line: { photo: plain, points: [[0.3, 0.9], [0.4, 0.2]] }
`

func TestPDFDataCarriesBelayTypesAndLegend(t *testing.T) {
	rc, _ := topoWith(t, belaySectorYAML, "title: T\nlang: fr\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Sectors []struct {
			Photos []struct {
				ID    string `json:"id"`
				Lines []struct {
					Num    string `json:"num"`
					Relays []struct {
						X, Y float64
						Type string
					} `json:"relays"`
				} `json:"lines"`
			} `json:"photos"`
		} `json:"sectors"`
	}
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatal(err)
	}
	ph := back.Sectors[0].Photos
	var got []string
	for _, r := range ph[0].Lines[0].Relays {
		got = append(got, r.Type)
	}
	if strings.Join(got, ",") != "relais,rappel,moulinette" {
		t.Errorf("relais de la voie 1 : %v", got)
	}
	// légende unique du document : chaque type tracé une fois, le relais simple compris
	var legend []string
	for _, e := range d.Legend {
		legend = append(legend, e.Kind+":"+e.Belay+"="+e.Label)
	}
	want := "belay:relais=Relais,belay:moulinette=Moulinette,belay:rappel=Rappel,belay:chaine=Relais chaîné,belay:non_relie=Points non reliés,belay:arbre=Arbre,belay:sommet=Sortie au sommet,belay:a_equiper=Relais à équiper"
	if strings.Join(legend, ",") != want {
		t.Errorf("légende :\n%s\n%s", strings.Join(legend, ","), want)
	}
	if strings.Contains(string(js), `"annot_legend"`) {
		t.Error("plus de légende par photo")
	}
}

func TestPDFThemeDefaultBelay(t *testing.T) {
	rc, _ := topoWith(t, belaySectorYAML, "title: T\nlang: fr\n")
	rc.Theme.Belay.Default = "arbre"
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	// voie 1 : relais 1 sans type = arbre
	if got := d.Sectors[0].Photos[0].Lines[0].Relays[0].Type; got != "arbre" {
		t.Errorf("défaut du thème : %q", got)
	}
}

func TestSiteBelaySymbolsAndLegend(t *testing.T) {
	rc, out := topoWith(t, belaySectorYAML, "title: T\nlang: fr\n")
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for _, id := range []string{"relais", "moulinette", "rappel", "chaine", "non_relie", "arbre", "sommet", "a_equiper"} {
		if !strings.Contains(html, `<symbol id="bel-`+id+`"`) {
			t.Errorf("symbole %s absent du sprite", id)
		}
		if !strings.Contains(html, `<use href="#bel-`+id+`"/>`) {
			t.Errorf("symbole %s non utilisé", id)
		}
	}
	if !strings.Contains(html, `<svg class="relay" data-route="voie-1" data-band="`) || !strings.Contains(html, `data-belay="moulinette"`) {
		t.Error("relais typés absents")
	}
	// plus de légende sous les photos : un lien vers la page Légende, la seule du site
	if strings.Contains(html, "belay-legend") || strings.Contains(html, "annot-legend") {
		t.Error("légende sous une photo")
	}
	if _, full := wrap(t, html, 0); !strings.Contains(full, `<p class="legend-link"><a href="../legende.html">Légende</a></p>`) {
		t.Errorf("lien vers la légende absent :\n%s", full)
	}
	lg, err := os.ReadFile(filepath.Join(out, "legende.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<ul class="doc-legend">`, `<symbol id="bel-a_equiper"`, `<use href="#bel-a_equiper"/>`, "Relais à équiper", "Sortie au sommet", "<span>Relais</span>"} {
		if !strings.Contains(string(lg), want) {
			t.Errorf("legende.html sans %q", want)
		}
	}
	if !strings.Contains(html, `href="../legende.html"`) {
		t.Error("pied de page sans lien vers la légende")
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "innerHTML") {
		t.Error("script en ligne")
	}
}
