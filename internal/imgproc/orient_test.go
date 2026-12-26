package imgproc

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// exifJPEG insère après le début de l'image un bloc EXIF qui ne dit que l'orientation o.
func exifJPEG(t *testing.T, img image.Image, bo binary.ByteOrder, o uint16) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	tiff := make([]byte, 26)
	copy(tiff, "II")
	if bo == binary.ByteOrder(binary.BigEndian) {
		copy(tiff, "MM")
	}
	bo.PutUint16(tiff[2:], 42)
	bo.PutUint32(tiff[4:], 8)
	bo.PutUint16(tiff[8:], 1)
	bo.PutUint16(tiff[10:], 0x0112)
	bo.PutUint16(tiff[12:], 3)
	bo.PutUint32(tiff[14:], 1)
	bo.PutUint16(tiff[18:], o)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	head := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(seg) + 2)}
	return append(append(head, seg...), b.Bytes()[2:]...)
}

// Chaque orientation EXIF ramène le même coin rouge en haut à gauche, et la mention disparaît.
func TestUpright(t *testing.T) {
	const w, h = 64, 32 // image droite attendue
	red, blue := color.RGBA{220, 20, 20, 255}, color.RGBA{20, 20, 220, 255}
	straight := func(x, y int) color.RGBA {
		if x < w/4 && y < h/2 {
			return red
		}
		return blue
	}
	// inverse : pixel enregistré (x, y) d'une image couchée → place dans l'image droite
	for o, at := range map[uint16]func(x, y int) (int, int){
		1: func(x, y int) (int, int) { return x, y },
		2: func(x, y int) (int, int) { return w - 1 - x, y },
		3: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		4: func(x, y int) (int, int) { return x, h - 1 - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return w - 1 - y, x },
		7: func(x, y int) (int, int) { return w - 1 - y, h - 1 - x },
		8: func(x, y int) (int, int) { return y, h - 1 - x },
	} {
		sw, sh := w, h
		if o >= 5 {
			sw, sh = h, w
		}
		img := image.NewRGBA(image.Rect(0, 0, sw, sh))
		for y := range sh {
			for x := range sw {
				img.Set(x, y, straight(at(x, y)))
			}
		}
		for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			data := exifJPEG(t, img, bo, o)
			if got := JPEGOrientation(data); got != int(o) {
				t.Fatalf("orientation lue %d, attendue %d", got, o)
			}
			out, cfg, err := Upright(data, image.Config{ColorModel: color.YCbCrModel, Width: sw, Height: sh})
			if err != nil {
				t.Fatal(err)
			}
			got, err := jpeg.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != w || cfg.Height != h || got.Bounds().Dx() != w || JPEGOrientation(out) != 1 {
				t.Fatalf("orientation %d : %d × %d, mention %d", o, cfg.Width, cfg.Height, JPEGOrientation(out))
			}
			for _, p := range [][2]int{{4, 4}, {w - 4, 4}, {4, h - 4}, {w - 4, h - 4}} {
				r, _, bl, _ := got.At(p[0], p[1]).RGBA()
				if (r > bl) != (straight(p[0], p[1]) == red) {
					t.Errorf("orientation %d : mauvaise couleur en %v", o, p)
				}
			}
		}
	}
}

// Une image sans mention est rendue telle quelle ; un EXIF tronqué ou absurde ne fait rien.
func TestUprightLeavesOthers(t *testing.T) {
	data := exifJPEG(t, image.NewRGBA(image.Rect(0, 0, 8, 8)), binary.LittleEndian, 9)
	for n := range len(data) {
		if o := JPEGOrientation(data[:n]); o != 1 {
			t.Fatalf("%d octets : orientation %d", n, o)
		}
	}
	out, _, err := Upright(data, image.Config{Width: 8, Height: 8})
	if err != nil || !bytes.Equal(out, data) {
		t.Errorf("image modifiée : %v", err)
	}
}
