package render_test

import (
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

const scaleSector = `name: A
photos:
  - { id: plain, file: ../images/p.jpg }
  - { id: scalar, file: ../images/p.jpg, text_scale: 0.5 }
  - { id: map, file: ../images/p.jpg, text_scale: { grade: 1.5, name: 1.2, badge: 0.8 } }
routes:
  - num: "1"
    name: Un
    grade: 6a
    line: { photo: plain, points: [[0.1, 0.9], [0.2, 0.2]], name: true, name_size: 1.5 }
  - num: "2"
    name: Deux
    grade: 7a
    line: { photo: scalar, points: [[0.3, 0.9], [0.4, 0.2]] }
  - num: "3"
    name: Trois
    grade: 5c
    line: { photo: map, points: [[0.6, 0.9], [0.7, 0.2]], name: true }
`

// scaleTopo construit un topo dont le thème (dossier th) fixe text.grade à 2.
func scaleTopo(t *testing.T) (*render.Context, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	for _, d := range []string{"sectors", "images", "th"} {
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
	for n, c := range map[string]string{
		"topo.yaml":         "title: T\ntheme: th\n",
		"th/theme.yaml":     "name: th\ntext:\n  grade: 2\n",
		"sectors/01-a.yaml": scaleSector,
	} {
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

func TestPhotoScalesCombineThemeAndPhoto(t *testing.T) {
	rc, _ := scaleTopo(t)
	ph := rc.Topo.Sites[0].Sectors[0].Photos
	for i, want := range []render.Scales{{Grade: 2, Name: 1, Badge: 1}, {Grade: 1, Name: 0.5, Badge: 0.5}, {Grade: 3, Name: 1.2, Badge: 0.8}} {
		// thème : grade 2, name 1, badge 1 ; photo : voir scaleSector
		got := render.PhotoScales(rc.Theme, &ph[i])
		if math.Abs(got.Grade-want.Grade) > 1e-9 || math.Abs(got.Name-want.Name) > 1e-9 || math.Abs(got.Badge-want.Badge) > 1e-9 {
			t.Errorf("photo %d : %+v, attendu %+v", i, got, want)
		}
	}
}

func TestLinesCarryEffectiveScales(t *testing.T) {
	rc, _ := scaleTopo(t)
	s := rc.Topo.Sites[0].Sectors[0]
	l := render.Lines(rc, s, &s.Photos[0])[0]
	if l.GradeScale != 2 || l.BadgeScale != 1 {
		t.Errorf("échelles = %v %v", l.GradeScale, l.BadgeScale)
	}
	// nom : thème 1 × photo 1 × voie 1,5
	if math.Abs(l.NameFactor-1.5) > 1e-9 || l.NameScale < 0.45*1.5 || l.NameScale > 1.5+1e-9 {
		t.Errorf("nom : facteur %v échelle %v", l.NameFactor, l.NameScale)
	}
	l = render.Lines(rc, s, &s.Photos[2])[0] // photo : name 1,2 ; pas de name_size
	if math.Abs(l.NameFactor-1.2) > 1e-9 {
		t.Errorf("facteur photo = %v", l.NameFactor)
	}
}

func TestPDFDataCarriesTextScale(t *testing.T) {
	rc, _ := scaleTopo(t)
	d, err := pdf.BuildData(rc)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(d)
	var back struct {
		Sectors []struct {
			Photos []struct {
				ID        string                               `json:"id"`
				TextScale struct{ Grade, Name, Badge float64 } `json:"text_scale"`
				Lines     []struct {
					NameSize   float64 `json:"name_size"`
					NameFactor float64 `json:"name_factor"`
				} `json:"lines"`
			} `json:"photos"`
		} `json:"sectors"`
	}
	if err := json.Unmarshal(js, &back); err != nil {
		t.Fatal(err)
	}
	ph := back.Sectors[0].Photos
	if ts := ph[0].TextScale; ts.Grade != 2 || ts.Name != 1 || ts.Badge != 1 {
		t.Errorf("photo plain : %+v", ts)
	}
	if ts := ph[2].TextScale; math.Abs(ts.Grade-3) > 1e-9 || math.Abs(ts.Name-1.2) > 1e-9 || math.Abs(ts.Badge-0.8) > 1e-9 {
		t.Errorf("photo map : %+v", ts)
	}
	// name_size = corps de base (réduction auto comprise), name_factor = facteur à appliquer
	l := ph[0].Lines[0]
	if math.Abs(l.NameFactor-1.5) > 1e-9 || l.NameSize <= 0 || l.NameSize > render.NameFontSize+1e-12 {
		t.Errorf("ligne : %+v", l)
	}
}

func TestSiteHasScaleVariables(t *testing.T) {
	rc, out := scaleTopo(t)
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "secteurs", "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for i, want := range []string{"--grade-scale:2;--badge-scale:1", "--grade-scale:1;--badge-scale:0.5", "--grade-scale:3;--badge-scale:0.8"} {
		parts := strings.Split(html, `<div class="photo-wrap`)
		if i+1 >= len(parts) || !strings.Contains(parts[i+1][:strings.Index(parts[i+1], ">")], want) {
			t.Errorf("photo %d : %q absent", i, want)
		}
	}
	css, _ := os.ReadFile(filepath.Join(out, "assets", "style.css"))
	if !strings.Contains(string(css), "var(--grade-scale") || !strings.Contains(string(css), "var(--badge-scale") {
		t.Error("style.css n'utilise pas les variables d'échelle")
	}
	if strings.Contains(html, "<script>") {
		t.Error("script en ligne")
	}
}
