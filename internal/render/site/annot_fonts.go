package site

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/fonts"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// fontStyle : graisse (gras ou non) et italique d'un texte.
type fontStyle struct{ bold, italic bool }

// topoAnnotStyles : pour chaque police nommée (minuscules), les styles de ses textes.
func topoAnnotStyles(t *model.Topo) map[string]map[fontStyle]bool {
	out := map[string]map[fontStyle]bool{}
	for _, a := range topoAnnots(t) {
		if a.Kind != model.AnnotText || strings.TrimSpace(a.Font) == "" {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(a.Font))
		if out[k] == nil {
			out[k] = map[fontStyle]bool{}
		}
		out[k][fontStyle{a.Bold(), a.Italic}] = true
	}
	return out
}

// pickFaces : les fichiers de fam utiles aux styles st (pour chacun, la graisse la plus proche, l'italique si la
// famille en a un).
func pickFaces(fam fonts.Family, st map[fontStyle]bool) []fonts.Face {
	var out []fonts.Face
	seen := map[string]bool{}
	for s := range st {
		want := 400
		if s.bold {
			want = 700
		}
		best, bd := -1, 0
		for i, f := range fam.Faces {
			d := abs(f.Weight - want)
			if f.Italic != s.italic {
				d += 1000
			}
			if best < 0 || d < bd {
				best, bd = i, d
			}
		}
		if best >= 0 && !seen[fam.Faces[best].Path] {
			seen[fam.Faces[best].Path] = true
			out = append(out, fam.Faces[best])
		}
	}
	slices.SortFunc(out, func(a, b fonts.Face) int { return strings.Compare(a.Path, b.Path) })
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// topoAnnots : annotations du topo (panoramas, photos des secteurs).
func topoAnnots(t *model.Topo) []model.Annotation {
	var all []model.Annotation
	if t.Panorama != nil {
		all = append(all, t.Panorama.Annotations...)
	}
	for _, st := range t.Sites {
		if st.Panorama != nil {
			all = append(all, st.Panorama.Annotations...)
		}
		for _, s := range st.Sectors {
			for _, p := range s.Photos {
				all = append(all, p.Annotations...)
			}
		}
	}
	return all
}

// annotFontCSS publie les polices des textes d'annotation qui ne sont pas celles du thème : prises parmi les
// polices de la machine (jamais avec rc.NoSystemFonts), copiées sous assets/fonts/annot/ et déclarées sous le
// nom choisi dans l'éditeur. Renvoie les @font-face (adresses relatives à assets/, comme theme.css) ; une
// police introuvable est signalée et le texte garde la police des titres.
func (b *builder) annotFontCSS() (string, error) {
	want := render.AnnotFonts(topoAnnots(b.rc.Topo))
	styles := topoAnnotStyles(b.rc.Topo)
	if len(want) == 0 {
		return "", nil
	}
	own := map[string]bool{}
	for _, f := range b.rc.Theme.FontFamilies() {
		own[strings.ToLower(f)] = true
	}
	var css strings.Builder
	n := 0
	for _, name := range want {
		if own[strings.ToLower(name)] || !model.FontNameOK(name) {
			continue
		}
		var fam fonts.Family
		ok := false
		if !b.rc.NoSystemFonts {
			fam, ok = fonts.Find(fonts.System(), name)
		}
		if !ok {
			b.rc.Logf("annotation : police %q introuvable, remplacée par celle des titres", name)
			continue
		}
		for _, f := range pickFaces(fam, styles[strings.ToLower(name)]) {
			data, err := os.ReadFile(f.Path)
			if err != nil {
				return "", fmt.Errorf("police %q : %w", name, err)
			}
			n++
			ext := strings.ToLower(filepath.Ext(f.Path))
			rel := path.Join("fonts", "annot", strconv.Itoa(n)+ext)
			if err := safefs.WriteFile(b.root, path.Join("assets", rel), data, 0o644); err != nil {
				return "", err
			}
			style, format := "normal", "truetype"
			if f.Italic {
				style = "italic"
			}
			if ext == ".otf" {
				format = "opentype"
			}
			css.WriteString("@font-face{font-family:\"" + name + "\";font-weight:" + strconv.Itoa(f.Weight) + ";font-style:" + style +
				";font-display:swap;src:url(\"" + rel + "\") format(\"" + format + "\")}\n")
		}
	}
	return css.String(), nil
}
