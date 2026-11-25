package render_test

import (
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

const overlaySector = `name: A
photos:
  - { id: full, file: ../images/p.jpg }
  - { id: badges, file: ../images/p.jpg, overlay: badges }
  - { id: none, file: ../images/p.jpg, overlay: none }
routes:
  - num: "1"
    name: Un
    grade: 6a
    line: { photo: full, points: [[0.1, 0.9], [0.2, 0.2]] }
  - num: "2"
    name: Deux
    grade: 7a
    line: { photo: badges, points: [[0.3, 0.9], [0.4, 0.2]] }
  - num: "3"
    name: Trois
    grade: 5c
    line: { photo: none, points: [[0.6, 0.9], [0.7, 0.2], [0.75, 0.1]], belays: [1] }
`

func overlayTopo(t *testing.T) (*render.Context, string) {
	t.Helper()
	return topoWith(t, overlaySector, "title: T\n")
}

// topoWith charge un topo temporaire (topo.yaml donné, un secteur « a » sur une photo p.jpg).
func topoWith(t *testing.T, sector, topoYAML string) (*render.Context, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	for _, d := range []string{"sectors", "images"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Create(filepath.Join(dir, "images", "p.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 80, 60)), nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	for n, c := range map[string]string{"topo.yaml": topoYAML, "sectors/01-a.yaml": sector} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	t.Cleanup(func() { _ = cache.Close() })
	out := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	return &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}, out
}

func TestPDFDataCarriesOverlay(t *testing.T) {
	rc, _ := overlayTopo(t)
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Sectors []struct {
			Photos []struct {
				ID      string `json:"id"`
				Overlay string `json:"overlay"`
				Lines   []any  `json:"lines"`
			} `json:"photos"`
		} `json:"sectors"`
	}
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range back.Sectors[0].Photos {
		got[p.ID] = p.Overlay
		if len(p.Lines) != 1 {
			t.Errorf("photo %s : %d tracés dans data.json (le gabarit décide de les dessiner)", p.ID, len(p.Lines))
		}
	}
	for id, want := range map[string]string{"full": "full", "badges": "badges", "none": "none"} {
		if got[id] != want {
			t.Errorf("overlay de %s = %q, attendu %q", id, got[id], want)
		}
	}
}

// wrap renvoie le HTML du <div class="photo-wrap…"> de la photo n (0-based).
func wrap(t *testing.T, html string, n int) (class, body string) {
	t.Helper()
	parts := strings.Split(html, `<div class="photo-wrap`)
	if n+1 >= len(parts) {
		t.Fatalf("photo %d introuvable", n)
	}
	p := parts[n+1]
	class = p[:strings.Index(p, `"`)]
	if end := strings.Index(p, "</figure>"); end >= 0 {
		p = p[:end]
	}
	return class, p
}

func TestSiteOverlayModes(t *testing.T) {
	rc, out := overlayTopo(t)
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for i, tc := range []struct {
		class              string
		route              string
		badge, line, grade bool
	}{
		{"", "voie-1", true, true, true},
		{" overlay-badges", "voie-2", true, true, true},
		{" overlay-none", "voie-3", true, true, true},
	} {
		class, body := wrap(t, html, i)
		if class != tc.class {
			t.Errorf("photo %d : classe %q, attendu %q", i, class, tc.class)
		}
		// les éléments sont émis dans tous les modes (CSS les masque)
		has := func(sub string) bool { return strings.Contains(body, sub) }
		if has(`class="badge"`) != tc.badge || has(`class="line"`) != tc.line || has(`class="grade-tag"`) != tc.grade || !has(`data-route="`+tc.route+`"`) {
			t.Errorf("photo %d : badge/ligne/cotation manquants :\n%s", i, body)
		}
	}
	if _, body := wrap(t, html, 2); !strings.Contains(body, `class="relay"`) {
		t.Error("relais absent du HTML de la photo none")
	}
	if !strings.Contains(html, `class="hint js-only"`) {
		t.Error("indication de survol absente alors qu'il y a des tracés")
	}
	css, err := os.ReadFile(filepath.Join(out, "assets", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\.overlay-none[^{]*\.line[^{]*\{[^}]*visibility:\s*hidden`).Match(css) ||
		!strings.Contains(string(css), ".photo-wrap.overlay-none .is-active") {
		t.Error("style.css ne masque pas / ne révèle pas les tracés overlay-none")
	}
	if strings.Contains(html, "<script>") {
		t.Error("script en ligne")
	}
}

func TestSiteNoHintWithoutLines(t *testing.T) {
	rc, out := overlayTopo(t)
	p := rc.Topo.Sites[0].Sectors[0]
	for _, r := range p.Routes {
		r.Line = nil
	}
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if strings.Contains(string(b), `class="hint`) {
		t.Error("indication affichée sans aucun tracé à révéler")
	}
}
