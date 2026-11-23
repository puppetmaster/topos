package model

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // décodeurs pour DecodeConfig
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/grade"
)

func sortStrings(s []string, less func(a, b string) bool) {
	sort.Slice(s, func(i, j int) bool { return less(s[i], s[j]) })
}

// Load charge un topo depuis son dossier.
func Load(dir string) (*Topo, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if err != nil {
		return nil, fmt.Errorf("lecture de topo.yaml : %w", err)
	}
	t := &Topo{}
	if err := strictUnmarshal(data, t); err != nil {
		return nil, fmt.Errorf("topo.yaml : %w", err)
	}
	t.Dir = dir
	t.Slug = Slugify(t.Title)
	if t.Slug == "" {
		t.Slug = "topo"
	}
	if t.Lang == "" {
		t.Lang = "fr"
	}
	if t.Theme == "" {
		t.Theme = "default"
	}
	if t.PDF.Paper == "" {
		t.PDF.Paper = "a4"
	}
	if t.PDF.Orientation == "" {
		t.PDF.Orientation = "landscape"
	}
	if t.System, err = grade.Get(t.Grading); err != nil {
		return nil, err
	}
	if t.IntroFile != "" {
		b, err := os.ReadFile(filepath.Join(dir, t.IntroFile))
		if err != nil {
			return nil, fmt.Errorf("intro : %w", err)
		}
		t.Intro = string(b)
	}
	files := t.Order
	if len(files) == 0 {
		for _, pat := range []string{"*.yaml", "*.yml"} {
			m, _ := filepath.Glob(filepath.Join(dir, "sectors", pat))
			for _, f := range m {
				files = append(files, filepath.Join("sectors", filepath.Base(f)))
			}
		}
		sort.Strings(files)
	} else {
		for i, f := range files {
			if filepath.Dir(f) == "." {
				files[i] = filepath.Join("sectors", f)
			}
		}
	}
	for _, f := range files {
		s, err := LoadSector(filepath.Join(dir, f), t.System)
		if err != nil {
			return nil, err
		}
		t.Sectors = append(t.Sectors, s)
	}
	return t, nil
}

// LoadSector charge un secteur. sys peut être nil (cotations non interprétées).
func LoadSector(path string, sys grade.System) (*Sector, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := &Sector{}
	if err := strictUnmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	s.Path = path
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	s.Slug = Slugify(regexp.MustCompile(`^\d+[-_]`).ReplaceAllString(base, ""))
	if s.Slug == "" {
		s.Slug = Slugify(s.Name)
	}
	sdir := filepath.Dir(path)
	for i := range s.Photos {
		p := &s.Photos[i]
		p.Abs = filepath.Join(sdir, p.File)
		p.Width, p.Height = imageSize(p.Abs)
	}
	for i := range s.Illustrations {
		il := &s.Illustrations[i]
		il.Abs = filepath.Join(sdir, il.File)
		il.Width, il.Height = imageSize(il.Abs)
	}
	for _, r := range s.Routes {
		if r.Line != nil && r.Line.Photo == "" && len(s.Photos) == 1 {
			r.Line.Photo = s.Photos[0].ID
		}
		if sys != nil {
			r.Parsed, _ = sys.Parse(r.Grade)
		}
	}
	return s, nil
}

func strictUnmarshal(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(v)
}

func imageSize(path string) (w, h int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer func() { _ = f.Close() }() // lecture seule
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// Slugify produit un identifiant ASCII minuscule pour une URL ou un fichier.
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range accents.Replace(strings.ToLower(s)) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

var accents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u",
	"ú", "u", "ÿ", "y", "ñ", "n", "œ", "oe", "æ", "ae", "’", "", "'", "",
)
