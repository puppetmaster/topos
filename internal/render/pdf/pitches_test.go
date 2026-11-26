package pdf_test

import (
	"strings"
	"testing"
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
	for _, l := range d.Sectors[0].Photos[0].Lines {
		for _, pl := range l.PitchLabels {
			labels = append(labels, pl.Text)
		}
	}
	if strings.Join(labels, ",") != "L1,L2,L3" {
		t.Errorf("étiquettes : %v", labels)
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
