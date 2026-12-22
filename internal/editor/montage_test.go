package editor

import (
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

func writeTestJPEG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

// TestMontageLayout : même hauteur pour toutes, marges égales, emplacements aux proportions des images.
func TestMontageLayout(t *testing.T) {
	w, h, place := montageLayout([][2]int{{400, 300}, {100, 200}, {300, 300}})
	if len(place) != 3 {
		t.Fatalf("%d emplacements", len(place))
	}
	m := place[0][0]
	if m <= 0 || place[0][1] != m || h != place[0][3]+2*m {
		t.Errorf("marges : %v, hauteur %d", place, h)
	}
	for i, want := range []float64{4.0 / 3, 0.5, 1} {
		if got := float64(place[i][2]) / float64(place[i][3]); math.Abs(got/want-1) > 0.01 {
			t.Errorf("photo %d : proportions %.3f, attendu %.3f", i, got, want)
		}
	}
	if place[1][0] != place[0][0]+place[0][2]+m || w != place[2][0]+place[2][2]+m {
		t.Errorf("enchaînement : %v, largeur %d", place, w)
	}
	// très large : la hauteur baisse pour tenir dans montageMaxW
	sizes := make([][2]int, 20)
	for i := range sizes {
		sizes[i] = [2]int{3000, 1000}
	}
	if w, _, _ := montageLayout(sizes); w > montageMaxW {
		t.Errorf("largeur %d > %d", w, montageMaxW)
	}
}

// TestMontage : un secteur à sous-secteurs sans photo d'ensemble reçoit une vue assemblée ; chaque
// photo de sous-secteur en devient un zoom ; refaire la vue réécrit le même fichier.
func TestMontage(t *testing.T) {
	s, dir := newTestServer(t)
	writeTestJPEG(t, filepath.Join(dir, "images", "g.jpg"), 300, 200, color.RGBA{200, 0, 0, 255})
	writeTestJPEG(t, filepath.Join(dir, "images", "d.jpg"), 100, 100, color.RGBA{0, 0, 200, 255})
	sec := `name: A
photos:
  - id: g
    file: ../images/g.jpg
    part: Gauche
  - id: d
    file: ../images/d.jpg
    part: Droite
routes:
  - num: "1"
    name: Une
    line: {photo: g, points: [[0.1, 0.9], [0.2, 0.1]]}
`
	secPath := filepath.Join(dir, "sectors", "01-a.yaml")
	if err := os.WriteFile(secPath, []byte(sec), 0o644); err != nil {
		t.Fatal(err)
	}
	v := getSector(t, s, "a")
	if w := do(s, "POST", "/api/sector/a/montage", nil, `{"mtime":"1"}`); w.Code != 409 {
		t.Errorf("mtime périmé : %d %s", w.Code, w.Body)
	}
	w := do(s, "POST", "/api/sector/a/montage", nil, `{"mtime":"`+itoa(v.MTime)+`"}`)
	if w.Code != 200 {
		t.Fatalf("montage : %d %s", w.Code, w.Body)
	}
	got, err := os.ReadFile(secPath)
	if err != nil {
		t.Fatal(err)
	}
	ys := string(got)
	for _, want := range []string{"id: a-ensemble", "file: ../images/a-ensemble.jpg", "zoom: {of: a-ensemble, rect: ["} {
		if !strings.Contains(ys, want) {
			t.Errorf("YAML sans %q :\n%s", want, ys)
		}
	}
	tp, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := tp.Sites[0].Sectors[0]
	if a.Photos[0].ID != "a-ensemble" || a.Photos[0].Part != "" {
		t.Fatalf("vue d'ensemble pas en tête : %+v", a.Photos[0])
	}
	if a.NeedsMontage() {
		t.Error("vue encore à faire après le montage")
	}
	if view, derived := a.RoutesOn("a-ensemble"); len(view) != 1 || len(derived) != 1 {
		t.Errorf("tracé non déduit sur la vue : %d voies, %d déduites", len(view), len(derived))
	}
	if zs := a.PartZones("a-ensemble"); len(zs) != 2 || zs[0].Part != "Gauche" || zs[1].Part != "Droite" {
		t.Errorf("cadres : %+v", zs)
	}
	ens := a.Photos[0]
	for _, p := range a.Photos[1:] {
		want := ens.Aspect() * p.Zoom.Rect[2] / p.Zoom.Rect[3]
		if r := p.Aspect() / want; r < 0.99 || r > 1.01 {
			t.Errorf("photo %s : proportions %.3f, cadre %.3f", p.ID, p.Aspect(), want)
		}
	}
	// une photo de plus dans un sous-secteur : la vue est à refaire, le même fichier est réécrit
	writeTestJPEG(t, filepath.Join(dir, "images", "d2.jpg"), 150, 100, color.RGBA{0, 200, 0, 255})
	v = getSector(t, s, "a")
	if _, err := model.AddPhoto(secPath, model.Photo{ID: "d2", File: "../images/d2.jpg", Part: "Droite"}, v.MTime); err != nil {
		t.Fatal(err)
	}
	s.invalidateLoad()
	tp, _ = model.Load(dir)
	if !tp.Sites[0].Sectors[0].NeedsMontage() {
		t.Error("nouvelle photo de sous-secteur : vue à refaire non signalée")
	}
	v = getSector(t, s, "a")
	if w := do(s, "POST", "/api/sector/a/montage", nil, `{"mtime":"`+itoa(v.MTime)+`"}`); w.Code != 200 {
		t.Fatalf("montage refait : %d %s", w.Code, w.Body)
	}
	tp, _ = model.Load(dir)
	a = tp.Sites[0].Sectors[0]
	if a.NeedsMontage() || len(a.Photos) != 4 || a.Photo("d2").Zoom == nil {
		t.Errorf("montage refait : %+v", a.Photos)
	}
	if _, err := os.Stat(filepath.Join(dir, "images", "a-ensemble-2.jpg")); err == nil {
		t.Error("montage refait dans un nouveau fichier")
	}
}

// TestMontageRefused : une vraie vue d'ensemble, ou aucun sous-secteur : pas de montage.
func TestMontageRefused(t *testing.T) {
	s, dir := newTestServer(t)
	writeTestJPEG(t, filepath.Join(dir, "images", "g.jpg"), 300, 200, color.RGBA{200, 0, 0, 255})
	for _, sec := range []string{
		"name: A\nphotos:\n  - {id: tout, file: ../images/g.jpg}\n  - {id: g, file: ../images/g.jpg, part: Gauche}\nroutes: []\n",
		"name: A\nphotos:\n  - {id: g, file: ../images/g.jpg}\nroutes: []\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte(sec), 0o644); err != nil {
			t.Fatal(err)
		}
		s.invalidateLoad()
		v := getSector(t, s, "a")
		if w := do(s, "POST", "/api/sector/a/montage", nil, `{"mtime":"`+itoa(v.MTime)+`"}`); w.Code != 400 {
			t.Errorf("%q : %d %s", sec, w.Code, w.Body)
		}
	}
}
