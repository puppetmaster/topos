package pdf_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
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

// Une demi-page dont la photo (portrait), réduite pour montrer tout le cadre, ne couvrirait pas sa boîte passe en
// pleine page, avant les demi-pages ; avec une photo paysage ou un cadre large, elle reste en demi-page.
func TestChoiceHalfPageSwitchesToFull(t *testing.T) {
	const sector = `name: X
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "1", name: Haute, grade: 6a, choice: { draws: 1, frame: [0.3, 0.05, 0.35, 0.9] }, line: { photo: main, points: [[0.45, 0.9], [0.45, 0.1]] } }
  - { num: "2", name: Large, grade: 6b, choice: { draws: 2, frame: [0.05, 0.3, 0.9, 0.4] }, line: { photo: main, points: [[0.2, 0.5], [0.8, 0.5]] } }
`
	for _, c := range []struct {
		w, h     int
		tallFull bool
	}{{30, 40, true}, {60, 40, false}} {
		dir := writeSites(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sector})
		img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sites/a/images/p.jpg"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		d, _, _, err := buildData(t, dir, "")
		if err != nil {
			t.Fatal(err)
		}
		full := map[string]bool{}
		for _, ch := range d.Choices {
			full[ch.Route.Name] = ch.Full
		}
		if full["Haute"] != c.tallFull || full["Large"] {
			t.Errorf("photo %d×%d : pleine page %v, attendu Haute=%v, Large=false", c.w, c.h, full, c.tallFull)
		}
		if c.tallFull && d.Choices[0].Route.Name != "Haute" {
			t.Errorf("la pleine page passe avant les demi-pages : %v", d.Choices[0].Route.Name)
		}
	}
}

// Une grande voie choisie passe ses longueurs (numéro, cotation, hauteur, nom) au gabarit de sa fiche ;
// une voie simple n'en a pas.
func TestPDFDataChoicePitches(t *testing.T) {
	sector := `name: X
orientation: Sud
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Grande
    choice: { draws: 2, why: Belle }
    pitches:
      - { grade: 5b, length: 30, name: Entrée }
      - { grade: 6a, length: 35, description: Dévers }
    line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] }
  - { num: "2", name: Simple, grade: 6b, choice: { draws: 1 }, line: { photo: main, points: [[0.5, 0.9], [0.5, 0.2]] } }
`
	dir := writeSites(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\n", "sites/a/site.yaml": "name: Alpha\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sector})
	d, _, _, err := buildData(t, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	var grande, simple *pdf.ChoiceSheet
	for i := range d.Choices {
		switch d.Choices[i].Route.Name {
		case "Grande":
			grande = &d.Choices[i]
		case "Simple":
			simple = &d.Choices[i]
		}
	}
	if grande == nil || simple == nil {
		t.Fatalf("fiches : %+v", d.Choices)
	}
	ps := grande.Route.Pitches
	if len(ps) != 2 || ps[0].N != "L1" || ps[0].Grade != "5b" || ps[0].Length != 30 || ps[0].Name != "Entrée" ||
		ps[1].N != "L2" || ps[1].Grade != "6a" || ps[1].Length != 35 || !strings.Contains(ps[1].Desc, "Dévers") || ps[0].Color == "" {
		t.Errorf("longueurs : %+v", ps)
	}
	if grande.Pitches != 2 || len(simple.Route.Pitches) != 0 {
		t.Errorf("grande %d, simple %+v", grande.Pitches, simple.Route.Pitches)
	}
	if d.Labels["choice_pitches_head"] != "Longueurs" {
		t.Errorf("libellé : %q", d.Labels["choice_pitches_head"])
	}
}
