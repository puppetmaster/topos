package pdf_test

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render/pdf"
)

const choiceSector = `name: X
orientation: Sud
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "1", name: Belle, grade: 6a, choice: { draws: 1, why: "Du **bon** rocher" }, line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
  - { num: "2", name: Ordinaire, grade: 6b, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.2]] } }
  - { num: "3", name: Reine, grade: 7a, choice: { draws: 3, crux: Le dévers, frame: [0.1, 0.1, 0.5, 0.5] }, line: { photo: main, points: [[0.7, 0.9], [0.7, 0.2]] } }
  - { num: "4", name: Sans tracé, grade: 5c, choice: { draws: 2 } }
`

func choiceTopo(t *testing.T, booklet bool) string {
	top := "format: 6\ntitle: T\n"
	if booklet {
		top += "pdf: { booklet: true }\n"
	}
	return writeSites(t, map[string]string{"topo.yaml": top, "sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": choiceSector})
}

// Les fiches : de la plus notée à la moins notée, textes en balisage Typst, zoom réduit au tracé de la voie
// (cadre réglé ou automatique), absent sans tracé ; libellés ajoutés.
func TestPDFDataChoices(t *testing.T) {
	d, _, _, err := buildData(t, choiceTopo(t, false), "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range d.Choices {
		names = append(names, c.Route.Name)
	}
	if strings.Join(names, ",") != "Reine,Sans tracé,Belle" {
		t.Fatalf("ordre : %v", names)
	}
	reine, sans, belle := d.Choices[0], d.Choices[1], d.Choices[2]
	if !reine.Full || belle.Full || reine.Label != "Incontournable" || reine.Orientation != "Sud" || reine.SectorKey != "x" || reine.SectorRoutes != 4 {
		t.Errorf("reine : %+v", reine)
	}
	if reine.Zoom == nil || reine.Zoom.Frame != [4]float64{0.1, 0.1, 0.5, 0.5} || len(reine.Zoom.Photo.Lines) != 1 || reine.Zoom.Photo.Lines[0].Num != "3" {
		t.Errorf("zoom réglé : %+v", reine.Zoom)
	}
	if belle.Zoom == nil || belle.Zoom.Frame[2] < 0.25 || !strings.Contains(belle.Why, "bon") {
		t.Errorf("belle : %+v", belle)
	}
	if sans.Zoom != nil {
		t.Errorf("zoom sans tracé : %+v", sans.Zoom)
	}
	if d.Labels["choices"] != "Voies choisies" || d.Labels["draws_2"] != "Très belle voie" {
		t.Errorf("libellés : %v", d.Labels)
	}
}

// Sans voie choisie, data.json est inchangé (ni fiches ni libellés).
func TestPDFDataNoChoices(t *testing.T) {
	dir := writeSites(t, map[string]string{"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n", "sites/a/images/p.jpg": "",
		"sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle")})
	d, js, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Choices) != 0 || strings.Contains(string(js), "choice") {
		t.Errorf("data.json : %s", js)
	}
	if _, _, _, err := buildData(t, dir, pdf.ScopeChoices); err == nil {
		t.Error("fascicule sans voie choisie accepté")
	}
}

// Le fascicule : les fiches seules, sous le titre « Voies choisies » ; BookletTopo exige pdf.booklet et
// une voie choisie dans le site.
func TestBooklet(t *testing.T) {
	d, _, _, err := buildData(t, choiceTopo(t, true), pdf.ScopeChoices)
	if err != nil {
		t.Fatal(err)
	}
	if d.Scope != pdf.ScopeChoices || len(d.Choices) != 3 || len(d.Sectors) != 0 || len(d.Index) != 0 || d.Title != "Voies choisies" || d.Subtitle != "T" {
		t.Errorf("fascicule : scope %q, %d fiches, %d secteurs, titre %q / %q", d.Scope, len(d.Choices), len(d.Sectors), d.Title, d.Subtitle)
	}
	for _, c := range []struct {
		booklet bool
		want    string
	}{{true, "t-a-voies-choisies"}, {false, ""}} {
		tp, err := model.Load(choiceTopo(t, c.booklet))
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if tb := pdf.BookletTopo(tp, "a"); tb != nil {
			got = tb.FileBase()
		}
		if got != c.want || pdf.BookletTopo(tp, "inconnu") != nil {
			t.Errorf("booklet %v : %q, attendu %q", c.booklet, got, c.want)
		}
	}
}
