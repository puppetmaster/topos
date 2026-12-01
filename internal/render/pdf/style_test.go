package pdf_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// L'allure du thème (section pdf) arrive dans data.json, et le gabarit compile avec chaque
// variante embarquée et chaque style de titre et de pied de page ; une échelle plus petite
// ne donne jamais plus de pages.
func TestPDFStyles(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	pages := map[string]int{}
	for _, c := range []struct{ name, theme, local string }{
		{"default", "", ""},
		{"sobre", "sobre", ""},
		{"compact", "compact", ""},
		{"plain-none", "theme", "pdf: { titles: plain, footer: none, corners: 0, margin: 20 }\n"},
		{"band-number", "theme", "base: sobre\npdf: { titles: band, footer: number, scale: 1.25 }\n"},
	} {
		files := map[string]string{
			"topo.yaml":         "title: T\n" + map[bool]string{true: "theme: " + c.theme + "\n", false: ""}[c.theme != ""],
			"sites/a/site.yaml": "name: A\n", "sites/a/images/p.jpg": "",
			"sites/a/sectors/01-x.yaml": pdfSectorFor("X", "Aigle"), "sites/a/sectors/02-y.yaml": pdfSectorFor("Y", "Bison"),
		}
		if c.local != "" {
			files["theme/theme.yaml"] = c.local
		}
		dir := writeSites(t, files)
		topo, err := model.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		th, err := theme.Load(topo.Dir, topo.Theme, false)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
		out := filepath.Join(t.TempDir(), "pdf")
		rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}, TypstTimeout: 60 * time.Second, PreviewPPI: 10}
		rd := *rc
		rd.OutDir = filepath.Join(t.TempDir(), "data")
		d, err := pdf.BuildData(&rd)
		if err != nil {
			t.Fatal(err)
		}
		if d.Style != th.PDF {
			t.Errorf("%s : style %+v, attendu %+v", c.name, d.Style, th.PDF)
		}
		if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		pngs, _ := filepath.Glob(filepath.Join(out, "p-*.png"))
		pages[c.name] = len(pngs)
		_ = th.Close()
		_ = cache.Close()
		_ = os.RemoveAll(out)
	}
	if pages["compact"] > pages["default"] || pages["default"] == 0 {
		t.Errorf("pages : %v", pages)
	}
	t.Logf("pages : %v", pages)
}
