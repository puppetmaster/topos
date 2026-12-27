package pdf_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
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

// Toutes les sortes d'annotations passent par le gabarit Typst (relais, double flèche, rappel, zones teintée et
// en contour, textes à plusieurs lignes, police du thème, italique, contour, rotation, trait de rappel) ; data.json
// porte gras = faux explicitement (absent, le gabarit mettrait du gras).
func TestAnnotationsCompile(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	at, lead := [2]float64{0.5, 0.3}, [2]float64{0.3, 0.6}
	z := [][2]float64{{0.6, 0.1}, {0.9, 0.1}, {0.9, 0.4}}
	s := topo.Sites[0].Sectors[0]
	s.Photos[0].Annotations = []model.Annotation{
		{Kind: model.AnnotPath, Style: model.StyleBoth, Color: "#2e7d32", Size: 2, Points: [][2]float64{{0.1, 0.5}, {0.3, 0.5}}},
		{Kind: model.AnnotPath, Style: model.StyleAbsei, Points: [][2]float64{{0.1, 0.2}, {0.1, 0.6}}},
		{Kind: model.AnnotPath, Style: model.StyleLink, Points: [][2]float64{{0.2, 0.2}, {0.4, 0.3}}},
		{Kind: model.AnnotPath, Style: model.StylePlain, Points: [][2]float64{{0.2, 0.6}, {0.4, 0.7}}, Text: "Vire"},
		{Kind: model.AnnotPicto, Picto: "sapin", At: &at},
		{Kind: model.AnnotBelay, Belay: "rappel", At: &at, Text: "2 × 30 m"},
		{Kind: model.AnnotZone, Points: z, Fill: model.FillTint, Color: "#1565c0"},
		{Kind: model.AnnotZone, Points: z, Fill: model.FillOutline},
		{Kind: model.AnnotText, At: &at, Text: "Descente\npar le sentier", Font: "Open Sans", Weight: "regular", Italic: true, Align: "right", Leader: &lead},
		{Kind: model.AnnotText, At: &at, Text: "Dalle", Bg: model.BgOutline, Rotate: 20, Color: "#ffffff"},
		{Kind: model.AnnotText, At: &at, Text: "Sortie", Bg: model.BgNone},
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	out := filepath.Join(t.TempDir(), "out")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {},
		TypstTimeout: 2 * time.Minute, PDFScope: "sector:" + s.Slug, PreviewPPI: 30, NoSystemFonts: true}
	if err := (pdf.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(out, "p-*.png")); len(m) == 0 {
		t.Fatal("aucune page rendue")
	}
	b, err := os.ReadFile(filepath.Join(out, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		t.Fatal(err)
	}
	b = buf.Bytes()
	for _, want := range []string{`"kind":"belay","at":`, `"heads":[{"fill":`, `"style":"linkup"`, `"picto":"sapin"`, `"fill":"teinte"`, `"font":"Open Sans","bold":false,"italic":true`, `"leader":[0.3,0.6]`, `"rotate":20`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("data.json sans %s", want)
		}
	}
}
