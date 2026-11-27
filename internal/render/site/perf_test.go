package site

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// wideJPEG écrit une image de 1700 px de large (trois largeurs publiées : 800, 1600, 1700).
func wideJPEG(t *testing.T, path string, tint uint8) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1700, 100))
	for x := range 1700 {
		for y := range 100 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), tint, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bigSite : deux secteurs, dont les photos p.jpg et q.jpg ont les mêmes octets (partage
// d'une source) et r.jpg d'autres.
func bigSite(t *testing.T) (string, map[string][]byte) {
	t.Helper()
	sector := func(name, photo string) string {
		return strings.ReplaceAll(strings.ReplaceAll(siteSector, "%s", name), "../images/p.jpg", "../images/"+photo)
	}
	dir := writeTree(t, map[string]string{
		"topo.yaml":         "title: T\nlang: fr\n",
		"sectors/01-a.yaml": sector("A", "p.jpg"), "sectors/02-b.yaml": sector("B", "q.jpg"), "sectors/03-c.yaml": sector("C", "r.jpg"),
		"images/p.jpg": "", "images/q.jpg": "", "images/r.jpg": "",
	})
	wideJPEG(t, filepath.Join(dir, "images", "p.jpg"), 10)
	wideJPEG(t, filepath.Join(dir, "images", "q.jpg"), 10)
	wideJPEG(t, filepath.Join(dir, "images", "r.jpg"), 200)
	out, _ := renderDir(t, dir)
	return out, fileList(t, out)
}

func precacheList(t *testing.T, files map[string][]byte) []string {
	t.Helper()
	m := regexp.MustCompile(`const FILES = (\[.*\]);`).FindStringSubmatch(string(files["sw.js"]))
	if m == nil {
		t.Fatal("liste FILES introuvable")
	}
	var list []string
	if err := json.Unmarshal([]byte(m[1]), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// Précache : variante 800 px des photos seulement ; toutes les largeurs restent publiées ;
// aucun fichier caché (précache, ni publié).
func TestPrecacheOnly800AndNoDotfiles(t *testing.T) {
	out, files := bigSite(t)
	for _, w := range []string{"800", "1600", "1700"} {
		if files["images/a-main-"+w+".jpg"] == nil {
			t.Errorf("largeur %s non publiée", w)
		}
	}
	list := precacheList(t, files)
	imgs := 0
	for _, f := range list {
		if strings.HasPrefix(f, "images/") {
			imgs++
			if !strings.HasSuffix(f, "-800.jpg") {
				t.Errorf("seule la variante 800 est préchargée : %s", f)
			}
		}
		for _, c := range strings.Split(f, "/") {
			if strings.HasPrefix(c, ".") && c != "." {
				t.Errorf("fichier caché préchargé : %s", f)
			}
		}
		if f != "./" && files[f] == nil {
			t.Errorf("préchargé mais non publié : %s", f)
		}
	}
	if imgs == 0 {
		t.Error("aucune image 800 préchargée")
	}
	_ = filepath.WalkDir(out, func(p string, d os.DirEntry, err error) error {
		if err == nil && p != out && strings.HasPrefix(d.Name(), ".") {
			t.Errorf("fichier caché publié : %s", p)
		}
		return nil
	})
	// repli hors ligne et enregistrement différé
	sw := string(files["sw.js"])
	for _, want := range []string{"function sibling", "saveData", "isImage(url.pathname)"} {
		if !strings.Contains(sw, want) {
			t.Errorf("sw.js sans %q", want)
		}
	}
	js := string(files["assets/topo.js"])
	for _, want := range []string{"requestIdleCallback", "'load'", "saveData"} {
		if !strings.Contains(js, want) {
			t.Errorf("topo.js sans %q", want)
		}
	}
}

// Deux photos de même source : une seule copie publiée, les deux pages y renvoient.
func TestIdenticalImagesPublishedOnce(t *testing.T) {
	_, files := bigSite(t)
	n800 := 0
	for n := range files {
		if strings.HasPrefix(n, "images/") && strings.HasSuffix(n, "-800.jpg") {
			n800++
		}
	}
	if n800 != 2 { // p = q (une copie), r
		t.Errorf("%d fichiers 800 px ; attendu 2 (p et q identiques partagent leur copie)", n800)
	}
	a, b := string(files["secteurs/a.html"]), string(files["secteurs/b.html"])
	if !strings.Contains(b, "images/a-main-800.jpg") {
		t.Error("le secteur b doit référencer la copie de a")
	}
	if strings.Contains(a, "images/b-main") || strings.Contains(b, "images/b-main") {
		t.Error("aucune copie b-main attendue")
	}
	for n, c := range files {
		if !strings.HasSuffix(n, ".html") {
			continue
		}
		for _, ref := range regexp.MustCompile(`images/[^" ,]+\.jpg`).FindAllString(string(c), -1) {
			if files[ref] == nil {
				t.Errorf("%s référence %s, absent", n, ref)
			}
		}
	}
}

// Vignettes des cartes : la variante 480 s'ajoute au srcset, 800/1600/1700 restent.
func TestCardThumbHas480(t *testing.T) {
	_, files := bigSite(t)
	home := string(files["index.html"])
	m := regexp.MustCompile(`class="card"[\s\S]*?srcset="([^"]*)"`).FindStringSubmatch(home)
	if m == nil {
		t.Fatal("carte sans srcset")
	}
	for _, w := range []string{" 480w", " 800w", " 1600w", " 1700w"} {
		if !strings.Contains(m[1], w) {
			t.Errorf("srcset de carte sans %q : %s", w, m[1])
		}
	}
	if files["images/a-main-480.jpg"] == nil {
		t.Error("images/a-main-480.jpg non publié")
	}
	// la photo du secteur n'a pas besoin de la 480
	if sec := string(files["secteurs/a.html"]); strings.Contains(sec, " 480w") {
		t.Error("la page du secteur ne doit pas annoncer de 480w")
	}
}

// Polices du thème : WOFF2 sous-ensemble publiés, aucun TTF ; déclarations avec unicode-range.
func TestBuiltinFontsAreWoff2(t *testing.T) {
	_, files := bigSite(t)
	woff := 0
	for n, b := range files {
		if strings.HasSuffix(n, ".ttf") || strings.HasSuffix(n, ".otf") {
			t.Errorf("police complète publiée : %s", n)
		}
		if strings.HasPrefix(n, "assets/fonts/") && strings.HasSuffix(n, ".woff2") {
			woff++
			if len(b) < 1000 || len(b) > 40000 || string(b[:4]) != "wOF2" {
				t.Errorf("%s : WOFF2 invalide ou pas un sous-ensemble (%d octets)", n, len(b))
			}
		}
	}
	if woff != 6 {
		t.Errorf("%d WOFF2 publiés ; attendu 6", woff)
	}
	css := string(files["assets/style.css"])
	if strings.Contains(css, ".ttf") {
		t.Error("style.css référence encore un TTF")
	}
	faces := regexp.MustCompile(`@font-face\{[^}]*\}`).FindAllString(css, -1)
	if len(faces) != 6 {
		t.Fatalf("%d @font-face ; attendu 6", len(faces))
	}
	for _, f := range faces {
		for _, want := range []string{"font-display:swap", "unicode-range:", `format("woff2")`, ".woff2"} {
			if !strings.Contains(f, want) {
				t.Errorf("@font-face sans %q : %s", want, f)
			}
		}
		u := regexp.MustCompile(`url\("([^"]+)"\)`).FindStringSubmatch(f)
		if u == nil || files["assets/"+u[1]] == nil {
			t.Errorf("police déclarée mais non publiée : %v", u)
		}
	}
	// français complet couvert par la plage : « » ’ … – — € œ Œ é ç, espaces fines, flèches
	ur := regexp.MustCompile(`unicode-range:([^;}]*)`).FindStringSubmatch(faces[0])[1]
	for _, r := range "«»’…–—€œŒéçÀÿ   →←↑↓" {
		if !inUnicodeRange(ur, r) {
			t.Errorf("U+%04X hors de unicode-range", r)
		}
	}
}

func inUnicodeRange(spec string, r rune) bool {
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "U+")
		lo, hi, _ := strings.Cut(part, "-")
		var a, b rune
		if _, err := fmtSscanHex(lo, &a); err != nil {
			continue
		}
		b = a
		if hi != "" {
			if _, err := fmtSscanHex(hi, &b); err != nil {
				continue
			}
		}
		if r >= a && r <= b {
			return true
		}
	}
	return false
}

func fmtSscanHex(s string, r *rune) (int, error) {
	var v int
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			v = v*16 + int(c-'0')
		case c >= 'a' && c <= 'f':
			v = v*16 + int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = v*16 + int(c-'A') + 10
		default:
			return 0, os.ErrInvalid
		}
	}
	*r = rune(v)
	return 1, nil
}

// CLS : les éléments révélés par le JS sont visibles dans le HTML (place réservée) et
// masqués sans JS par un <noscript><style> ; pas de script en ligne.
func TestJsOnlyElementsReserveSpace(t *testing.T) {
	_, files := bigSite(t)
	for _, page := range []string{"index.html", "voies.html", "secteurs/a.html"} {
		s := string(files[page])
		if !strings.Contains(s, "<noscript><style>.js-only,[data-chips],[data-copy]{display:none!important}</style></noscript>") {
			t.Errorf("%s : <noscript><style> absent", page)
		}
		if strings.Contains(s, "<script>") {
			t.Errorf("%s : script en ligne", page)
		}
	}
	for _, c := range []struct{ page, bad string }{
		{"voies.html", `js-only" hidden`}, {"secteurs/a.html", `js-only" hidden`}, {"secteurs/a.html", `hidden data-chips`},
	} {
		if strings.Contains(string(files[c.page]), c.bad) {
			t.Errorf("%s : %q (saut de mise en page quand le JS révèle l'élément)", c.page, c.bad)
		}
	}
	if !strings.Contains(string(files["voies.html"]), `class="filters js-only"`) {
		t.Error("voies.html : filtres absents")
	}
	if strings.Contains(string(files["voies.html"]), `href="assets/sites.css"`) {
		t.Error("sites.css ne doit plus être une feuille bloquante")
	}
	// feuilles bloquantes : style.css et theme.css seulement
	if n := strings.Count(string(files["voies.html"]), `rel="stylesheet"`); n != 2 {
		t.Errorf("%d feuilles de style ; attendu 2", n)
	}
}

func TestMinifyCSS(t *testing.T) {
	cases := map[string]string{
		"a { color: red ; }\n b, c { margin: 0 -1px }":                    "a{color:red;}b,c{margin:0 -1px}",
		"/* c */ .x { /* y */ width: calc(100% - 2px) }":                  ".x{width:calc(100% - 2px)}",
		`a::before { content: "a  b ; { }" }`:                             `a::before{content:"a  b ; { }"}`,
		"div :hover { x: y }":                                             "div :hover{x:y}",
		"@media (min-width: 800px) and (max-width: 900px) { a { b: c } }": "@media (min-width:800px) and (max-width:900px){a{b:c}}",
		"a{color:rgb(0 0 0 / .6)}":                                        "a{color:rgb(0 0 0 / .6)}",
		"a { b: c } /* non fermé":                                         "a { b: c } /* non fermé",
	}
	for in, want := range cases {
		if got := minifyCSS(in); got != want {
			t.Errorf("minifyCSS(%q) = %q ; attendu %q", in, got, want)
		}
	}
}

// Le thème embarqué passe la minification sans perdre de règle.
func TestMinifyKeepsRules(t *testing.T) {
	_, files := bigSite(t)
	css := string(files["assets/style.css"])
	if strings.Contains(css, "/*") || strings.Contains(css, "\n") {
		t.Error("style.css non minifié")
	}
	for _, want := range []string{".route-tip", ".card-media img{width:100%", "@media print"} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css minifié sans %q", want)
		}
	}
}
