package pdf_test

import (
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render/pdf"
)

const gvPDFSector = `name: X
photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - num: "1"
    name: Grande
    pitches:
      - { grade: 5c, length: 30, bolts: 9 }
      - { grade: 6b, length: 35, bolts: 11, name: Pilier, description: "Beau **pilier**." }
      - { grade: 6a, length: 25 }
    line:
      photo: main
      points: [[0.2, 0.9], [0.2, 0.7], [0.2, 0.5], [0.2, 0.3], [0.2, 0.1]]
      belays: [1, 3]
  - num: "2"
    name: Simple
    grade: 6a
    length: 20
    line: { photo: main, points: [[0.6, 0.9], [0.6, 0.1]] }
`

func gvPDFFiles(theme string) map[string]string {
	f := map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": gvPDFSector,
	}
	if theme != "" {
		f["topo.yaml"] = "title: T\ntheme: th\n"
		f["th/theme.yaml"] = theme
	}
	return f
}

func TestPDFDataGrandeVoie(t *testing.T) {
	d, js, _, err := buildData(t, writeSites(t, gvPDFFiles("")), "")
	if err != nil {
		t.Fatal(err)
	}
	rs := d.Sectors[0].Routes
	g := rs[0]
	// cotation et longueur calculées (non stockées) : maximum des longueurs, somme des mètres
	if g.Grade != "6b" || g.Meta != "90 m" || g.Band != "6" {
		t.Errorf("valeurs calculées : %q %q %q", g.Grade, g.Meta, g.Band)
	}
	if len(g.Pitches) != 3 || g.Pitches[0].N != "L1" || g.Pitches[1].Grade != "6b" || g.Pitches[1].Bolts != 11 || g.Pitches[1].Name != "Pilier" ||
		!strings.Contains(g.Pitches[1].Desc, "#strong[pilier]") || g.Pitches[0].Color == "" || g.Pitches[0].Color == g.Pitches[1].Color {
		t.Errorf("tableau : %+v", g.Pitches)
	}
	if len(rs[1].Pitches) != 0 || rs[1].Meta != "20 m" {
		t.Errorf("voie simple : %+v %q", rs[1].Pitches, rs[1].Meta)
	}
	var labels []string
	lines := d.Sectors[0].Photos[0].Lines
	for _, pl := range lines[0].PitchLabels {
		labels = append(labels, pl.Text+" "+pl.Grade)
	}
	if strings.Join(labels, ",") != "L1 5c,L2 6b,L3 6a" {
		t.Errorf("étiquettes : %v", labels)
	}
	// une étiquette par longueur, à la couleur de sa cotation ; plus de cotation globale
	pl := lines[0].PitchLabels
	if pl[0].Color == "" || pl[0].Color == pl[1].Color {
		t.Errorf("couleurs des étiquettes : %q %q", pl[0].Color, pl[1].Color)
	}
	if lines[0].Grade != "" || lines[1].Grade != "6a" || len(lines[1].PitchLabels) != 0 {
		t.Errorf("cotations de tracé : %q %q", lines[0].Grade, lines[1].Grade)
	}
	// tracé en morceaux, un par longueur, chacun à la couleur de sa cotation ; la voie simple reste d'un trait
	pcs := lines[0].Pieces
	if len(pcs) != 3 || pcs[0].Color != pl[0].Color || pcs[1].Color != pl[1].Color || pcs[2].Color != pl[2].Color || pcs[0].Color == pcs[1].Color {
		t.Errorf("morceaux : %+v", pcs)
	}
	n := 0
	for _, p := range pcs {
		n += len(p.Segs)
	}
	if n != len(lines[0].Segs) || len(lines[1].Pieces) != 0 {
		t.Errorf("segments des morceaux : %d sur %d ; voie simple : %d", n, len(lines[0].Segs), len(lines[1].Pieces))
	}
	// halo du thème dans data.json, entrée « Grande voie » dans la légende du document
	if d.PitchHalo == nil || d.PitchHalo.Color != "#1c1c1c" || d.PitchHalo.Width != 2.3 || d.PitchHalo.Opacity != 0.9 {
		t.Errorf("halo : %+v", d.PitchHalo)
	}
	if lg := d.Legend; !hasHalo(lg) || lg[len(lg)-1].Label != "Grande voie" {
		t.Errorf("légende : %+v", lg)
	}
	if !strings.Contains(string(js), `"pitch_labels"`) || !strings.Contains(string(js), `"pitches"`) {
		t.Error("data.json sans pitches ni pitch_labels")
	}
}

func TestPDFDataPitchLabelsOption(t *testing.T) {
	d, js, _, err := buildData(t, writeSites(t, gvPDFFiles("name: th\npitches:\n  labels: false\n")), "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(js), "pitch_labels") {
		t.Error("étiquettes présentes malgré pitches.labels: false")
	}
	if len(d.Sectors[0].Routes[0].Pitches) != 3 {
		t.Error("le tableau doit rester affiché")
	}
	if strings.Contains(string(js), `"pieces"`) || d.PitchHalo == nil || hasHalo(d.Legend) {
		t.Error("voie simple : ni morceaux ni légende du halo")
	}
	// comme une voie simple : cotation effective (max des longueurs), aucune étiquette L
	if g := d.Sectors[0].Photos[0].Lines[0].Grade; g != "6b" {
		t.Errorf("cotation de la voie = %q, attendu 6b", g)
	}
}

func TestPDFDataWithoutPitchesIsUnchanged(t *testing.T) {
	_, js, _, err := buildData(t, writeSites(t, warnPDFFiles("", "", "")), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`"pitches"`, "pitch_labels"} {
		if strings.Contains(string(js), bad) {
			t.Errorf("data.json contient %q sans grande voie", bad)
		}
	}
}

func TestPDFDataPitchHaloOff(t *testing.T) {
	d, js, _, err := buildData(t, writeSites(t, gvPDFFiles("name: th\npitches:\n  halo:\n    width: 0\n")), "")
	if err != nil {
		t.Fatal(err)
	}
	if d.PitchHalo != nil || strings.Contains(string(js), "pitch_halo") || hasHalo(d.Legend) {
		t.Error("halo présent malgré width: 0")
	}
	// les morceaux colorés restent
	if len(d.Sectors[0].Photos[0].Lines[0].Pieces) != 3 {
		t.Error("morceaux colorés attendus sans halo")
	}
}

// hasHalo : la légende du document a l'entrée « Grande voie ».
func hasHalo(lg []pdf.AnnotLegendItem) bool {
	for _, e := range lg {
		if e.Kind == "halo" {
			return true
		}
	}
	return false
}
