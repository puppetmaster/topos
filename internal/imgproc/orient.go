package imgproc

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
)

// uprightQuality : qualité JPEG d'une photo redressée (elle est réencodée une seule fois, à l'envoi).
const uprightQuality = 93

// JPEGOrientation lit l'orientation EXIF d'un JPEG (1 à 8) ; 1 (droite) sans EXIF, ou s'il est illisible. Un
// téléphone tenu debout enregistre souvent l'image couchée, avec cette seule mention « à tourner ».
func JPEGOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker := data[i+1]
		if marker == 0xFF { // octet de remplissage
			i++
			continue
		}
		n := int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xDA || n < 2 || i+2+n > len(data) { // début de l'image, ou segment tronqué
			return 1
		}
		if seg := data[i+4 : i+2+n]; marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			return tiffOrientation(seg[6:])
		}
		i += 2 + n
	}
	return 1
}

// tiffOrientation : étiquette 0x0112 du premier répertoire d'un bloc TIFF.
func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if string(b[:2]) == "MM" {
		bo = binary.BigEndian
	} else if string(b[:2]) != "II" {
		return 1
	}
	off := int64(bo.Uint32(b[4:]))
	if off+2 > int64(len(b)) {
		return 1
	}
	count := int64(bo.Uint16(b[off:]))
	for k := range count {
		e := off + 2 + 12*k
		if e+12 > int64(len(b)) {
			return 1
		}
		if bo.Uint16(b[e:]) != 0x0112 {
			continue
		}
		if v := int(bo.Uint16(b[e+8:])); bo.Uint16(b[e+2:]) == 3 && v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}

// Upright redresse un JPEG dont l'EXIF demande une rotation ou un miroir : ses pixels sont remis droits et la
// mention disparaît, pour que l'éditeur, le PDF et le site voient tous la même image (et les tracés au même
// endroit). Toute autre image est rendue telle quelle. cfg : dimensions lues par Probe, plafonds déjà vérifiés.
func Upright(data []byte, cfg image.Config) ([]byte, image.Config, error) {
	o := JPEGOrientation(data)
	if o == 1 {
		return data, cfg, nil
	}
	defer memBudget.acquire(EstimateDecodeBytes(cfg) + 8*int64(cfg.Width)*int64(cfg.Height))()
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, cfg, err
	}
	var out bytes.Buffer
	img := orient(src, o)
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: uprightQuality}); err != nil {
		return nil, cfg, err
	}
	cfg.Width, cfg.Height = img.Rect.Dx(), img.Rect.Dy()
	return out.Bytes(), cfg, nil
}

// orient applique l'orientation EXIF o (2 à 8) aux pixels de src.
func orient(src image.Image, o int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	in := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(in, in.Rect, src, b.Min, draw.Src)
	dw, dh := w, h
	if o >= 5 { // quart de tour
		dw, dh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			sx, sy := x, y
			switch o {
			case 2:
				sx = w - 1 - x
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sy = h - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], in.Pix[in.PixOffset(sx, sy):][:4])
		}
	}
	return out
}
