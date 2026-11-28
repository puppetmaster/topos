package imgproc

import (
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

// dessin : fond blanc, anneau noir épais (un grand trou blanc au centre), petit point
// blanc dans l'anneau (un « reflet »), pastille rouge.
func drawing() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	for y := range 200 {
		for x := range 200 {
			dx, dy := float64(x-100), float64(y-100)
			d := dx*dx + dy*dy
			c := color.NRGBA{255, 255, 255, 255}
			switch {
			case d < 30*30:
				// trou blanc enfermé (grand)
			case d < 70*70:
				c = color.NRGBA{20, 20, 20, 255}
			}
			if (x-100)*(x-100)+(y-50)*(y-50) < 9 { // petit reflet blanc dans l'anneau
				c = color.NRGBA{255, 255, 255, 255}
			}
			if x >= 10 && x < 20 && y >= 10 && y < 20 {
				c = color.NRGBA{220, 30, 30, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestCutoutImage(t *testing.T) {
	out, ok := CutoutImage(drawing())
	if !ok {
		t.Fatal("dessin sur fond blanc non détouré")
	}
	alpha := func(x, y int) uint8 { return out.RGBAAt(x, y).A }
	for _, c := range []struct {
		x, y int
		want uint8
		what string
	}{
		{2, 2, 0, "fond"},
		{100, 100, 0, "grand trou enfermé"},
		{100, 50, 255, "petit reflet blanc (gardé)"},
		{100, 40, 255, "trait"},
		{15, 15, 255, "pastille"},
	} {
		if got := alpha(c.x, c.y); got != c.want {
			t.Errorf("%s (%d,%d) : alpha %d, attendu %d", c.what, c.x, c.y, got, c.want)
		}
	}
	// une photo (bruit, bord non blanc) n'est pas détourée
	photo := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range photo.Pix {
		photo.Pix[i] = uint8(r.IntN(200))
		if i%4 == 3 {
			photo.Pix[i] = 255
		}
	}
	if _, ok := CutoutImage(photo); ok {
		t.Error("photo détourée")
	}
}

// Par le cache : PNG détourés aux largeurs demandées ; une photo est notée « sans
// détourage » et n'est plus décodée ensuite.
func TestCacheCutout(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "d.jpg")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, drawing(), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	vs, ok, err := c.Cutout(src, []int{100, 400})
	if err != nil || !ok || len(vs) != 2 || vs[0].Width != 100 || vs[1].Width != 200 || filepath.Ext(vs[0].Path) != ".png" {
		t.Fatalf("variantes : %+v %v %v", vs, ok, err)
	}
	if _, err := os.Stat(vs[0].Path); err != nil {
		t.Fatal(err)
	}
	pf, err := os.Create(filepath.Join(dir, "p.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	photo := image.NewNRGBA(image.Rect(0, 0, 50, 50))
	for i := range photo.Pix {
		photo.Pix[i] = 90
	}
	_ = jpeg.Encode(pf, photo, nil)
	_ = pf.Close()
	if _, ok, err := c.Cutout(pf.Name(), []int{100}); ok || err != nil {
		t.Errorf("photo : ok=%v err=%v", ok, err)
	}
	if _, ok, err := c.Cutout(pf.Name(), []int{100}); ok || err != nil {
		t.Errorf("photo (marqueur) : ok=%v err=%v", ok, err)
	}
}
