package editor

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

// TestZoomCreate : un cadre tiré sur une photo crée une vue zoomée découpée (part, zoom), y déplace les
// tracés qui tiennent dans le cadre, et relève le format du topo.
func TestZoomCreate(t *testing.T) {
	s, dir := newTestServer(t)
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	for x := range 400 {
		for y := range 100 {
			img.Set(x, y, color.RGBA{uint8(x / 2), uint8(y), 0, 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, "images", "large.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	sec := `name: A
photos:
  - id: large
    file: ../images/large.jpg
    references:
      - file: ../images/large.jpg
        label: Calque
        transform: [0.25, 0.1, 0.5, 0]
routes:
  - num: "1"
    name: Dedans
    line: {photo: large, points: [[0.1, 0.9], [0.2, 0.1]]}
  - num: "2"
    name: Dehors
    line: {photo: large, points: [[0.8, 0.9], [0.9, 0.1]]}
`
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte(sec), 0o644); err != nil {
		t.Fatal(err)
	}
	v := getSector(t, s, "a")
	bad := []string{
		`{"mtime":"` + itoa(v.MTime) + `","photo":"large","rect":[0,0,0.5,1],"part":""}`,
		`{"mtime":"` + itoa(v.MTime) + `","photo":"nope","rect":[0,0,0.5,1],"part":"Gauche"}`,
		`{"mtime":"` + itoa(v.MTime) + `","photo":"large","rect":[0.8,0,0.5,1],"part":"Gauche"}`,
		`{"mtime":"1","photo":"large","rect":[0,0,0.5,1],"part":"Gauche"}`,
	}
	for _, b := range bad {
		if w := do(s, "POST", "/api/sector/a/zoom", nil, b); w.Code < 400 {
			t.Errorf("%s accepté : %d", b, w.Code)
		}
	}
	w := do(s, "POST", "/api/sector/a/zoom", nil, `{"mtime":"`+itoa(v.MTime)+`","photo":"large","rect":[0,0,0.5024,1],"part":"Gauche"}`)
	if w.Code != 200 {
		t.Fatalf("zoom : %d %s", w.Code, w.Body)
	}
	got, err := os.ReadFile(filepath.Join(dir, "sectors", "01-a.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	ys := string(got)
	for _, want := range []string{"part: Gauche", "zoom: {of: large, rect: [0, 0, 0.5025, 1]}", "file: ../images/a-gauche.jpg", "label: Calque", "transform: [0.4975, 0.1, 0.995, 0.0]"} {
		if !strings.Contains(ys, want) {
			t.Errorf("YAML sans %q :\n%s", want, ys)
		}
	}
	zf, err := os.Open(filepath.Join(dir, "images", "a-gauche.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(zf)
	_ = zf.Close()
	if err != nil || cfg.Width != 201 || cfg.Height != 100 {
		t.Errorf("découpe : %v %dx%d, attendu 201x100", err, cfg.Width, cfg.Height)
	}
	tp, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if tp.Format < model.FormatZoom {
		t.Errorf("format du topo : %d", tp.Format)
	}
	a := tp.Sites[0].Sectors[0]
	if a.Routes[0].Line == nil || a.Routes[0].Line.Photo == "large" {
		t.Errorf("voie 1 non déplacée : %+v", a.Routes[0].Line)
	}
	if a.Routes[1].Line == nil || a.Routes[1].Line.Photo != "large" {
		t.Errorf("voie 2 déplacée : %+v", a.Routes[1].Line)
	}
	if view, derived := a.RoutesOn("large"); len(view) != 2 || len(derived) != 1 {
		t.Errorf("vue d'ensemble : %d voies, %d déduites", len(view), len(derived))
	}
	nv := getSector(t, s, "a")
	if len(nv.Photos) != 2 || nv.Photos[1].Zoom == nil || nv.Photos[1].Zoom.Of != "large" {
		t.Errorf("JSON : photos %+v", nv.Photos)
	}
}
