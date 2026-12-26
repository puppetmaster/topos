package site

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestAccessGPX(t *testing.T) {
	sector := strings.Replace(sectorFor("X & Y"), "routes:", "foot: { lat: 47.09950, lon: 4.77750 }\nroutes:", 1)
	files := func(multi bool) map[string][]byte {
		tree := map[string]string{
			"topo.yaml": "format: 9\ntitle: T\nlang: fr\nlangs: [en]\n",
			"sites/a/site.yaml": "name: Alpha <1>\nparking: { lat: 47.09871, lon: 4.77632 }\n" +
				"trail: [[47.09871, 4.77632], [47.09900, 4.77650], [47.09950, 4.77750]]\n",
			"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sector,
		}
		if multi {
			tree["sites/b/site.yaml"] = "name: Bêta\nlocation: { lat: 1.5, lon: 2.5 }\n"
			tree["sites/b/images/p.jpg"], tree["sites/b/sectors/01-y.yaml"] = "", sectorFor("Y")
		}
		out, _ := renderDir(t, writeTree(t, tree))
		return fileList(t, out)
	}
	for _, c := range []struct {
		multi                  bool
		gpx, page, sector, ref string
	}{
		{true, "a/acces.gpx", "a/index.html", "a/x.html", "acces.gpx"},
		{false, "acces.gpx", "index.html", "secteurs/x.html", "../acces.gpx"},
	} {
		fs := files(c.multi)
		var d gpxDoc
		if err := xml.Unmarshal(fs[c.gpx], &d); err != nil {
			t.Fatalf("%s : %v", c.gpx, err)
		}
		if en := string(fs["en/"+c.gpx]); !strings.Contains(en, "Approach trail") || !strings.Contains(string(fs[c.gpx]), "Sentier d&#39;approche") {
			t.Error("un fichier par langue attendu")
		}
		if d.Name != "Alpha <1>" || len(d.Points) != 2 || d.Points[1].Name != "X & Y" || d.Points[1].Lat != "47.09950" ||
			len(d.Tracks) != 1 || len(d.Tracks[0].Points) != 3 {
			t.Errorf("gpx : %+v", d)
		}
		if p := string(fs[c.page]); !strings.Contains(p, `href="acces.gpx"`) || !strings.Contains(p, "<strong>130 m</strong>") {
			t.Errorf("%s : lien ou longueur du sentier absents", c.page)
		}
		p := string(fs[c.sector])
		for _, want := range []string{"Départ du secteur", `data-copy="47.09950, 4.77750"`, `href="` + c.ref + `"`, `<details class="access" data-access`} {
			if !strings.Contains(p, want) {
				t.Errorf("%s sans %q", c.sector, want)
			}
		}
		if !strings.Contains(string(fs["sw.js"]), `"`+c.gpx+`"`) {
			t.Error("GPX absent du mode hors ligne")
		}
		if c.multi && fs["b/acces.gpx"] != nil {
			t.Error("GPX pour un site sans accès")
		}
	}
}
