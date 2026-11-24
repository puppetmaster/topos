package theme

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/puppetmaster/topos/internal/model"
)

// fakeSfnt fabrique une police minimale : table name (ids 1 et 16) et OS/2 (graisse).
func fakeSfnt(family, typo string, weight int) []byte {
	enc := func(s string) []byte {
		var b []byte
		for _, u := range utf16.Encode([]rune(s)) {
			b = binary.BigEndian.AppendUint16(b, u)
		}
		return b
	}
	recs := [][2]any{{1, enc(family)}}
	if typo != "" {
		recs = append(recs, [2]any{16, enc(typo)})
	}
	var strs, rec []byte
	for _, r := range recs {
		s := r[1].([]byte)
		rec = binary.BigEndian.AppendUint16(rec, 3)
		rec = binary.BigEndian.AppendUint16(rec, 1)
		rec = binary.BigEndian.AppendUint16(rec, 0x409)
		rec = binary.BigEndian.AppendUint16(rec, uint16(r[0].(int)))
		rec = binary.BigEndian.AppendUint16(rec, uint16(len(s)))
		rec = binary.BigEndian.AppendUint16(rec, uint16(len(strs)))
		strs = append(strs, s...)
	}
	name := binary.BigEndian.AppendUint16(nil, 0)
	name = binary.BigEndian.AppendUint16(name, uint16(len(recs)))
	name = binary.BigEndian.AppendUint16(name, uint16(6+len(rec)))
	name = append(append(name, rec...), strs...)
	os2 := make([]byte, 8)
	binary.BigEndian.PutUint16(os2[4:], uint16(weight))
	hdr := []byte{0, 1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0}
	off := 12 + 32
	dir := func(tag string, o, l int) []byte {
		b := []byte(tag)
		b = binary.BigEndian.AppendUint32(b, 0)
		b = binary.BigEndian.AppendUint32(b, uint32(o))
		return binary.BigEndian.AppendUint32(b, uint32(l))
	}
	out := append(hdr, dir("OS/2", off+len(name), len(os2))...)
	out = append(out, dir("name", off, len(name))...)
	out = append(out, name...)
	return append(out, os2...)
}

func TestSfntInfo(t *testing.T) {
	fam, w, it, ok := sfntInfo(fakeSfnt("Mon Sans Semibold", "Mon Sans", 600))
	if !ok || fam != "Mon Sans" || w != 600 || it {
		t.Errorf("lu : %q %d %v %v", fam, w, it, ok)
	}
	fam, _, _, ok = sfntInfo(fakeSfnt("Seule", "", 400))
	if !ok || fam != "Seule" {
		t.Errorf("sans nom typographique : %q %v", fam, ok)
	}
	// données tronquées ou absurdes : jamais de panique
	full := fakeSfnt("X", "", 400)
	for n := 0; n < len(full); n++ {
		sfntInfo(full[:n])
	}
	sfntInfo(nil)
	sfntInfo([]byte("ttcf\x00\x01\x00\x00\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff"))
}

func TestLocalFontsAreAvailable(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "look", "fonts"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "look", "theme.yaml"), []byte("name: look\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "look", "fonts", "Mon-Sans.ttf"), fakeSfnt("Mon Sans", "", 700), 0o644))
	must(os.WriteFile(filepath.Join(dir, "look", "fonts", "notafont.ttf"), []byte("nope"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "look", "fonts", "bad name.ttf"), fakeSfnt("Autre", "", 400), 0o644))
	th, err := Load(dir, "look", false)
	must(err)
	defer func() { _ = th.Close() }()
	got := strings.Join(th.FontFamilies(), ",")
	if got != "Kalam,Mon Sans,Open Sans" {
		t.Errorf("familles : %s", got)
	}
	css := th.FontFaceCSS()
	if !strings.Contains(css, `font-family:"Mon Sans";font-weight:700`) || !strings.Contains(css, `url("fonts/Mon-Sans.ttf")`) {
		t.Errorf("css : %s", css)
	}
	if strings.Contains(css, "Kalam") || strings.Contains(css, "bad name") {
		t.Errorf("css ne doit déclarer que les polices ajoutées et sûres : %s", css)
	}
	// une police du dossier du thème est acceptée par Save
	ov := model.ThemeOverrides{Fonts: map[string]*string{"title": ptr("Mon Sans")}}
	if _, err := Save(dir, "look", ModeLocal, ov, 0, 0); err == nil || !strings.Contains(err.Error(), "conflit") && !strings.Contains(err.Error(), "modifié") {
		// theme_mtime 0 alors que le fichier existe : conflit, pas refus de la police
		t.Errorf("attendu un conflit, reçu %v", err)
	}
	st, _ := os.Stat(filepath.Join(dir, "look", "theme.yaml"))
	if _, err := Save(dir, "look", ModeLocal, ov, 0, st.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "look", "theme.yaml"))
	if !strings.Contains(string(b), "title: Mon Sans") {
		t.Errorf("theme.yaml : %s", b)
	}
}

func ptr[T any](v T) *T { return &v }

func TestResolveModes(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "look"), 0o755)
	outside := t.TempDir()
	_ = os.Symlink(outside, filepath.Join(dir, "lnk"))
	for _, c := range []struct{ name, mode string }{
		{"", ModeEmbedded}, {"default", ModeEmbedded}, {"look", ModeLocal}, {"./look", ModeLocal},
		{outside, ModeExternal}, {"../x", ModeExternal}, {"lnk", ModeExternal},
	} {
		if got := Resolve(dir, c.name); got.Mode != c.mode {
			t.Errorf("Resolve(%q) = %s (%s), attendu %s", c.name, got.Mode, got.Reason, c.mode)
		}
	}
}
