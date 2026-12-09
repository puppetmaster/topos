package imgproc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"testing"

	xdraw "golang.org/x/image/draw"
)

// testImages : une image de chaque type que les décodeurs produisent, au
// contenu aléatoire (le pire cas pour les arrondis).
func testImages(t *testing.T, w, h int, seed uint64) map[string]image.Image {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 1))
	r := image.Rect(0, 0, w, h)
	rgba, nrgba, gray := image.NewRGBA(r), image.NewNRGBA(r), image.NewGray(r)
	pal := image.NewPaletted(r, color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{200, 30, 60, 255}, color.NRGBA{10, 220, 90, 128}, color.Transparent})
	n64 := image.NewNRGBA64(r)
	for y := range h {
		for x := range w {
			a := uint8(rng.IntN(256))
			c := color.NRGBA{uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)), a}
			nrgba.SetNRGBA(x, y, c)
			rgba.Set(x, y, c)
			gray.SetGray(x, y, color.Gray{uint8(rng.IntN(256))})
			pal.SetColorIndex(x, y, uint8(rng.IntN(4)))
			n64.SetNRGBA64(x, y, color.NRGBA64{uint16(rng.IntN(65536)), uint16(rng.IntN(65536)), uint16(rng.IntN(65536)), uint16(rng.IntN(65536))})
		}
	}
	m := map[string]image.Image{"rgba": rgba, "nrgba": nrgba, "gray": gray, "paletted": pal, "nrgba64": n64}
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411} {
		yc := image.NewYCbCr(r, ratio)
		for i := range yc.Y {
			yc.Y[i] = uint8(rng.IntN(256))
		}
		for i := range yc.Cb {
			yc.Cb[i], yc.Cr[i] = uint8(rng.IntN(256)), uint8(rng.IntN(256))
		}
		m["ycbcr-"+ratio.String()] = yc
	}
	// un vrai JPEG décodé (YCbCr 4:2:0 du codec standard)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	j, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	m["jpeg"] = j
	return m
}

// Le redimensionnement en flux donne exactement les pixels de x/image/draw
// (les variantes déjà en cache restent valides).
func TestScaleMatchesXDraw(t *testing.T) {
	for _, sz := range []struct{ sw, sh, dw, dh int }{
		{97, 61, 40, 25}, {97, 61, 13, 9}, {200, 150, 199, 149}, {64, 48, 1, 1},
		{31, 77, 7, 18}, {50, 50, 50, 50}, {40, 30, 80, 60}, // même taille, agrandissement
	} {
		for name, src := range testImages(t, sz.sw, sz.sh, uint64(sz.sw*sz.dw)) {
			t.Run(fmt.Sprintf("%s-%dx%d-%dx%d", name, sz.sw, sz.sh, sz.dw, sz.dh), func(t *testing.T) {
				want := image.NewRGBA(image.Rect(0, 0, sz.dw, sz.dh))
				xdraw.CatmullRom.Scale(want, want.Bounds(), src, src.Bounds(), xdraw.Over, nil)
				got := image.NewRGBA(image.Rect(0, 0, sz.dw, sz.dh))
				scale(got, src)
				if !bytes.Equal(got.Pix, want.Pix) {
					for i := range got.Pix {
						if got.Pix[i] != want.Pix[i] {
							t.Fatalf("octet %d (pixel %d, %d) : %d, x/image : %d", i, i/4%sz.dw, i/4/sz.dw, got.Pix[i], want.Pix[i])
						}
					}
				}
			})
		}
	}
}

// La mémoire de scale ne dépend plus de la hauteur source × largeur cible.
func TestScaleMemory(t *testing.T) {
	src := image.NewYCbCr(image.Rect(0, 0, 4000, 3000), image.YCbCrSubsampleRatio420)
	dst := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	allocs := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			scale(dst, src)
		}
	})
	// x/image : 32 o × 1600 × 3000 = 154 Mo de tampon ; ici quelques Mo au plus
	if per := allocs.AllocedBytesPerOp(); per > 8<<20 {
		t.Errorf("scale alloue %d octets par appel", per)
	}
}
