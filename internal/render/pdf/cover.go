package pdf

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/fonts"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// coverData : couverture composée d'un topo ou d'un site (image abs, réglages design) ; nil sans image
// ni texte ni fond (couverture générée, ou pas de page de couverture pour un site).
func coverData(abs string, design *model.CoverDesign, name string, prep func(src, name string) (string, int, int, error)) (*CoverData, error) {
	c := &CoverData{Focus: [2]float64{0.5, 0.5}, Texts: []CoverText{}, Shapes: []model.CoverShape{}}
	if design != nil {
		if len(design.Focus) == 2 {
			c.Focus = [2]float64{design.Focus[0], design.Focus[1]}
		}
		c.Color = design.Color
		for _, t := range design.Texts {
			ct := CoverText{Text: t.Text, X: t.X, Y: t.Y, W: t.W, Size: t.Size, Font: t.Font, Bold: t.Bold, Italic: t.Italic,
				Align: t.Align, Color: t.Color, Outline: t.Outline, Shadow: t.Shadow}
			if ct.W == 0 {
				ct.W = 0.9
			}
			if ct.Align == "" {
				ct.Align = "center"
			}
			if ct.Color == "" {
				ct.Color = "#ffffff"
			}
			c.Texts = append(c.Texts, ct)
		}
		for i, sh := range design.Shapes {
			if sh.Kind == "image" {
				if sh.Abs == "" {
					continue // image introuvable au chargement : déjà signalée
				}
				f, _, _, err := prep(sh.Abs, name+"-el"+strconv.Itoa(i))
				if err != nil {
					return nil, err
				}
				sh.File = f
			}
			sh.Abs, sh.URL = "", ""
			c.Shapes = append(c.Shapes, sh)
		}
	}
	if abs != "" {
		f, w, h, err := prep(abs, name)
		if err != nil {
			return nil, err
		}
		c.Image, c.W, c.H = f, w, h
	}
	if c.Image == "" && c.Color == "" && len(c.Texts) == 0 && len(c.Shapes) == 0 {
		return nil, nil
	}
	return c, nil
}

// coverFonts : familles demandées par les textes des couvertures et des annotations du document.
func coverFonts(d *Data) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range d.annotFonts {
		if k := strings.ToLower(f); !seen[k] {
			seen[k] = true
			out = append(out, f)
		}
	}
	add := func(c *CoverData) {
		if c == nil {
			return
		}
		for _, t := range c.Texts {
			if k := strings.ToLower(t.Font); t.Font != "" && !seen[k] {
				seen[k] = true
				out = append(out, t.Font)
			}
		}
	}
	add(d.CoverDesign)
	for i := range d.Sites {
		add(d.Sites[i].Cover)
	}
	return out
}

// ThemeFonts : polices fournies par le thème (dossier fonts/).
func ThemeFonts(th *theme.Theme) []fonts.Family {
	var faces []fonts.Face
	for _, p := range th.Files("fonts") {
		b, err := th.ReadFile(p)
		if err != nil || len(b) > fonts.MaxFileSize {
			continue
		}
		if f, ok := fonts.Parse(bytes.NewReader(b)); ok {
			f.Path = p
			faces = append(faces, f)
		}
	}
	return fonts.Group(faces)
}

// copyCoverFonts copie dans fonts/system/ les fichiers des familles de couverture absentes du thème,
// prises parmi les polices de la machine (rc.NoSystemFonts : jamais) ; une famille introuvable est
// signalée, le texte prend alors la police des titres.
func copyCoverFonts(rc *render.Context, d *Data) error {
	want := coverFonts(d)
	if len(want) == 0 {
		return nil
	}
	own := ThemeFonts(rc.Theme)
	n := 0
	for _, name := range want {
		if _, ok := fonts.Find(own, name); ok {
			continue
		}
		var fam fonts.Family
		ok := false
		if !rc.NoSystemFonts {
			fam, ok = fonts.Find(fonts.System(), name)
		}
		if !ok {
			rc.Logf("police %q introuvable (couverture ou annotation), remplacée par celle des titres", name)
			continue
		}
		for _, f := range fam.Faces {
			b, err := os.ReadFile(f.Path)
			if err != nil {
				return fmt.Errorf("police %q : %w", name, err)
			}
			n++
			dst := path.Join("fonts", "system", strconv.Itoa(n)+"-"+filepath.Base(f.Path))
			if err := safefs.WriteFile(rc.Out, dst, b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}
