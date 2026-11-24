package theme

import (
	"encoding/binary"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// maxFontFile : au-delà, un fichier de police n'est pas lu (ni proposé).
const maxFontFile = 32 << 20

// FontFace : une police du dossier fonts/ d'un thème.
type FontFace struct {
	File    string `json:"file"`   // fonts/Nom.ttf
	Family  string `json:"family"` // famille lue dans la police
	Weight  int    `json:"weight"` // 100 à 900
	Italic  bool   `json:"italic"`
	Builtin bool   `json:"builtin"` // fournie par le thème embarqué (déjà déclarée par sa feuille de style)
}

var fontFileRe = regexp.MustCompile(`^fonts/[A-Za-z0-9._-]{1,100}\.(ttf|otf)$`)

// sfntInfo lit la famille (nom typographique, sinon nom de famille), la graisse
// et l'italique d'une police TrueType/OpenType ; ok=false si illisible. Toutes
// les lectures sont bornées par la taille des données.
func sfntInfo(b []byte) (family string, weight int, italic, ok bool) {
	u16 := func(o int) (int, bool) {
		if o < 0 || o+2 > len(b) {
			return 0, false
		}
		return int(binary.BigEndian.Uint16(b[o:])), true
	}
	u32 := func(o int) (int, bool) {
		if o < 0 || o+4 > len(b) {
			return 0, false
		}
		return int(binary.BigEndian.Uint32(b[o:])), true
	}
	base := 0
	if len(b) >= 16 && string(b[:4]) == "ttcf" {
		var o bool
		if base, o = u32(12); !o {
			return
		}
	}
	n, o := u16(base + 4)
	if !o || n > 256 {
		return
	}
	tables := map[string][2]int{}
	for i := 0; i < n; i++ {
		e := base + 12 + 16*i
		if e+16 > len(b) {
			return
		}
		off, _ := u32(e + 8)
		ln, _ := u32(e + 12)
		if off < 0 || ln < 0 || off > len(b) || ln > len(b)-off {
			continue
		}
		tables[string(b[e:e+4])] = [2]int{off, ln}
	}
	nt, has := tables["name"]
	if !has {
		return
	}
	cnt, _ := u16(nt[0] + 2)
	strOff, _ := u16(nt[0] + 4)
	best := map[int]string{}
	rank := map[int]int{}
	for i := 0; i < cnt && i < 1024; i++ {
		r := nt[0] + 6 + 12*i
		plat, ok1 := u16(r)
		lang, _ := u16(r + 4)
		id, _ := u16(r + 6)
		ln, ok2 := u16(r + 8)
		off, _ := u16(r + 10)
		if !ok1 || !ok2 || (id != 1 && id != 16) || plat != 3 && plat != 1 {
			continue
		}
		s0 := nt[0] + strOff + off
		if s0 < nt[0] || s0+ln > nt[0]+nt[1] || s0+ln > len(b) {
			continue
		}
		raw := b[s0 : s0+ln]
		var s string
		rk := 1
		if plat == 3 {
			u := make([]uint16, 0, ln/2)
			for j := 0; j+1 < len(raw); j += 2 {
				u = append(u, binary.BigEndian.Uint16(raw[j:]))
			}
			s = string(utf16.Decode(u))
			rk = 2
			if lang == 0x409 {
				rk = 3
			}
		} else {
			s = string(raw)
		}
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if rk > rank[id] {
			best[id], rank[id] = s, rk
		}
	}
	family = best[16]
	if family == "" {
		family = best[1]
	}
	if family == "" {
		return
	}
	weight, italic = 400, false
	if os2, has := tables["OS/2"]; has && os2[1] >= 6 {
		if w, o := u16(os2[0] + 4); o && w >= 100 && w <= 900 {
			weight = w
		}
		if os2[1] >= 64 {
			if sel, o := u16(os2[0] + 62); o && sel&1 != 0 {
				italic = true
			}
		}
	}
	if head, has := tables["head"]; has && head[1] >= 46 {
		if ms, o := u16(head[0] + 44); o && ms&2 != 0 {
			italic = true
		}
	}
	return family, weight, italic, true
}

// FontFaces liste les polices TrueType/OpenType du dossier fonts/ du thème
// (thème embarqué + dossier utilisateur), triées par fichier. Les fichiers
// illisibles, trop gros ou dont la famille n'est pas un nom de police valide
// sont ignorés.
func (t *Theme) FontFaces() []FontFace {
	t.fontsOnce.Do(func() {
		builtin := t.layers[len(t.layers)-1]
		for _, f := range t.Files("fonts") {
			if !fontFileRe.MatchString(f) {
				continue
			}
			if st, err := fs.Stat(t.layerFor(f), f); err != nil || st.Size() > maxFontFile {
				continue
			}
			b, err := t.ReadFile(f)
			if err != nil {
				continue
			}
			fam, w, it, ok := sfntInfo(b)
			if !ok || !fontRe.MatchString(fam) {
				continue
			}
			_, berr := fs.Stat(builtin, f)
			t.faces = append(t.faces, FontFace{File: f, Family: fam, Weight: w, Italic: it, Builtin: berr == nil && t.layerFor(f) == builtin})
		}
	})
	return append([]FontFace(nil), t.faces...)
}

// layerFor renvoie la couche qui fournit f (la plus prioritaire).
func (t *Theme) layerFor(f string) fs.FS {
	for _, l := range t.layers {
		if _, err := fs.Stat(l, f); err == nil {
			return l
		}
	}
	return t.layers[len(t.layers)-1]
}

// FontFamilies : familles disponibles pour les deux moteurs (site et PDF),
// triées. Typst lit tout le dossier fonts/ (exporté) ; le site reçoit une
// déclaration @font-face pour chaque police ajoutée (voir FontFaceCSS).
func (t *Theme) FontFamilies() []string {
	set := map[string]bool{}
	for _, f := range t.FontFaces() {
		set[f.Family] = true
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// FontFaceCSS renvoie les déclarations @font-face des polices ajoutées par un
// thème utilisateur (celles du thème embarqué sont déclarées par sa feuille de
// style). À placer dans assets/theme.css : les adresses sont relatives à assets/.
func (t *Theme) FontFaceCSS() string {
	var sb strings.Builder
	for _, f := range t.FontFaces() {
		if f.Builtin {
			continue
		}
		style, format := "normal", "truetype"
		if f.Italic {
			style = "italic"
		}
		if strings.HasSuffix(strings.ToLower(f.File), ".otf") {
			format = "opentype"
		}
		sb.WriteString("@font-face{font-family:\"" + f.Family + "\";font-weight:" + strconv.Itoa(f.Weight) + ";font-style:" + style +
			";font-display:swap;src:url(\"" + path.Clean(f.File) + "\") format(\"" + format + "\")}\n")
	}
	return sb.String()
}
