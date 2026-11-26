package qr

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// render dessine la matrice en PNG avec zone de silence.
func render(mat [][]bool, scale int) image.Image {
	n := len(mat) + 8
	img := image.NewGray(image.Rect(0, 0, n*scale, n*scale))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y, row := range mat {
		for x, d := range row {
			if !d {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetGray((x+4)*scale+dx, (y+4)*scale+dy, color.Gray{})
				}
			}
		}
	}
	return img
}

func TestDecodable(t *testing.T) {
	zbar, err := exec.LookPath("zbarimg")
	if err != nil {
		t.Skip("zbarimg absent : seule la structure est testée (TestStructure)")
	}
	for _, s := range []string{
		"A",
		"https://www.openstreetmap.org/directions?to=47.10000%2C4.78000",
		"geo:47.10000,4.78000?q=47.10000,4.78000(Parking de Bouilland)",
		strings.Repeat("https://example.org/é?x=1&y=2 ", 6),
		strings.Repeat("0123456789", 21) + "abc", // version 10 (213 octets)
	} {
		mat, err := Encode(s)
		if err != nil {
			t.Fatalf("%q : %v", s, err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, render(mat, 8)); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "q.png")
		if err := os.WriteFile(f, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(zbar, "--quiet", "--raw", "-Sbinary", f).Output()
		if err != nil {
			t.Fatalf("%q : décodage impossible (%v)", s, err)
		}
		if got := string(bytes.TrimRight(out, "\n")); got != s {
			t.Errorf("décodé %q, attendu %q", got, s)
		}
	}
}

func TestStructure(t *testing.T) {
	for _, tc := range []struct{ n, size int }{{1, 21}, {15, 25}, {30, 29}, {200, 57}} {
		mat, err := Encode(strings.Repeat("a", tc.n))
		if err != nil {
			t.Fatal(err)
		}
		if len(mat) != tc.size {
			t.Errorf("%d octets : taille %d, attendu %d", tc.n, len(mat), tc.size)
		}
		// motif de repérage en haut à gauche : anneau sombre, centre sombre
		if !mat[0][0] || !mat[0][6] || mat[1][1] || !mat[3][3] || !mat[6][6] {
			t.Errorf("%d octets : motif de repérage incorrect", tc.n)
		}
		// synchronisation : alternance sur la ligne 6
		for x := 8; x < tc.size-8; x++ {
			if mat[6][x] != (x%2 == 0) {
				t.Errorf("%d octets : synchronisation incorrecte en %d", tc.n, x)
				break
			}
		}
	}
}

func TestLimits(t *testing.T) {
	if _, err := Encode(""); err == nil {
		t.Error("texte vide accepté")
	}
	if _, err := Encode(strings.Repeat("a", MaxBytes)); err != nil {
		t.Errorf("%d octets refusés : %v", MaxBytes, err)
	}
	if _, err := Encode(strings.Repeat("a", MaxBytes+1)); err == nil {
		t.Error("texte trop long accepté")
	}
}

// TestDecodableAllLengths couvre toutes les versions et tous les découpages en blocs.
func TestDecodableAllLengths(t *testing.T) {
	zbar, err := exec.LookPath("zbarimg")
	if err != nil {
		t.Skip("zbarimg absent")
	}
	if testing.Short() {
		t.Skip("long")
	}
	for n := 1; n <= MaxBytes; n += 3 {
		var sb strings.Builder
		for i := 0; i < n; i++ {
			sb.WriteByte(byte('a' + (i*7+n)%26))
		}
		s := sb.String()
		mat, err := Encode(s)
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "q.png")
		var buf bytes.Buffer
		_ = png.Encode(&buf, render(mat, 6))
		if err := os.WriteFile(f, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(zbar, "--quiet", "--raw", f).Output()
		if err != nil || string(bytes.TrimRight(out, "\n")) != s {
			t.Fatalf("%d octets : décodage incorrect (%v)", n, err)
		}
	}
}
