package site

import (
	"fmt"
	"html/template"
	"math"
	"regexp"
	"strings"
)

// compassDirs : les huit directions de la rose des vents, dans le sens horaire depuis le nord.
var compassDirs = []string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}

// compassLetters : lettres des quatre points cardinaux (N, E, S, O ou W) selon la langue.
func compassLetters(lang string) [4]string {
	if strings.HasPrefix(lang, "fr") {
		return [4]string{"N", "E", "S", "O"}
	}
	return [4]string{"N", "E", "S", "W"}
}

var (
	orientCompound = strings.NewReplacer(
		"nord-est", " ne ", "nord est", " ne ", "nordest", " ne ", "nord-ouest", " nw ", "nord ouest", " nw ", "nordouest", " nw ",
		"sud-est", " se ", "sud est", " se ", "sudest", " se ", "sud-ouest", " sw ", "sud ouest", " sw ", "sudouest", " sw ",
		"north-east", " ne ", "north east", " ne ", "northeast", " ne ", "north-west", " nw ", "north west", " nw ", "northwest", " nw ",
		"south-east", " se ", "south east", " se ", "southeast", " se ", "south-west", " sw ", "south west", " sw ", "southwest", " sw ")
	// « ouest » avant « est », qu'il contient
	orientWords = strings.NewReplacer("ouest", " w ", "nord", " n ", "sud", " s ", "est", " e ",
		"north", " n ", "south", " s ", "east", " e ", "west", " w ")
	orientSplit = regexp.MustCompile(`[^a-z]+`)
	// accents retirés (sans dépendance de normalisation Unicode : seuls ceux d'une orientation comptent)
	orientAccents = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "à", "a", "â", "a", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "î", "i", "ï", "i")
)

// parseOrientation : les directions (compassDirs) d'une orientation écrite librement : « Ouest », « S/SE »,
// « sud-est », « NO », « E à SE », « NNE » (entre N et NE : les deux). Nil si rien n'est reconnu.
func parseOrientation(s string) []string {
	t := orientWords.Replace(orientCompound.Replace(orientAccents.Replace(strings.ToLower(s))))
	one := map[string]string{"n": "n", "e": "e", "s": "s", "o": "w", "w": "w"}
	two := map[string]string{"ne": "ne", "se": "se", "so": "sw", "sw": "sw", "no": "nw", "nw": "nw"}
	var out []string
	add := func(d string) {
		for _, x := range out {
			if x == d {
				return
			}
		}
		out = append(out, d)
	}
	for _, tok := range orientSplit.Split(t, -1) {
		switch {
		case one[tok] != "":
			add(one[tok])
		case two[tok] != "":
			add(two[tok])
		case len(tok) == 3 && one[tok[:1]] != "" && two[tok[1:]] != "": // NNE, ESE… : entre deux directions
			add(one[tok[:1]])
			add(two[tok[1:]])
		}
	}
	return out
}

// dirNames : les directions en clair (« Sud-Est », « Sud / Sud-Est »).
func dirNames(dirs []string, lang string) string {
	fr := map[string]string{"n": "Nord", "ne": "Nord-Est", "e": "Est", "se": "Sud-Est", "s": "Sud", "sw": "Sud-Ouest", "w": "Ouest", "nw": "Nord-Ouest"}
	en := map[string]string{"n": "North", "ne": "North-East", "e": "East", "se": "South-East", "s": "South", "sw": "South-West", "w": "West", "nw": "North-West"}
	names := en
	if strings.HasPrefix(lang, "fr") {
		names = fr
	}
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = names[d]
	}
	return strings.Join(out, " / ")
}

// CompassView : rose des vents des orientations des secteurs d'un site. Known : secteurs dont
// l'orientation est reconnue ; Total : secteurs du site.
type CompassView struct {
	SVG          template.HTML
	Known, Total int
}

// compassSVG dessine la rose : huit secteurs, colorés selon le nombre de secteurs qui y font face
// (counts, par direction), et les lettres des points cardinaux ; small : petite icône sans lettres.
func compassSVG(counts map[string]int, lang, label string, small bool) template.HTML {
	maxN := 0
	for _, n := range counts {
		maxN = max(maxN, n)
	}
	var b strings.Builder
	r := 44.0
	if small {
		fmt.Fprintf(&b, `<svg class="compass compass-sm" viewBox="-50 -50 100 100" aria-hidden="true" focusable="false">`)
	} else {
		fmt.Fprintf(&b, `<svg class="compass" viewBox="-62 -62 124 124" role="img" aria-label="%s">`, template.HTMLEscapeString(label))
	}
	fmt.Fprintf(&b, `<circle class="cw-ring" r="%g"/>`, r)
	pt := func(deg, rad float64) (float64, float64) {
		a := (deg - 90) * math.Pi / 180
		return math.Round(rad*math.Cos(a)*100) / 100, math.Round(rad*math.Sin(a)*100) / 100
	}
	for i, d := range compassDirs {
		c := float64(i) * 45
		x1, y1 := pt(c-22.5, r)
		x2, y2 := pt(c+22.5, r)
		cls, style := "cw", ""
		if n := counts[d]; n > 0 {
			cls += " on"
			style = fmt.Sprintf(` style="--o:%.2f"`, 0.45+0.55*float64(n)/float64(maxN))
		}
		fmt.Fprintf(&b, `<path class="%s" data-dir="%s"%s d="M0 0L%g %gA%g %g 0 0 1 %g %gZ"/>`, cls, d, style, x1, y1, r, r, x2, y2)
	}
	if !small {
		for i, l := range compassLetters(lang) {
			x, y := pt(float64(i)*90, r+11)
			fmt.Fprintf(&b, `<text class="cw-l" x="%g" y="%g">%s</text>`, x, y, l)
		}
	}
	b.WriteString(`<circle class="cw-hub" r="3"/></svg>`)
	return template.HTML(b.String()) //nolint:gosec // construit ici, libellé échappé
}

// siteCompass : rose des orientations des secteurs d'un site ; nil si aucune n'est reconnue.
func siteCompass(orients []OrientView, total int, lang string) *CompassView {
	counts := map[string]int{}
	known := 0
	var parts []string
	for _, o := range orients {
		dirs := parseOrientation(o.Name)
		if len(dirs) == 0 {
			continue
		}
		known += o.Sectors
		for _, d := range dirs {
			counts[d] += o.Sectors
		}
		parts = append(parts, fmt.Sprintf("%s : %d", o.Name, o.Sectors))
	}
	if known == 0 {
		return nil
	}
	return &CompassView{SVG: compassSVG(counts, lang, strings.Join(parts, ", "), false), Known: known, Total: total}
}

// orientIcon : petite rose d'une orientation de secteur (vide si elle n'est pas reconnue).
func orientIcon(o, lang string) template.HTML {
	dirs := parseOrientation(o)
	if len(dirs) == 0 {
		return ""
	}
	counts := map[string]int{}
	for _, d := range dirs {
		counts[d] = 1
	}
	return compassSVG(counts, lang, "", true)
}
