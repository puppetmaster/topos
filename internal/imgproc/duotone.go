package imgproc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Duotone renvoie la variante v en deux tons : chaque pixel prend, selon sa luminance, une couleur
// entre dark (noir) et light (blanc), deux couleurs #rrggbb. Le résultat est gardé dans le cache.
func (c *Cache) Duotone(v Variant, dark, light string, quality int) (Variant, error) {
	d, err := parseHex(dark)
	if err != nil {
		return Variant{}, err
	}
	l, err := parseHex(light)
	if err != nil {
		return Variant{}, err
	}
	root, err := c.open()
	if err != nil {
		return Variant{}, err
	}
	h := sha256.Sum256(fmt.Appendf(nil, "duo%d|%s|%s|%s|%d", algoVersion, filepath.Base(v.Path), dark, light, quality))
	name := hex.EncodeToString(h[:12]) + fmt.Sprintf("-%d.jpg", v.Width)
	out := Variant{Path: filepath.Join(c.Dir, name), Width: v.Width, Height: v.Height}
	if hasVariant(root, name) {
		return out, nil
	}
	err = c.flights.do(name, func() error {
		if hasVariant(root, name) {
			return nil
		}
		img, err := readJPEG(root, filepath.Base(v.Path))
		if err != nil {
			return err
		}
		return writeJPEG(root, name, DuotoneImage(img, d, l), quality)
	})
	return out, err
}

// DuotoneImage : img en deux tons, de dark (pixels noirs) à light (pixels blancs).
func DuotoneImage(img image.Image, dark, light color.RGBA) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	var lut [256][3]uint8
	for i := range lut {
		t := float64(i) / 255
		mix := func(a, z uint8) uint8 { return uint8(float64(a) + (float64(z)-float64(a))*t + 0.5) } //nolint:gosec // entre a et z
		lut[i] = [3]uint8{mix(dark.R, light.R), mix(dark.G, light.G), mix(dark.B, light.B)}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			lum := (299*r + 587*g + 114*bl) / 1000 >> 8 // 0..255
			c := lut[min(lum, 255)]
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c[0], c[1], c[2], 255
		}
	}
	return out
}

func readJPEG(root *os.Root, name string) (image.Image, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // lecture seule
	return jpeg.Decode(f)
}

func parseHex(s string) (color.RGBA, error) {
	h := strings.TrimPrefix(s, "#")
	if len(h) != 6 {
		return color.RGBA{}, fmt.Errorf("couleur %q : #rrggbb attendu", s)
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("couleur %q : %w", s, err)
	}
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, nil //nolint:gosec // octets d'un nombre sur 24 bits
}

// Image lit la variante v dans le cache.
func (c *Cache) Image(v Variant) (image.Image, error) {
	root, err := c.open()
	if err != nil {
		return nil, err
	}
	return readJPEG(root, filepath.Base(v.Path))
}
