package imgproc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Détourage des illustrations (dessins sur fond blanc) pour le mode sombre du site : le
// blanc relié au bord de l'image devient transparent, avec un contour adouci (le liseré
// gris de l'anticrénelage est « décoloré » du blanc). Une photo, ou un dessin dont le bord
// n'est pas blanc, n'est pas détourée : Cutout renvoie ok=false.

const (
	cutoutVersion = 3
	// nearWhite : canal le plus sombre ≥ ce seuil et écart entre canaux ≤ nearWhiteChroma.
	nearWhite       = 232
	nearWhiteChroma = 24
	// minBorderWhite : part du bord qui doit être blanche ; minBackground : part de l'image
	// que le fond doit occuper.
	minBorderWhite = 0.7
	minBackground  = 0.08
	// minHole : part de l'image à partir de laquelle une zone blanche enfermée est du fond.
	minHole = 0.002
)

func cutKey(sum string, w int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "cut%d|%s|%d", cutoutVersion, sum, w))
	return hex.EncodeToString(h[:12]) + fmt.Sprintf("-%d.png", w)
}

// noCutKey : marqueur « cette image ne se détoure pas » (évite de la redécoder à chaque génération).
func noCutKey(sum string) string {
	h := sha256.Sum256(fmt.Appendf(nil, "nocut%d|%s", cutoutVersion, sum))
	return hex.EncodeToString(h[:12]) + "-nocut"
}

// Cutout produit les variantes détourées (PNG avec transparence) de src aux largeurs
// demandées, ou ok=false si l'image n'est pas un dessin sur fond blanc.
func (c *Cache) Cutout(src string, widths []int) (vs []Variant, ok bool, err error) {
	root, err := c.open()
	if err != nil {
		return nil, false, err
	}
	info, err := c.source(root, src)
	if err != nil {
		return nil, false, err
	}
	if hasVariant(root, noCutKey(info.Sum)) {
		return nil, false, nil
	}
	var steps []*step
	seen := map[int]bool{}
	for _, w := range widths {
		tw := min(w, info.W)
		if seen[tw] {
			continue
		}
		seen[tw] = true
		name := cutKey(info.Sum, w)
		s := &step{name: name, tw: tw, th: max(1, info.H*tw/info.W)}
		s.v = Variant{Path: filepath.Join(c.Dir, name), Width: s.tw, Height: s.th}
		s.have = hasVariant(root, name)
		steps = append(steps, s)
	}
	var missing []string
	for _, s := range steps {
		if !s.have {
			missing = append(missing, s.name)
		}
	}
	if len(missing) > 0 {
		err := c.flights.do(strings.Join(missing, "|"), func() error {
			return c.computeCutout(root, src, info, steps)
		})
		if err != nil {
			return nil, false, err
		}
		if hasVariant(root, noCutKey(info.Sum)) {
			return nil, false, nil
		}
	}
	out := make([]Variant, len(steps))
	for i, s := range steps {
		out[i] = s.v
	}
	return out, true, nil
}

func (c *Cache) computeCutout(root *os.Root, src string, info srcInfo, steps []*step) error {
	order := slices.Clone(steps)
	slices.SortStableFunc(order, func(a, b *step) int { return b.tw - a.tw })
	// source décodée + masque + image détourée (RGBA) + variantes
	release := memBudget.acquire(estimateCost(src, info, order) + int64(info.W)*int64(info.H)*5)
	defer release()
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	_ = f.Close() // lecture seule
	if err != nil {
		return fmt.Errorf("%s : %w", src, err)
	}
	cut, ok := CutoutImage(img)
	if !ok {
		w, err := safefs.Create(root, noCutKey(info.Sum), 0o644)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte("0")); err != nil {
			w.Abort()
			return err
		}
		return w.Commit()
	}
	var cur image.Image = cut
	for _, s := range order {
		if s.tw != cut.Bounds().Dx() {
			rgba := image.NewRGBA(image.Rect(0, 0, s.tw, s.th))
			scale(rgba, cur)
			cur = rgba
		}
		if s.have {
			continue
		}
		rgba, ok := cur.(*image.RGBA)
		if !ok {
			rgba = image.NewRGBA(cur.Bounds())
			draw.Draw(rgba, rgba.Bounds(), cur, cur.Bounds().Min, draw.Src)
		}
		if err := writePNG(root, s.name, quantize(rgba)); err != nil { // palette : 3 à 4 fois plus léger
			return err
		}
		s.have = true
	}
	return nil
}

func writePNG(root *os.Root, name string, img image.Image) error {
	w, err := safefs.Create(root, name, 0o644)
	if err != nil {
		return err
	}
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(w, img); err != nil {
		w.Abort()
		return err
	}
	return w.Commit()
}

// CutoutImage détoure img (voir Cutout) ; ok=false si ce n'est pas un dessin sur fond blanc.
// Le résultat est en alpha prémultiplié (image.RGBA), prêt à être réduit.
func CutoutImage(img image.Image) (*image.RGBA, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 3 || h < 3 {
		return nil, false
	}
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	px := func(x, y int) (r, g, bl, a uint8) {
		i := src.PixOffset(x, y)
		return src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3]
	}
	white := func(x, y int) bool {
		r, g, bl, a := px(x, y)
		lo, hi := min(r, g, bl), max(r, g, bl)
		return a == 255 && lo >= nearWhite && hi-lo <= nearWhiteChroma
	}

	// fond : blanc relié au bord (parcours en largeur, 4-voisinage)
	bg := make([]bool, w*h)
	queue := make([]int, 0, 2*(w+h))
	border, borderWhite := 0, 0
	seed := func(x, y int) {
		border++
		if white(x, y) {
			borderWhite++
			if i := y*w + x; !bg[i] {
				bg[i] = true
				queue = append(queue, i)
			}
		}
	}
	for x := range w {
		seed(x, 0)
		seed(x, h-1)
	}
	for y := 1; y < h-1; y++ {
		seed(0, y)
		seed(w-1, y)
	}
	if float64(borderWhite) < minBorderWhite*float64(border) {
		return nil, false
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		x, y := i%w, i/w
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			if j := ny*w + nx; !bg[j] && white(nx, ny) {
				bg[j] = true
				queue = append(queue, j)
			}
		}
	}
	n := 0
	for _, v := range bg {
		if v {
			n++
		}
	}
	if float64(n) < minBackground*float64(w*h) {
		return nil, false
	}
	// trous : zones blanches enfermées par le dessin (entre les jambes, sous un bras). Seules
	// les grandes le sont ; les petits blancs du dessin (yeux, reflets) restent.
	holeMin := int(minHole * float64(w*h))
	seen := make([]bool, w*h)
	var comp []int
	for start := range bg {
		if bg[start] || seen[start] || !white(start%w, start/w) {
			continue
		}
		comp = append(comp[:0], start)
		seen[start] = true
		for k := 0; k < len(comp); k++ {
			x, y := comp[k]%w, comp[k]/w
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || ny < 0 || nx >= w || ny >= h {
					continue
				}
				if j := ny*w + nx; !seen[j] && !bg[j] && white(nx, ny) {
					seen[j] = true
					comp = append(comp, j)
				}
			}
		}
		if len(comp) >= holeMin {
			for _, j := range comp {
				bg[j] = true
			}
		}
	}

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := y*w + x
			if bg[i] {
				continue // transparent
			}
			r, g, bl, a := px(x, y)
			if edge(bg, w, h, x, y) {
				// contour : le blanc est retiré du pixel (« couleur vers alpha »)
				alpha := 255 - int(min(r, g, bl)) // le canal le plus clair dit combien de blanc s'y mêle
				if alpha < 255 {
					if alpha <= 0 {
						continue
					}
					un := func(c uint8) uint8 { // (c - blanc·(1-α)) / α, sur 0-255
						v := (int(c) - (255 - alpha)) * 255 / alpha
						return clamp8(v)
					}
					r, g, bl, a = un(r), un(g), un(bl), clamp8(alpha*int(a)/255)
				}
			}
			out.Set(x, y, color.NRGBA{R: r, G: g, B: bl, A: a})
		}
	}
	return out, true
}

// edge : le pixel touche le fond (8-voisinage).
func edge(bg []bool, w, h, x, y int) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := x+dx, y+dy
			if (dx != 0 || dy != 0) && nx >= 0 && ny >= 0 && nx < w && ny < h && bg[ny*w+nx] {
				return true
			}
		}
	}
	return false
}

// clamp8 ramène v dans 0-255.
func clamp8(v int) uint8 { return uint8(max(0, min(255, v))) } //nolint:gosec // borné juste avant
