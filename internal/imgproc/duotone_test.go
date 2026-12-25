package imgproc

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// Deux tons : le noir devient la couleur foncée, le blanc la claire, un gris le mélange ; le résultat va
// au cache (même fichier au second appel) ; une couleur invalide est refusée.
func TestDuotone(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 1))
	src.Set(0, 0, color.Black)
	src.Set(1, 0, color.White)
	src.Set(2, 0, color.Gray{128})
	dark, light := color.RGBA{0x1b, 0x2f, 0x4a, 255}, color.RGBA{0xf3, 0xef, 0xe4, 255}
	out := DuotoneImage(src, dark, light)
	if out.RGBAAt(0, 0) != dark || out.RGBAAt(1, 0) != light {
		t.Errorf("extrêmes : %v %v", out.RGBAAt(0, 0), out.RGBAAt(1, 0))
	}
	if g := out.RGBAAt(2, 0); g.R <= dark.R || g.R >= light.R || g.B <= dark.B || g.B >= light.B {
		t.Errorf("gris : %v", g)
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "p.jpg")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	big := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := range 40 {
		for y := range 30 {
			big.Set(x, y, color.RGBA{uint8(x * 6), 200, uint8(y * 8), 255})
		}
	}
	if err := jpeg.Encode(f, big, nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	vs, err := c.Variants(p, []int{40}, 85)
	if err != nil || len(vs) == 0 {
		t.Fatalf("variantes : %v %v", vs, err)
	}
	d1, err := c.Duotone(vs[0], "#1b2f4a", "#f3efe4", 85)
	if err != nil {
		t.Fatal(err)
	}
	if d1.Path == vs[0].Path || d1.Width != vs[0].Width || d1.Height != vs[0].Height {
		t.Errorf("variante : %+v (source %+v)", d1, vs[0])
	}
	st1, err := os.Stat(d1.Path)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := c.Duotone(vs[0], "#1b2f4a", "#f3efe4", 85)
	if st2, _ := os.Stat(d2.Path); err != nil || d2.Path != d1.Path || !st2.ModTime().Equal(st1.ModTime()) {
		t.Errorf("cache : %+v %v", d2, err)
	}
	if d3, _ := c.Duotone(vs[0], "#000000", "#ffffff", 85); d3.Path == d1.Path {
		t.Error("autres couleurs, même fichier")
	}
	if _, err := c.Duotone(vs[0], "noir", "#ffffff", 85); err == nil {
		t.Error("couleur invalide acceptée")
	}
}
