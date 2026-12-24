package pdf_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

func warnPDFFiles(site, sector, route string) map[string]string {
	return map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: Alpha\n" + site,
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": "name: X\n" + sector + `photos:
  - { id: main, file: ../images/p.jpg }
routes:
  - { num: "11", name: Un, grade: 6a, ` + route + `line: { photo: main, points: [[0.2, 0.9], [0.3, 0.2]] } }
  - { num: "12", name: Deux, grade: 6b, ` + route + `line: { photo: main, points: [[0.5, 0.9], [0.5, 0.2]] } }
  - { num: "13", name: Trois, grade: 6c }
`,
		"sites/b/site.yaml": "name: Bêta\n", "sites/b/images/p.jpg": "", "sites/b/sectors/01-y.yaml": pdfSectorFor("Y", "Zèbre"),
	}
}

func TestPDFDataWarnings(t *testing.T) {
	d, js, _, err := buildData(t, writeSites(t, warnPDFFiles("warning: Falaise **fermée**.\n", "warning: Secteur interdit.\n", "warning: \"Escalade interdite du 15/02 au 15/06.\", ")), "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Colors["warning"] != "#b3001b" || d.Labels["warning"] != "Attention" {
		t.Errorf("couleur et libellé : %v %v", d.Colors["warning"], d.Labels["warning"])
	}
	x, y := d.Sectors[0], d.Sectors[1]
	// le secteur de Bêta ne porte rien : ni bandeau ni symbole
	if len(x.Warnings) != 3 || !x.Warn || y.Warn || len(y.Warnings) != 0 {
		t.Fatalf("avertissements : %+v / %+v", x.Warnings, y.Warnings)
	}
	if x.Warnings[0].Scope != "site" || !strings.Contains(x.Warnings[0].Text, "#strong[fermée]") {
		t.Errorf("texte du site converti en Typst : %q", x.Warnings[0].Text)
	}
	if w := x.Warnings[2]; w.Scope != "route" || w.Prefix != "Voies 11, 12" || w.Text != "Escalade interdite du 15/02 au 15/06." {
		t.Errorf("voies regroupées : %+v", w)
	}
	// la voie 13 n'est touchée que par le site et le secteur : leur bandeau suffit, pas de symbole
	if !x.Routes[0].Warn || x.Routes[0].WarnText == "" || x.Routes[2].Warn || x.Routes[2].WarnText != "" {
		t.Errorf("voies : %+v", x.Routes)
	}
	for _, ph := range x.Photos {
		for _, l := range ph.Lines {
			if !l.Warn || l.WarnSide == "" {
				t.Errorf("tracé %s sans marque", l.Num)
			}
		}
	}
	if !d.Sites[0].Warn || len(d.Sites[0].Warnings) != 1 || d.Sites[1].Warn {
		t.Errorf("sites : %+v", d.Sites)
	}
	// l'index des voies, loin du bandeau : toutes les voies concernées gardent le symbole
	if !d.Index[0].Warn || !d.Index[2].Warn {
		t.Errorf("index : %+v", d.Index)
	}
	if !strings.Contains(string(js), `"warn_side"`) {
		t.Error("data.json sans warn_side")
	}
}

// Interdiction du secteur seul : le bandeau, aucun sens interdit sur les pastilles ni dans la liste.
func TestPDFDataSectorWarningNoRouteMarks(t *testing.T) {
	d, _, _, err := buildData(t, writeSites(t, warnPDFFiles("", "warning: Secteur interdit.\n", "")), "")
	if err != nil {
		t.Fatal(err)
	}
	x := d.Sectors[0]
	if !x.Warn || len(x.Warnings) != 1 {
		t.Fatalf("bandeau : %+v", x.Warnings)
	}
	for _, r := range x.Routes {
		if r.Warn {
			t.Errorf("voie %s marquée", r.Num)
		}
	}
	for _, ph := range x.Photos {
		for _, l := range ph.Lines {
			if l.Warn || l.WarnSide != "" {
				t.Errorf("pastille %s marquée", l.Num)
			}
		}
	}
	if !d.Index[0].Warn {
		t.Errorf("index : %+v", d.Index)
	}
}

func TestPDFDataWithoutWarningIsUnchanged(t *testing.T) {
	_, js, _, err := buildData(t, writeSites(t, warnPDFFiles("", "", "")), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"warn", `"warning"`, "Attention"} {
		if strings.Contains(string(js), bad) {
			t.Errorf("data.json contient %q sans avertissement", bad)
		}
	}
}

func TestPDFDataSingleSiteWarning(t *testing.T) {
	files := warnPDFFiles("warning: Site fermé.\n", "", "")
	delete(files, "sites/b/site.yaml")
	delete(files, "sites/b/images/p.jpg")
	delete(files, "sites/b/sectors/01-y.yaml")
	d, _, _, err := buildData(t, writeSites(t, files), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Warnings) != 1 || d.Warnings[0].Text != "Site fermé." || len(d.Sites) != 0 {
		t.Errorf("présentation : %+v", d.Warnings)
	}
	if len(d.Sectors[0].Warnings) != 1 {
		t.Errorf("secteur : %+v", d.Sectors[0].Warnings)
	}
}

// Le gabarit Typst compile les trois niveaux d'avertissement, en A4 et en A5
// portrait, sans changer le nombre de pages d'un topo sans avertissement.
func TestPDFRendersWarnings(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	pages := func(files map[string]string, paper string) int {
		files["topo.yaml"] = "title: T\npdf: { paper: " + paper + ", orientation: portrait }\n"
		topo, err := model.Load(writeSites(t, files))
		if err != nil {
			t.Fatal(err)
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = th.Close() }()
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		defer func() { _ = cache.Close() }()
		out := filepath.Join(t.TempDir(), "pdf")
		rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 30}
		if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
			t.Fatal(err)
		}
		p, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
		return len(p)
	}
	for _, paper := range []string{"a4", "a5"} {
		with := pages(warnPDFFiles("warning: Falaise **fermée**.\n", "warning: Secteur interdit.\n", "warning: \"Escalade interdite.\", "), paper)
		without := pages(warnPDFFiles("", "", ""), paper)
		if with < without || with > without+4 {
			t.Errorf("%s : %d pages avec avertissement, %d sans", paper, with, without)
		}
	}
}
