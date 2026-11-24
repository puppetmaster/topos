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

func TestLegendTypes(t *testing.T) {
	lv := func(ts ...string) render.LineView {
		var rs []render.Relay
		for _, x := range ts {
			rs = append(rs, render.Relay{Type: x})
		}
		return render.LineView{Relays: rs}
	}
	for _, tc := range []struct {
		lines []render.LineView
		want  string
	}{
		{nil, ""},
		{[]render.LineView{lv("relais", "relais")}, ""},                                 // relais simple seul : pas de légende
		{[]render.LineView{lv("relais", "rappel")}, "relais,rappel"},                    // le relais simple accompagne les autres
		{[]render.LineView{lv("arbre"), lv("moulinette", "arbre")}, "moulinette,arbre"}, // ordre canonique, sans doublon
		{[]render.LineView{lv("rappel")}, "rappel"},                                     // un seul type non simple : légendé
		{[]render.LineView{lv("a_equiper", "sommet", "non_relie", "chaine")}, "chaine,non_relie,sommet,a_equiper"},
	} {
		if got := strings.Join(render.LegendTypes(tc.lines), ","); got != tc.want {
			t.Errorf("%v : %q, attendu %q", tc.lines, got, tc.want)
		}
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
				ID     string `json:"id"`
				Legend []struct {
					Type  string `json:"type"`
					Label string `json:"label"`
				} `json:"legend"`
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
	var legend []string
	for _, e := range ph[0].Legend {
		legend = append(legend, e.Type+"="+e.Label)
	}
	want := "relais=Relais,moulinette=Moulinette,rappel=Rappel,chaine=Relais chaîné,non_relie=Points non reliés,arbre=Arbre,sommet=Sortie au sommet,a_equiper=Relais à équiper"
	if strings.Join(legend, ",") != want {
		t.Errorf("légende :\n%s\n%s", strings.Join(legend, ","), want)
	}
	if len(ph[1].Legend) != 0 {
		t.Errorf("légende hors overlay full : %v", ph[1].Legend)
	}
	if len(ph[2].Legend) != 0 {
		t.Errorf("relais simple seul : légende %v", ph[2].Legend)
	}
	if !strings.Contains(string(js), `"legend":[]`) {
		t.Error("legend doit être une liste (jamais null) pour le gabarit")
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
	_, full := wrap(t, html, 0)
	if !strings.Contains(full, `<ul class="belay-legend"`) || !strings.Contains(full, "Relais à équiper") || !strings.Contains(full, "Sortie au sommet") {
		t.Errorf("légende absente de la photo full :\n%s", full)
	}
	if strings.Index(full, `</div>`) > strings.Index(full, `class="belay-legend"`) {
		t.Error("la légende doit suivre le cadre de la photo")
	}
	for i := 1; i <= 2; i++ {
		if _, body := wrap(t, html, i); strings.Contains(body, "belay-legend") {
			t.Errorf("photo %d : légende inattendue (overlay badges ou relais simple seul)", i)
		}
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, "innerHTML") {
		t.Error("script en ligne")
	}
}
