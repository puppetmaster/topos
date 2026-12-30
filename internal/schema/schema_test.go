package schema

import (
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/model"
)

func P(v ...float64) [][2]float64 {
	var out [][2]float64
	for i := 0; i+1 < len(v); i += 2 {
		out = append(out, [2]float64{v[i], v[i+1]})
	}
	return out
}

// band : une bande de végétation de y0 à y1 sur toute la largeur, d'un trait à la main (un point tous les 5 %).
func band(y0, y1 float64) model.SchemaItem {
	it := model.SchemaItem{Kind: model.SchemaForest}
	for i := range 21 {
		it.Points = append(it.Points, [2]float64{float64(i) / 20, y0})
	}
	for i := range 21 {
		it.Points = append(it.Points, [2]float64{1 - float64(i)/20, y1})
	}
	return it
}

var lower = band(0.7, 1)

// Chaque symbole donne un SVG bien formé, sans nombre impossible, toujours le même ; retourné, il change.
func TestSVGSymbols(t *testing.T) {
	for _, k := range model.SchemaKinds() {
		it := model.SchemaItem{Kind: k, Points: P(0.2, 0.3, 0.5, 0.25, 0.7, 0.5)}
		if k == model.SchemaWord {
			it = model.SchemaItem{Kind: k, At: &[2]float64{0.5, 0.5}, Text: "vire <b>"}
		}
		for _, aspect := range []float64{0.6, 1.5, 6, 0, math.NaN()} {
			s := SVG([]model.SchemaItem{it}, [][][2]float64{P(0, 0.9, 1, 0.95)}, aspect, Options{Paper: "#ffffff"})
			d := xml.NewDecoder(strings.NewReader(s))
			for {
				if _, err := d.Token(); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatalf("%s : SVG mal formé : %v", k, err)
				}
			}
			if strings.Contains(s, "NaN") || strings.Contains(s, "Inf") || strings.Contains(s, "vire") {
				t.Errorf("%s (%v) : %.200s", k, aspect, s)
			}
		}
		a := SVG([]model.SchemaItem{it}, nil, 1.5, Options{})
		if a != SVG([]model.SchemaItem{it}, nil, 1.5, Options{}) {
			t.Errorf("%s : deux dessins différents", k)
		}
		empty := SVG(nil, nil, 1.5, Options{})
		if (a == empty) != (k == model.SchemaWord) {
			t.Errorf("%s : rien de dessiné, ou un mot dessiné", k)
		}
		it.Flip = true
		if it.Validate() == nil && a == SVG([]model.SchemaItem{it}, nil, 1.5, Options{}) {
			t.Errorf("%s : retourné, le dessin est le même", k)
		}
	}
}

// Éléments dégénérés : jamais de panique.
func TestSVGDegenerate(t *testing.T) {
	for _, k := range model.SchemaKinds() {
		for _, p := range [][][2]float64{nil, P(0.5, 0.5), P(0.5, 0.5, 0.5, 0.5), P(0.5, 0.5, 0.5, 0.5, 0.5, 0.5), P(0, 0, 1e-6, 0, 0, 1e-6)} {
			_ = SVG([]model.SchemaItem{{Kind: k, Points: p}}, [][][2]float64{p}, 1, Options{})
		}
	}
}

// Les étoiles restent dans la végétation, hors des clairières ; retoucher un bout de la zone ne dérange pas les autres.
func TestForestStars(t *testing.T) {
	stars := func(items ...model.SchemaItem) map[string]bool {
		out := map[string]bool{}
		s := SVG(items, nil, 1, Options{})
		i := strings.LastIndex(s, "<path")
		for _, m := range regexp.MustCompile(`M(-?[\d.]+) (-?[\d.]+)l(-?[\d.]+) (-?[\d.]+)`).FindAllStringSubmatch(s[i:], -1) {
			out[m[1]+" "+m[2]] = true
			f := func(i int) float64 { v, _ := strconv.ParseFloat(m[i], 64); return v }
			x, y := (f(1)+f(3)/2)/Width, (f(2)+f(4)/2)/Width
			if y < 0.68 || (len(items) > 1 && x > 0.42 && x < 0.58 && y > 0.82 && y < 0.93) {
				t.Errorf("étoile hors de la végétation : %.3f %.3f", x, y)
			}
		}
		return out
	}
	all := stars(lower)
	if len(all) < 200 {
		t.Fatalf("%d branches d'étoiles", len(all))
	}
	stars(lower, model.SchemaItem{Kind: model.SchemaClearing, Points: P(0.4, 0.8, 0.6, 0.8, 0.6, 0.95, 0.4, 0.95)})
	edited := lower
	edited.Points = append(P(0, 0.75), lower.Points[1:]...)
	kept := 0
	for k := range stars(edited) {
		if all[k] {
			kept++
		}
	}
	if kept < len(all)*8/10 {
		t.Errorf("une retouche au bord a déplacé %d étoiles sur %d", len(all)-kept, len(all))
	}
}

// Une voie qui part des arbres, ou du sentier juste dessous, commence à la lisière ; une voie qui traverse une vire
// boisée plus haut, ou qui part du rocher, garde son pied.
func TestWoodsFoot(t *testing.T) {
	w := NewWoods([]model.SchemaItem{band(0.7, 0.9)}, 1)
	for name, c := range map[string]struct {
		p  [][2]float64
		k  int
		ok bool
	}{
		"dans les arbres": {P(0.5, 0.85, 0.5, 0.75, 0.5, 0.3), 2, true},
		"du sentier":      {P(0.5, 0.95, 0.5, 0.2), 1, true},
		"du rocher":       {P(0.5, 0.6, 0.5, 0.2), 0, false},
		"vire boisée":     {P(0.5, 0.99, 0.2, 0.99, 0.2, 0.2), 0, false},
		"jamais dehors":   {P(0.5, 0.85, 0.5, 0.75), 0, false},
	} {
		k, foot, ok := w.Foot(c.p)
		if ok != c.ok || k != c.k {
			t.Errorf("%s : %d %v", name, k, ok)
		}
		if ok && (foot[1] < 0.69 || foot[1] > 0.735 || !w.Contains(foot)) {
			t.Errorf("%s : pied en %v", name, foot)
		}
	}
	if NewWoods([]model.SchemaItem{{Kind: model.SchemaLine, Points: P(0, 0, 1, 1)}}, 1) != nil {
		t.Error("végétation trouvée dans un schéma sans forêt")
	}
}

// Photo simple : ciel bleu, falaise grise, forêt verte au pied. L'ébauche rend la forêt et la crête, à peu près en place.
func TestPropose(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 400))
	crest := func(x int) int { return 90 + int(20*math.Sin(float64(x)/80)) }
	for y := range 400 {
		for x := range 600 {
			g := uint8((x*7 + y*13) % 23)
			c := color.RGBA{170 + g, 165 + g, 155 + g, 255}
			switch {
			case math.Hypot(float64(x-300)/2, float64(y-45)) < 22: // nuage cerné de gris : ni crête ni forêt
				c = color.RGBA{150, 155, 160, 255}
				if math.Hypot(float64(x-300)/2, float64(y-45)) < 19 {
					c = color.RGBA{243, 243, 240, 255}
				}
			case x > 330 && x < 400 && y > 120 && y < 260: // pan de rocher gris à l'ombre
				c = color.RGBA{118 + g, 117 + g, 116 + g, 255}
			case y < crest(x):
				c = color.RGBA{120, 170, 230, 255}
			case y > 290:
				c = color.RGBA{40 + g, 90 + g, 35 + g, 255}
			}
			img.Set(x, y, c)
		}
	}
	items := Propose(img, [][][2]float64{P(0.3, 0.8, 0.3, 0.3), P(0.6, 0.8, 0.6, 0.3)})
	if err := model.ValidateSchema(items); err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, it := range items {
		n[it.Kind]++
		for _, p := range it.Points {
			if it.Kind == model.SchemaCrest {
				if want := float64(crest(int(p[0]*600))) / 400; math.Abs(p[1]-want) > 0.03 {
					t.Errorf("crête en %v, attendue à %.3f", p, want)
				}
			}
			if it.Kind == model.SchemaForest && p[1] < 0.68 {
				t.Errorf("forêt en %v", p)
			}
		}
	}
	if n[model.SchemaForest] != 1 || n[model.SchemaCrest] != 1 || len(items) != 2 {
		t.Errorf("ébauche : %v", n)
	}
	if got := Propose(image.NewGray(image.Rect(0, 0, 300, 200)), nil); len(got) > 1 {
		t.Errorf("image unie : %+v", got)
	}
	if got := Propose(image.NewGray(image.Rect(0, 0, 5, 5)), nil); got != nil {
		t.Errorf("image minuscule : %+v", got)
	}
}
