package site

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Lecture hors ligne : manifeste (site installable), icônes et service worker.
// Le service worker précharge toutes les pages, feuilles de style, scripts,
// polices, icônes et, pour chaque image, la variante 800 px (les 1600 et 2400 px
// sont mises en cache à la volée quand la page les affiche en ligne). Hors
// ligne, la taille en cache la plus proche remplace celle qui manque. Aucun
// fichier caché (nom commençant par « . ») n'est préchargé.

//go:embed sw.js
var swSource string

// iconSizes : tailles des icônes (assets/icon-<n>.png) ; 180 pour iOS, 192 et 512
// exigées par les navigateurs pour installer l'application.
var iconSizes = []int{180, 192, 512}

type manifestIcon struct {
	Src   string `json:"src"`
	Sizes string `json:"sizes"`
	Type  string `json:"type"`
}

type manifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Lang            string         `json:"lang"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
}

// writeOffline publie manifest.webmanifest, assets/icon-*.png et sw.js. Appelé
// après l'écriture de toutes les pages : la liste des fichiers préchargés et
// l'empreinte de version en sont tirées.
func (b *builder) writeOffline(p *Page) error {
	th := b.rc.Theme
	short := p.Topo.Title
	if r := []rune(short); len(r) > 24 {
		short = string(r[:23]) + "…"
	}
	m := manifest{
		Name: p.Topo.Title, ShortName: short, Lang: p.Lang, StartURL: "./", Scope: "./", Display: "standalone",
		BackgroundColor: th.Colors.Background, ThemeColor: th.Colors.Accent,
	}
	for _, n := range iconSizes {
		img := drawIcon(n, th.Colors.Accent, "#ffffff")
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		name := "assets/icon-" + strconv.Itoa(n) + ".png"
		if err := safefs.WriteFile(b.root, name, buf.Bytes(), 0o644); err != nil {
			return err
		}
		if n != 180 {
			m.Icons = append(m.Icons, manifestIcon{Src: name, Sizes: strconv.Itoa(n) + "x" + strconv.Itoa(n), Type: "image/png"})
		}
	}
	js, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := safefs.WriteFile(b.root, "manifest.webmanifest", append(js, '\n'), 0o644); err != nil {
		return err
	}

	files := []string{"./"}
	cachedImg := map[string]bool{}
	for _, f := range b.cached {
		cachedImg[f] = true
	}
	var all []string // tout le site (hors sw.js), pour l'empreinte de version
	err = fs.WalkDir(b.root.FS(), ".", func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || f == "sw.js" {
			return err
		}
		all = append(all, f)
		if isHidden(f) {
			return nil // jamais préchargé : un hébergeur peut refuser les fichiers cachés (addAll échouerait)
		}
		if strings.HasSuffix(f, ".pdf") {
			return nil // le PDF joint est lourd : téléchargé à la demande, jamais préchargé
		}
		if !strings.HasPrefix(f, "images/") || cachedImg[f] {
			files = append(files, f)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files[1:]) // ordre fixe : le site doit être reproductible
	sort.Strings(all)
	// l'empreinte couvre toutes les images publiées, pas seulement les préchargées : une
	// image mise en cache à la volée change avec le build
	h := sha256.New()
	for _, f := range all {
		data, err := fs.ReadFile(b.root.FS(), f)
		if err != nil {
			return err
		}
		h.Write([]byte(f))
		h.Write([]byte{0})
		h.Write(data)
	}
	list, err := json.Marshal(files)
	if err != nil {
		return err
	}
	sw := strings.NewReplacer("__VERSION__", hex.EncodeToString(h.Sum(nil))[:12], "__FILES__", string(list)).Replace(swSource)
	return safefs.WriteFile(b.root, "sw.js", []byte(sw), 0o644)
}

// isHidden : un composant du chemin commence par « . » (fichier ou dossier caché).
func isHidden(f string) bool {
	for _, c := range strings.Split(f, "/") {
		if strings.HasPrefix(c, ".") && c != "." {
			return true
		}
	}
	return false
}

// drawIcon dessine l'icône du site : une montagne sur fond uni (bords lissés par
// suréchantillonnage 3×3). Le motif tient dans la zone sûre des icônes « maskable ».
func drawIcon(n int, bg, fg string) image.Image {
	bgc, fgc := hexColor(bg), hexColor(fg)
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	// sommets du polygone (fractions de la taille) : grande montagne, petite à droite
	tri := [][3][2]float64{
		{{0.20, 0.72}, {0.45, 0.28}, {0.70, 0.72}},
		{{0.52, 0.72}, {0.68, 0.46}, {0.84, 0.72}},
	}
	const ss = 3
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			in := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := (float64(x) + (float64(sx)+0.5)/ss) / float64(n)
					py := (float64(y) + (float64(sy)+0.5)/ss) / float64(n)
					for _, t := range tri {
						if inTriangle(px, py, t) {
							in++
							break
						}
					}
				}
			}
			a := float64(in) / (ss * ss)
			img.SetRGBA(x, y, color.RGBA{
				R: mix(bgc.R, fgc.R, a), G: mix(bgc.G, fgc.G, a), B: mix(bgc.B, fgc.B, a), A: 255,
			})
		}
	}
	return img
}

func mix(a, b uint8, t float64) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t + 0.5) }

func inTriangle(px, py float64, t [3][2]float64) bool {
	sign := func(a, b [2]float64) float64 { return (px-b[0])*(a[1]-b[1]) - (a[0]-b[0])*(py-b[1]) }
	d1, d2, d3 := sign(t[0], t[1]), sign(t[1], t[2]), sign(t[2], t[0])
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !neg || !pos
}

// hexColor lit « #rrggbb » (couleurs validées au chargement du thème) ; noir sinon.
func hexColor(s string) color.RGBA {
	c := color.RGBA{A: 255}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return c
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return c
	}
	c.R, c.G, c.B = uint8(v>>16), uint8(v>>8), uint8(v)
	return c
}
