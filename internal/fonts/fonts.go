// Package fonts recense les polices utilisables sur les couvertures : celles du thème et celles installées
// sur la machine (dossiers de polices du système et de l'utilisateur). Le PDF (Typst) ne lit jamais les
// polices du système directement : les fichiers d'une famille choisie sont copiés à côté du gabarit, ce
// qui rend le rendu identique d'une génération à l'autre ; l'éditeur sert les mêmes fichiers au navigateur
// pour que l'aperçu de la couverture ait exactement les mêmes lettres.
package fonts

import (
	"bytes"
	"encoding/binary"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
)

// Face : un fichier de police (une graisse, un style).
type Face struct {
	Path   string // chemin du fichier (polices du système) ou du thème
	Family string // nom de famille tel que Typst le lit (voir TypstFamily)
	Weight int    // 100 à 900 (400 : normal, 700 : gras)
	Italic bool
}

// Bold : graisse grasse (600 et plus).
func (f Face) Bold() bool { return f.Weight >= 600 }

// Family : une famille et ses fichiers.
type Family struct {
	Name  string
	Faces []Face
}

// Has : la famille a une variante grasse (bold) ou non, italique ou non.
func (f Family) Has(bold, italic bool) bool {
	for _, x := range f.Faces {
		if x.Bold() == bold && x.Italic == italic {
			return true
		}
	}
	return false
}

// MaxFileSize : un fichier plus gros est ignoré (polices d'écritures asiatiques, collections).
const MaxFileSize = 25 << 20

// Parse lit le nom de famille, la graisse et le style d'un fichier TrueType ou OpenType (une seule
// police : les collections .ttc ne sont pas lues, les navigateurs ne savent pas les charger).
func Parse(r io.ReaderAt) (Face, bool) {
	t, ok := readTables(r)
	if !ok {
		return Face{}, false
	}
	names := t.names(r)
	// comme Typst : le nom de famille (1), sauf pour Noto et New Computer Modern, nommés d'après leur nom
	// complet (4)
	raw := names[1]
	if strings.HasPrefix(raw, "Noto") || strings.HasPrefix(raw, "NewCM") || strings.HasPrefix(raw, "NewComputerModern") {
		raw = names[4]
	}
	if raw == "" || strings.HasPrefix(raw, ".") { // polices cachées du système (macOS)
		return Face{}, false
	}
	fam := TypstFamily(raw)
	if fam == "" {
		return Face{}, false
	}
	w, it := 400, false
	if os2, has := t["OS/2"]; has && os2.len >= 64 {
		var b [64]byte
		if _, err := r.ReadAt(b[:], os2.off); err == nil {
			if v := int(binary.BigEndian.Uint16(b[4:])); v >= 1 && v <= 1000 {
				w = v
			}
			it = b[63]&1 != 0
		}
	} else { // sans table OS/2 : d'après le nom du style
		sub := strings.ToLower(names[2])
		it = strings.Contains(sub, "italic") || strings.Contains(sub, "oblique")
		if strings.Contains(sub, "bold") || strings.Contains(sub, "black") {
			w = 700
		}
	}
	return Face{Family: fam, Weight: w, Italic: it}, true
}

type table struct {
	off int64
	len int64
}

type tables map[string]table

// readTables : répertoire des tables d'une police (pas d'une collection).
func readTables(r io.ReaderAt) (tables, bool) {
	var hd [12]byte
	if _, err := r.ReadAt(hd[:], 0); err != nil {
		return nil, false
	}
	switch string(hd[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return nil, false
	}
	n := int(binary.BigEndian.Uint16(hd[4:]))
	if n == 0 || n > 256 {
		return nil, false
	}
	dir := make([]byte, 16*n)
	if _, err := r.ReadAt(dir, 12); err != nil {
		return nil, false
	}
	t := tables{}
	for i := range n {
		e := dir[16*i:]
		t[string(e[:4])] = table{int64(binary.BigEndian.Uint32(e[8:])), int64(binary.BigEndian.Uint32(e[12:]))}
	}
	return t, true
}

// names : noms 1 (famille), 2 (style) et 4 (nom complet), de préférence en anglais (Windows, Unicode).
func (t tables) names(r io.ReaderAt) map[int]string {
	out := map[int]string{}
	nt, has := t["name"]
	if !has || nt.len < 6 || nt.len > 1<<20 {
		return out
	}
	b := make([]byte, nt.len)
	if _, err := r.ReadAt(b, nt.off); err != nil {
		return out
	}
	u16 := func(o int) int {
		if o < 0 || o+2 > len(b) {
			return -1
		}
		return int(binary.BigEndian.Uint16(b[o:]))
	}
	cnt, strOff := u16(2), u16(4)
	rank := map[int]int{}
	for i := 0; i < cnt && i < 2048; i++ {
		rec := 6 + 12*i
		plat, lang, id, ln, off := u16(rec), u16(rec+4), u16(rec+6), u16(rec+8), u16(rec+10)
		if off < 0 || (id != 1 && id != 2 && id != 4) || (plat != 3 && plat != 1) {
			continue
		}
		s0 := strOff + off
		if s0 < 0 || s0+ln > len(b) {
			continue
		}
		raw := b[s0 : s0+ln]
		var s string
		rk := 1
		if plat == 3 {
			u := make([]uint16, 0, len(raw)/2)
			for j := 0; j+1 < len(raw); j += 2 {
				u = append(u, binary.BigEndian.Uint16(raw[j:]))
			}
			s, rk = string(utf16.Decode(u)), 2
			if lang == 0x409 {
				rk = 3
			}
		} else {
			s = string(raw)
		}
		if s = strings.TrimSpace(s); s != "" && rk > rank[id] {
			out[id], rank[id] = s, rk
		}
	}
	return out
}

// TypstFamily : le nom de famille que Typst donne à une police (ses suffixes de style retirés,
// « Noto Sans Semibold » → « Noto Sans ») ; même règle que typographic_family de Typst.
func TypstFamily(family string) string {
	seps := " -_"
	modifiers := []string{"extra", "ext", "ex", "x", "semi", "sem", "sm", "demi", "dem", "ultra"}
	suffixes := []string{"normal", "italic", "oblique", "slanted", "thin", "th", "hairline", "light", "lt", "regular",
		"medium", "med", "md", "bold", "bd", "demi", "extb", "black", "blk", "bk", "heavy", "narrow", "condensed",
		"cond", "cn", "cd", "compressed", "expanded", "exp"}
	family = strings.TrimLeft(strings.TrimSpace(family), ".")
	lower := strings.ToLower(family) // ASCII : mêmes longueurs que family pour les suffixes
	cut := func(s string, list []string) (string, bool) {
		for _, x := range list {
			if strings.HasSuffix(s, x) {
				return s[:len(s)-len(x)], true
			}
		}
		return s, false
	}
	trimSep := func(s string) (string, bool) {
		if s != "" && strings.ContainsRune(seps, rune(s[len(s)-1])) {
			return s[:len(s)-1], true
		}
		return s, false
	}
	n := len(lower) + 1
	trimmed := lower
	for len(trimmed) < n {
		n = len(trimmed)
		t, shortened := trimmed, false
		for {
			s, ok := cut(t, suffixes)
			if !ok {
				break
			}
			t, shortened = s, true
		}
		if !shortened {
			break
		}
		if s, ok := trimSep(t); ok {
			trimmed, t = s, s
		}
		if s, ok := cut(t, modifiers); ok {
			if s2, ok := trimSep(s); ok {
				trimmed = s2
			}
		}
	}
	return family[:n]
}

func isFontFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".otf":
		return true
	}
	return false
}

// Group : familles triées par nom ; pour chaque graisse et style, le premier fichier trouvé.
func Group(faces []Face) []Family {
	by := map[string]*Family{}
	for _, f := range faces {
		key := strings.ToLower(f.Family)
		fam := by[key]
		if fam == nil {
			fam = &Family{Name: f.Family}
			by[key] = fam
		}
		if !slices.ContainsFunc(fam.Faces, func(x Face) bool { return x.Weight == f.Weight && x.Italic == f.Italic }) {
			fam.Faces = append(fam.Faces, f)
		}
	}
	out := make([]Family, 0, len(by))
	for _, f := range by {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b Family) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// FromFS : polices d'un dossier d'un système de fichiers (thème).
func FromFS(fsys fs.FS, dir string) []Family {
	var faces []Face
	_ = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !isFontFile(p) {
			return nil //nolint:nilerr // dossier illisible : ignoré
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil || len(b) > MaxFileSize {
			return nil //nolint:nilerr // fichier illisible : ignoré
		}
		if f, ok := Parse(bytes.NewReader(b)); ok {
			f.Path = p
			faces = append(faces, f)
		}
		return nil
	})
	return Group(faces)
}

// SystemDirs : dossiers de polices de la machine.
func SystemDirs() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		if w := os.Getenv("WINDIR"); w != "" {
			dirs = append(dirs, filepath.Join(w, "Fonts"))
		}
		if l := os.Getenv("LOCALAPPDATA"); l != "" {
			dirs = append(dirs, filepath.Join(l, "Microsoft", "Windows", "Fonts"))
		}
	case "darwin":
		dirs = append(dirs, "/System/Library/Fonts", "/Library/Fonts")
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
		}
	case "android":
		dirs = append(dirs, "/system/fonts")
	default:
		dirs = append(dirs, "/usr/share/fonts", "/usr/local/share/fonts")
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			dirs = append(dirs, filepath.Join(d, "fonts"))
		} else if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".fonts"))
		}
	}
	return dirs
}

// FromDirs : polices des dossiers donnés (sous-dossiers compris ; liens symboliques non suivis : chaque
// dossier est ouvert comme racine, rien n'en sort).
func FromDirs(dirs []string) []Family {
	var faces []Face
	for _, dir := range dirs {
		root, err := os.OpenRoot(dir)
		if err != nil {
			continue // dossier absent ou illisible
		}
		_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !d.Type().IsRegular() || !isFontFile(p) {
				return nil //nolint:nilerr // dossier illisible : ignoré
			}
			fh, err := root.Open(p)
			if err != nil {
				return nil //nolint:nilerr // fichier illisible : ignoré
			}
			defer func() { _ = fh.Close() }()
			if fi, err := fh.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > MaxFileSize {
				return nil //nolint:nilerr // fichier illisible ou trop gros : ignoré
			}
			if f, ok := Parse(fh); ok {
				f.Path = filepath.Join(dir, filepath.FromSlash(p))
				faces = append(faces, f)
			}
			return nil
		})
		_ = root.Close()
	}
	return Group(faces)
}

var (
	sysOnce sync.Once
	sysList []Family
)

// System : polices de la machine, lues une fois par processus (quelques centaines de millisecondes).
func System() []Family {
	sysOnce.Do(func() { sysList = FromDirs(SystemDirs()) })
	return sysList
}

// Find : la famille name (sans tenir compte de la casse) dans list.
func Find(list []Family, name string) (Family, bool) {
	for _, f := range list {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return Family{}, false
}
