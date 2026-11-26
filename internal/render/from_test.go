package render_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

// fromSector : la voie 21 part du relais 1 de la voie 20 (L1 commune) ; 22 est autonome.
const fromSector = `name: A
photos:
  - { id: p, file: ../images/p.jpg }
routes:
  - num: "20"
    name: Reference
    pitches: [{ grade: 6a }, { grade: 6c }]
    line:
      photo: p
      points: [[0.3, 0.9], [0.3, 0.6], [0.32, 0.2]]
      belays: [1]
  - num: "21"
    name: Derivee
    pitches: [{ grade: 6a }, { grade: 7a }]
    line:
      photo: p
      from: { route: "20", belay: 1 }
      points: [[0.3, 0.6], [0.4, 0.3], [0.42, 0.1]]
  - num: "22"
    name: Autre
    grade: 5c
    line: { photo: p, points: [[0.7, 0.9], [0.7, 0.2]] }
`

func TestLinesFromCommonStart(t *testing.T) {
	rc, _ := topoWith(t, fromSector, "title: T\n")
	s := rc.Topo.Sites[0].Sectors[0]
	lvs := render.Lines(rc, s, &s.Photos[0])
	if len(lvs) != 3 {
		t.Fatalf("%d tracés", len(lvs))
	}
	ref, der := lvs[0], lvs[1]
	// la référence garde ses deux étiquettes L1 et L2 ; la dérivée n'étiquette que sa partie propre : L2
	if len(ref.PitchLabels) != 2 || ref.PitchLabels[0].Text != "L1" {
		t.Errorf("étiquettes de la référence : %+v", ref.PitchLabels)
	}
	if len(der.PitchLabels) != 1 || der.PitchLabels[0].Text != "L2" || der.PitchLabels[0].Index != 1 || der.PitchLabels[0].Grade != "7a" {
		t.Errorf("étiquettes de la dérivée : %+v", der.PitchLabels)
	}
	if len(der.PitchPieces) == 0 || der.PitchPieces[0].Index != 1 {
		t.Errorf("morceaux de la dérivée : %+v", der.PitchPieces)
	}
	// le tracé propre part du relais de la référence
	if p := der.Segs[0].P0; p.X != 0.3 || p.Y != 0.6 {
		t.Errorf("départ du tracé propre : %+v", p)
	}
	// pastille de la dérivée : au pied commun, à droite de celle de la référence, sans chevauchement
	if ref.Label.Y != 0.9 || der.Label.Y != 0.9 || der.Label.X-ref.Label.X < 0.026 {
		t.Errorf("pastilles : %+v et %+v", ref.Label, der.Label)
	}
	// partie commune : le tracé de la référence jusqu'au relais 1, avec son morceau L1
	if der.Common == nil || len(der.Common.Segs) == 0 || der.Common.Segs[0].P0 != ref.Segs[0].P0 {
		t.Fatalf("partie commune : %+v", der.Common)
	}
	if last := der.Common.Segs[len(der.Common.Segs)-1].P1; last.X != 0.3 || last.Y != 0.6 {
		t.Errorf("la partie commune doit finir au relais : %+v", last)
	}
	if len(der.Common.Pieces) != 1 || der.Common.Pieces[0].Index != 0 || der.Common.Pieces[0].Color == "" {
		t.Errorf("morceaux communs : %+v", der.Common.Pieces)
	}
	if ref.Common != nil || lvs[2].Common != nil {
		t.Error("seule la voie dérivée porte une partie commune")
	}
}

func TestPDFDataFromCommonStart(t *testing.T) {
	rc, _ := topoWith(t, fromSector, "title: T\n")
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	var l21 *pdf.Line
	for i, l := range d.Sectors[0].Photos[0].Lines {
		if l.Num == "21" {
			l21 = &d.Sectors[0].Photos[0].Lines[i]
		}
	}
	if l21 == nil || len(l21.PitchLabels) != 1 || l21.PitchLabels[0].Text != "L2" {
		t.Fatalf("tracé 21 : %+v", l21)
	}
	// la table des longueurs de la voie dérivée décrit toutes ses longueurs, L1 commune comprise
	for _, r := range d.Sectors[0].Routes {
		if r.Num == "21" && (len(r.Pitches) != 2 || r.Pitches[0].N != "L1" || r.Pitches[0].Grade != "6a") {
			t.Errorf("longueurs de 21 : %+v", r.Pitches)
		}
	}
}

func TestSiteFromCommonStart(t *testing.T) {
	rc, out := topoWith(t, fromSector, "title: T\n")
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	// une seule étiquette L1 (celle de la référence) ; L2 pour chacune des deux voies
	if n := strings.Count(html, `class="pitch-tag" data-pr="voie-21" data-pitch="L1"`); n != 0 {
		t.Error("la voie 21 ne doit pas étiqueter la longueur commune")
	}
	if n := strings.Count(html, `class="pitch-tag" data-pr="voie-20" data-pitch="L1"`); n != 1 {
		t.Errorf("%d étiquettes L1 pour la voie 20", n)
	}
	if n := strings.Count(html, `class="pitch-tag" data-pr="voie-21" data-pitch="L2"`); n != 1 {
		t.Errorf("%d étiquettes L2 pour la voie 21", n)
	}
	// partie commune : copie masquée au repos, active quand la voie 21 l'est ; son L1 surlignable depuis la ligne du nom de 21
	if n := strings.Count(html, `<g class="line common multi" data-route="voie-21"`); n != 1 {
		t.Errorf("%d copies de la partie commune", n)
	}
	if !strings.Contains(html, `<path class="pitch-seg" data-pr="voie-21" data-pitch="L1"`) {
		t.Error("morceau commun L1 surlignable absent")
	}
	if !strings.Contains(html, `class="pitch pg" tabindex="0" data-pr="voie-21" data-pitch="L1"`) {
		t.Error("ligne du nom de 21 sans L1")
	}
	css, _ := os.ReadFile(filepath.Join(out, "assets", "style.css"))
	if !strings.Contains(string(css), ".line.common { visibility: hidden; }") {
		t.Error("style de la partie commune absent")
	}
}
