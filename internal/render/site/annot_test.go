package site

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Annotations sur la page d'un secteur : couleur et épaisseur d'un tracé, double flèche, relais posé hors des voies
// (symbole anbel-…, distinct de ceux des voies), zone teintée ou hachurée de sa couleur, légende.
func TestSectorAnnotMarkup(t *testing.T) {
	topo, err := model.Load(filepath.Join("..", "..", "..", "examples", "demo"))
	if err != nil {
		t.Fatal(err)
	}
	at := [2]float64{0.5, 0.5}
	z := [][2]float64{{0.6, 0.1}, {0.9, 0.1}, {0.9, 0.4}}
	s := topo.Sites[0].Sectors[0]
	s.Photos[0].Annotations = []model.Annotation{
		{Kind: model.AnnotPath, Style: model.StyleBoth, Color: "#2e7d32", Size: 2, Points: [][2]float64{{0.1, 0.5}, {0.3, 0.5}}},
		{Kind: model.AnnotPath, Style: model.StyleAbsei, Points: [][2]float64{{0.1, 0.2}, {0.1, 0.6}}},
		{Kind: model.AnnotPath, Style: model.StyleLink, Points: [][2]float64{{0.2, 0.2}, {0.4, 0.3}}},
		{Kind: model.AnnotPath, Style: model.StylePlain, Points: [][2]float64{{0.2, 0.6}, {0.4, 0.7}}, Text: "Vire"},
		{Kind: model.AnnotPicto, Picto: "sapin", At: &at},
		{Kind: model.AnnotBelay, Belay: "rappel", At: &at, Text: "2 × 30 m"},
		{Kind: model.AnnotZone, Points: z, Fill: model.FillTint, Color: "#1565c0", Text: "Pied glissant"},
		{Kind: model.AnnotZone, Points: z, Color: "#ff9800"},
		{Kind: model.AnnotText, At: &at, Text: "Sortie", Color: "#d40000"},
		{Kind: model.AnnotText, At: &at, Text: "Descente\npar le sentier", Font: "Kalam", Weight: "regular", Italic: true, Bg: model.BgOutline, Align: "left", Rotate: -12, Leader: &[2]float64{0.2, 0.8}},
		{Kind: model.AnnotText, At: &at, Text: "Police absente", Font: "Police Introuvable Zz"},
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	out := filepath.Join(t.TempDir(), "site")
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	var logs []string
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	if err := (Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", s.Slug+".html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		`class="annot-path s-double" style="--c:#2e7d32;--s:2"`,
		`class="annot-path s-rappel" style="--c:#1565c0;--s:1"`,
		`<use href="#anbel-rappel"/>`, `id="anbel-rappel"`, `aria-label="Rappel — 2 × 30 m"`,
		`fill="#1565c0" fill-opacity=".28"`,
		`class="annot-path s-linkup" style="--c:#8e24aa;--s:1"`, `<use href="#pic-sapin"/>`, `id="pic-sapin"`,
		`fill="url(#annot-hatch-ff9800)"`, `<pattern id="annot-hatch-ff9800"`,
		`--c:#d40000">Sortie</span>`,
		`class="annot-text bg-contour al-left rg it"`, `--r:-12deg;font-family:&#34;Kalam&#34;,var(--font-title)">Descente` + "\n" + `par le sentier</span>`,
		`<g class="annot-leader" style="--c:#111111"><path class="al-halo" d="M500.0`, `class="annot-text bg-etiquette al-center"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page sans %q", want)
		}
	}
	// légende : sur la page Légende seule, sans les précisions propres à la photo (gardées dans l'aria-label)
	lg, err := os.ReadFile(filepath.Join(out, "legende.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<use href="#bel-rappel"/></svg><span>Rappel</span>`, `<span>Zone</span>`, `<span>Linkup possible</span>`, `<span>Vire</span>`, `<pattern id="annot-hatch-ff9800"`} {
		if !strings.Contains(string(lg), want) {
			t.Errorf("legende.html sans %q", want)
		}
	}
	if strings.Contains(string(lg), "<span>Sapin</span>") || strings.Contains(string(lg), "Pied glissant") || strings.Contains(page, "annot-legend") {
		t.Error("précision de la photo dans la légende, ou légende sous la photo")
	}
	if n := strings.Count(page, `class="ap-arrow"`); n != 4 {
		t.Errorf("%d pointes, attendu 4 (double : 2, rappel : 1, linkup : 1)", n)
	}
	// police du thème : rien à publier ; police introuvable : signalée, texte dans la police des titres
	if !slices.ContainsFunc(logs, func(l string) bool { return strings.Contains(l, `"Police Introuvable Zz" introuvable`) }) {
		t.Errorf("police introuvable non signalée : %q", logs)
	}
	if css, _ := os.ReadFile(filepath.Join(out, "assets", "theme.css")); strings.Contains(string(css), "fonts/annot/") {
		t.Errorf("police du thème publiée en double")
	}
}
