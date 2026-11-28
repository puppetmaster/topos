package imgproc

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
)

// quantize réduit une image (alpha prémultiplié) à une palette de 256 couleurs au plus,
// transparence comprise (coupe médiane sur un histogramme à 5 bits par canal, puis
// diffusion d'erreur de Floyd-Steinberg). Pour les illustrations détourées : un dessin en
// aplats y perd l'essentiel du bruit de compression du JPEG d'origine, et le PNG est 3 à 4
// fois plus léger, sans différence visible.
func quantize(img *image.RGBA) *image.Paletted {
	type entry struct {
		c [4]int // couleur moyenne du seau (prémultipliée)
		n int
	}
	hist := map[uint32]*entry{}
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		k := uint32(pix[i]>>3)<<15 | uint32(pix[i+1]>>3)<<10 | uint32(pix[i+2]>>3)<<5 | uint32(pix[i+3]>>3)
		e := hist[k]
		if e == nil {
			e = &entry{}
			hist[k] = e
		}
		for ch := range 4 {
			e.c[ch] += int(pix[i+ch])
		}
		e.n++
	}
	entries := make([]entry, 0, len(hist))
	for _, e := range hist {
		for ch := range 4 {
			e.c[ch] /= e.n
		}
		entries = append(entries, *e)
	}
	// ordre stable (la carte n'en a pas) : même image, même palette
	slices.SortFunc(entries, func(a, b entry) int {
		for ch := range 4 {
			if d := a.c[ch] - b.c[ch]; d != 0 {
				return d
			}
		}
		return a.n - b.n
	})

	type box struct{ e []entry }
	spread := func(b box) (ch, r int) {
		for c := range 4 {
			lo, hi := 255, 0
			for _, e := range b.e {
				lo, hi = min(lo, e.c[c]), max(hi, e.c[c])
			}
			if hi-lo > r {
				ch, r = c, hi-lo
			}
		}
		return
	}
	weight := func(b box) int {
		n := 0
		for _, e := range b.e {
			n += e.n
		}
		return n
	}
	boxes := []box{{entries}}
	for len(boxes) < 255 {
		// boîte à couper : la plus « grande » (étendue × pixels)
		best, bestScore, bestCh := -1, 0, 0
		for i, b := range boxes {
			if len(b.e) < 2 {
				continue
			}
			ch, r := spread(b)
			if s := r * weight(b); s > bestScore {
				best, bestScore, bestCh = i, s, ch
			}
		}
		if best < 0 {
			break
		}
		b := boxes[best]
		slices.SortStableFunc(b.e, func(x, y entry) int { return x.c[bestCh] - y.c[bestCh] })
		half, acc, cut := weight(b)/2, 0, 1
		for i, e := range b.e {
			acc += e.n
			if acc >= half {
				cut = max(1, min(i+1, len(b.e)-1))
				break
			}
		}
		boxes[best] = box{b.e[:cut]}
		boxes = append(boxes, box{b.e[cut:]})
	}
	pal := color.Palette{color.RGBA{}} // 0 : transparent
	for _, b := range boxes {
		var s [4]int
		n := 0
		for _, e := range b.e {
			for ch := range 4 {
				s[ch] += e.c[ch] * e.n
			}
			n += e.n
		}
		if n == 0 {
			continue
		}
		c := color.RGBA{clamp8(s[0] / n), clamp8(s[1] / n), clamp8(s[2] / n), clamp8(s[3] / n)}
		c.R, c.G, c.B = min(c.R, c.A), min(c.G, c.A), min(c.B, c.A) // prémultiplié valide
		pal = append(pal, c)
	}
	out := image.NewPaletted(img.Bounds(), pal)
	draw.FloydSteinberg.Draw(out, img.Bounds(), img, img.Bounds().Min)
	// la diffusion d'erreur ne doit pas semer de points dans le fond transparent
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] == 0 {
				out.SetColorIndex(x, y, 0)
			}
		}
	}
	return out
}
