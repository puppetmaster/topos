package render_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
)

const drawnSector = `name: A
photos:
  - id: main
    file: ../images/p.jpg
    annotations:
      - {kind: path, points: [[0, 0.95], [1, 0.95]]}
      - {kind: text, at: [0.5, 0.1], text: Hauteur 40m, color: "#ff0000"}
    schema:
      - {kind: forest, points: [[0, 0.7], [1, 0.7], [1, 1], [0, 1]]}
      - {kind: corner, points: [[0.5, 0.1], [0.5, 0.6]]}
      - {kind: word, at: [0.4, 0.3], text: vire}
  - {id: nue, file: ../images/p.jpg, overlay: full}
routes:
  - num: "1"
    name: Un
    pitches: [{grade: 6a}, {grade: 7a}]
    line: {photo: main, points: [[0.3, 0.9], [0.3, 0.8], [0.3, 0.5], [0.3, 0.2]], belays: [2], label: [0.3, 0.93]}
`

// Style « Old school » : la falaise dessinée remplace la photo dans le PDF et sur le site, les voies partent de la
// lisière, les mots et les relais s'écrivent. Tout autre style garde la photo et les tracés tels quels.
func TestDrawingReplacesPhoto(t *testing.T) {
	for _, th := range []string{"default", "affiche", "schema"} {
		rc, _ := topoWith(t, drawnSector, "title: T\ntheme: "+th+"\n")
		s := rc.Topo.Sites[0].Sectors[0]
		p := &s.Photos[0]
		on := th == "schema"
		if render.HasDrawing(rc, p) != on {
			t.Fatalf("%s : HasDrawing %v", th, !on)
		}
		lv := render.Lines(rc, s, p)[0]
		if y := lv.Segs[0].P0.Y; (y < 0.75) != on || (!on && y != 0.9) {
			t.Errorf("%s : pied à %v", th, y)
		}
		if on && (lv.Label.Y > 0.76 || len(lv.Relays) != 2 || lv.Relays[0].Pos.Y != 0.5 || len(lv.PitchLabels) != 2) {
			t.Errorf("voie coupée : numéro %v, relais %v, longueurs %v", lv.Label, lv.Relays, lv.PitchLabels)
		}
		if pts := s.Routes[0].Line.Points; pts[0][1] != 0.9 {
			t.Errorf("%s : le tracé du topo a changé : %v", th, pts)
		}
		var texts []string
		for _, a := range render.PhotoAnnots(rc, s, p) {
			texts = append(texts, a.Kind+" "+a.Text+" "+a.Color)
		}
		want := []string{"path  ", "text Hauteur 40m #ff0000"}
		if on {
			want = []string{"text Hauteur 40m #111111", "text vire #111111", "text R1 #111111"}
		}
		if !slices.Equal(texts, want) {
			t.Errorf("%s : annotations %q", th, texts)
		}

		d, err := pdf.BuildData(rc)
		if err != nil {
			t.Fatal(err)
		}
		if f := d.Sectors[0].Photos[0].File; strings.HasSuffix(f, ".svg") != on {
			t.Errorf("%s : image du PDF %s", th, f)
		} else if b, err := os.ReadFile(filepath.Join(rc.OutDir, f)); err != nil || strings.HasPrefix(string(b), "<svg") != on {
			t.Errorf("%s : fichier %s (%v)", th, f, err)
		}

		rs := *rc
		rs.OutDir = filepath.Join(t.TempDir(), "site")
		if err := (site.Renderer{}).Render(context.Background(), &rs); err != nil {
			t.Fatal(err)
		}
		pages, _ := filepath.Glob(filepath.Join(rs.OutDir, "secteurs", "*.html"))
		b, err := os.ReadFile(pages[0])
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`src="\.\./(images/[^"]*-schema\.svg)"`).FindStringSubmatch(string(b))
		if (m != nil) != on {
			t.Errorf("%s : image de la page %v", th, m)
		}
		if (d.ListFont != "") != on || strings.Contains(string(b), `data-layout="typed"`) != on {
			t.Errorf("%s : liste des voies (police %q)", th, d.ListFont)
		}
		if on {
			if _, err := os.Stat(filepath.Join(rs.OutDir, m[1])); err != nil {
				t.Error(err)
			}
		}
	}
}

// Une photo sans dessin reste une photo avec le style « Old school ».
func TestDrawingOnlyWhenDrawn(t *testing.T) {
	rc, _ := topoWith(t, overlaySector, "title: T\ntheme: schema\n")
	s := rc.Topo.Sites[0].Sectors[0]
	if render.HasDrawing(rc, &s.Photos[0]) {
		t.Error("dessin trouvé sans schéma")
	}
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	if f := d.Sectors[0].Photos[0].File; !strings.HasSuffix(f, ".jpg") {
		t.Errorf("image %s", f)
	}
}
