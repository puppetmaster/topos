package imgproc

import (
	"image"
	"math"
)

// Redimensionnement Catmull-Rom « en flux ». Le calcul est celui de
// golang.org/x/image/draw (CatmullRom.Scale, opération Over sur une image
// vide) au bit près : mêmes poids, mêmes conversions de couleurs, mêmes
// arrondis, et les conversions float64 explicites empêchent la fusion en FMA
// comme dans x/image. Les variantes déjà en cache restent donc valides.
//
// Seule différence : x/image passe d'abord toute l'image dans un tampon
// intermédiaire de largeur cible × hauteur source × 32 octets (163 Mo pour
// réduire une photo de 17 Mpx à 1 500 px de large, 520 Mo à 4 000 px), de
// quoi faire tuer le processus sur un téléphone. Ici, seules les quelques
// lignes réduites horizontalement dont le noyau vertical a besoin sont
// gardées, dans un anneau : quelques centaines de Ko.

type contrib struct {
	coord  int
	weight float64
}

type source struct {
	i, j                               int // contribs[i:j]
	invTotalWeight, invTotalWeightFFFF float64
}

type distrib struct {
	sources  []source
	contribs []contrib
}

const catmullRomSupport = 2

func catmullRom(t float64) float64 {
	if t < 1 {
		return (1.5*t-2.5)*t*t + 1
	}
	return ((-0.5*t+2.5)*t-4)*t + 2
}

// newDistrib : contributions des sw colonnes (ou lignes) source à chacune des
// dw colonnes cible (même calcul que x/image/draw).
func newDistrib(dw, sw int) distrib {
	scale := float64(sw) / float64(dw)
	halfWidth, argScale := float64(catmullRomSupport), 1.0
	if scale > 1 { // réduction : le noyau s'élargit pour voir chaque pixel source
		halfWidth *= scale
		argScale = 1 / scale
	}
	type span struct {
		i, j   int
		center float64
	}
	spans := make([]span, dw)
	n := 0
	for x := range spans {
		center := float64((float64(x)+0.5)*scale) - 0.5
		i := max(int(math.Floor(center-halfWidth)), 0)
		j := int(math.Ceil(center + halfWidth))
		if j > sw {
			j = max(sw, i)
		}
		spans[x] = span{i, j, center}
		n += j - i
	}
	d := distrib{sources: make([]source, dw), contribs: make([]contrib, 0, n)}
	for k, b := range spans {
		total := 0.0
		l := len(d.contribs)
		for coord := b.i; coord < b.j; coord++ {
			t := math.Abs((b.center - float64(coord)) * argScale)
			if t >= catmullRomSupport {
				continue
			}
			w := catmullRom(t)
			if w == 0 {
				continue
			}
			total += w
			d.contribs = append(d.contribs, contrib{coord, w})
		}
		total = 1 / total
		d.sources[k] = source{i: l, j: len(d.contribs), invTotalWeight: total, invTotalWeightFFFF: total / 0xffff}
	}
	return d
}

// rowReader remplit row (4 × largeur valeurs) avec la ligne y de l'image, en
// composantes 16 bits prémultipliées. opaque : l'alpha n'est pas lu (x/image le
// tient alors pour 1 exactement : Gray et YCbCr usuels).
type rowReader struct {
	read   func(y int, row []float64)
	opaque bool
}

func newRowReader(src image.Image) rowReader {
	b := src.Bounds()
	switch s := src.(type) {
	case *image.Gray:
		return rowReader{opaque: true, read: func(y int, row []float64) {
			pi := (y - s.Rect.Min.Y) * s.Stride
			for x := range b.Dx() {
				v := float64(uint32(s.Pix[pi+x]) * 0x101)
				row[x*4+0], row[x*4+1], row[x*4+2] = v, v, v
			}
		}}
	case *image.RGBA:
		return rowReader{read: func(y int, row []float64) {
			pix := s.Pix[(y-s.Rect.Min.Y)*s.Stride:]
			for k := range b.Dx() * 4 {
				row[k] = float64(uint32(pix[k]) * 0x101)
			}
		}}
	case *image.NRGBA:
		return rowReader{read: func(y int, row []float64) {
			pix := s.Pix[(y-s.Rect.Min.Y)*s.Stride:]
			for x := range b.Dx() {
				p := pix[x*4 : x*4+4 : x*4+4]
				pa := uint32(p[3]) * 0x101
				row[x*4+0] = float64(uint32(p[0]) * pa / 0xff)
				row[x*4+1] = float64(uint32(p[1]) * pa / 0xff)
				row[x*4+2] = float64(uint32(p[2]) * pa / 0xff)
				row[x*4+3] = float64(pa)
			}
		}}
	case *image.YCbCr:
		switch s.SubsampleRatio {
		case image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
			image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440:
			return rowReader{opaque: true, read: func(y int, row []float64) {
				for x := range b.Dx() {
					sx := b.Min.X + x
					pyy := int(s.Y[s.YOffset(sx, y)]) * 0x10101
					pj := s.COffset(sx, y)
					pcb, pcr := int(s.Cb[pj])-128, int(s.Cr[pj])-128
					row[x*4+0] = float64(clamp16((pyy + 91881*pcr) >> 8))
					row[x*4+1] = float64(clamp16((pyy - 22554*pcb - 46802*pcr) >> 8))
					row[x*4+2] = float64(clamp16((pyy + 116130*pcb) >> 8))
				}
			}}
		}
		return genericRows(src)
	case image.RGBA64Image:
		return rowReader{read: func(y int, row []float64) {
			for x := range b.Dx() {
				p := s.RGBA64At(b.Min.X+x, y)
				row[x*4+0], row[x*4+1], row[x*4+2], row[x*4+3] = float64(p.R), float64(p.G), float64(p.B), float64(p.A)
			}
		}}
	}
	return genericRows(src)
}

func genericRows(src image.Image) rowReader {
	b := src.Bounds()
	return rowReader{read: func(y int, row []float64) {
		for x := range b.Dx() {
			r, g, bl, a := src.At(b.Min.X+x, y).RGBA()
			row[x*4+0], row[x*4+1], row[x*4+2], row[x*4+3] = float64(r), float64(g), float64(bl), float64(a)
		}
	}}
}

func clamp16(v int) uint32 {
	return uint32(min(max(v, 0), 0xffff)) //nolint:gosec // borné
}

// ftou : comme x/image/draw, [0, 1] -> [0, 0xffff] arrondi et borné.
func ftou(f float64) uint32 {
	i := int32(float64(0xffff*f) + 0.5)
	return uint32(min(max(i, 0), 0xffff)) //nolint:gosec // borné
}

// scale redimensionne src dans dst (Catmull-Rom), à mémoire quasi constante.
func scale(dst *image.RGBA, src image.Image) {
	sb := src.Bounds()
	dw, dh, sw, sh := dst.Rect.Dx(), dst.Rect.Dy(), sb.Dx(), sb.Dy()
	if dw <= 0 || dh <= 0 || sw <= 0 || sh <= 0 {
		return
	}
	hz, vt := newDistrib(dw, sw), newDistrib(dh, sh)

	// Lignes source qu'une ligne cible peut demander à la fois : taille de l'anneau.
	ringN := 1
	for _, s := range vt.sources {
		if s.j > s.i {
			ringN = max(ringN, vt.contribs[s.j-1].coord-vt.contribs[s.i].coord+1)
		}
	}
	ring := make([][]float64, ringN)
	for i := range ring {
		ring[i] = make([]float64, dw*4)
	}
	rr := newRowReader(src)
	row := make([]float64, sw*4)

	// horizontal : ligne source y -> ligne de largeur dw dans l'anneau
	horizontal := func(y int) {
		rr.read(sb.Min.Y+y, row)
		out := ring[y%ringN]
		for x, s := range hz.sources {
			var pr, pg, pb, pa float64
			if rr.opaque {
				for _, c := range hz.contribs[s.i:s.j] {
					p := row[c.coord*4 : c.coord*4+3 : c.coord*4+3]
					pr += float64(p[0] * c.weight)
					pg += float64(p[1] * c.weight)
					pb += float64(p[2] * c.weight)
				}
				pa = 1
			} else {
				for _, c := range hz.contribs[s.i:s.j] {
					p := row[c.coord*4 : c.coord*4+4 : c.coord*4+4]
					pr += float64(p[0] * c.weight)
					pg += float64(p[1] * c.weight)
					pb += float64(p[2] * c.weight)
					pa += float64(p[3] * c.weight)
				}
				pa *= s.invTotalWeightFFFF
			}
			o := out[x*4 : x*4+4 : x*4+4]
			o[0], o[1], o[2], o[3] = pr*s.invTotalWeightFFFF, pg*s.invTotalWeightFFFF, pb*s.invTotalWeightFFFF, pa
		}
	}

	done := -1 // dernière ligne source passée à l'horizontale
	for dy, s := range vt.sources {
		cs := vt.contribs[s.i:s.j]
		d := dst.Pix[dy*dst.Stride:]
		if len(cs) == 0 {
			clear(d[:dw*4])
			continue
		}
		for done < cs[len(cs)-1].coord {
			done++
			horizontal(done)
		}
		for dx := range dw {
			var pr, pg, pb, pa float64
			for _, c := range cs {
				p := ring[c.coord%ringN][dx*4 : dx*4+4 : dx*4+4]
				pr += float64(p[0] * c.weight)
				pg += float64(p[1] * c.weight)
				pb += float64(p[2] * c.weight)
				pa += float64(p[3] * c.weight)
			}
			pr, pg, pb = min(pr, pa), min(pg, pa), min(pb, pa)
			q := d[dx*4 : dx*4+4 : dx*4+4]
			q[0] = uint8(ftou(pr*s.invTotalWeight) >> 8) //nolint:gosec // ftou borne à 0xffff : >> 8 tient dans un octet
			q[1] = uint8(ftou(pg*s.invTotalWeight) >> 8) //nolint:gosec // ftou borne à 0xffff : >> 8 tient dans un octet
			q[2] = uint8(ftou(pb*s.invTotalWeight) >> 8) //nolint:gosec // ftou borne à 0xffff : >> 8 tient dans un octet
			q[3] = uint8(ftou(pa*s.invTotalWeight) >> 8) //nolint:gosec // ftou borne à 0xffff : >> 8 tient dans un octet
		}
	}
}
