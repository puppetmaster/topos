package theme

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestNormalizeHex(t *testing.T) {
	cases := map[string]string{
		"cfff88ff":   "#cfff88", // « # » manquant + alpha opaque
		"#0055D4FF":  "#0055d4",
		"#720072":    "#720072",
		"#11223380":  "#11223380", // alpha non opaque conservé
		"  #ABCDEF ": "#abcdef",
		"":           "",
		"#FFF":       "#ffffff", // forme courte
		"0a5":        "#00aa55",
		"#fffff":     "#fffff", // longueur invalide : laissée telle quelle (refusée ensuite)
	}
	for in, want := range cases {
		if got := NormalizeHex(in); got != want {
			t.Errorf("NormalizeHex(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBandStyleForms(t *testing.T) {
	var c Colors
	src := `
bands:
  "5": "#008000"
  "6": { bg: "0055d4ff", text: "#FFFFFF" }
  "?": { bg: "#cccccc" }
`
	if err := yaml.Unmarshal([]byte(src), &c); err != nil {
		t.Fatal(err)
	}
	th := &Theme{Colors: c}
	checks := []struct{ band, bg, text string }{
		{"5", "#008000", TextOn("#008000")}, // forme courte : texte automatique
		{"6", "#0055d4", "#ffffff"},         // forme complète
		{"?", "#cccccc", TextOn("#cccccc")}, // texte absent : automatique
		{"x", "#cccccc", TextOn("#cccccc")}, // bande inconnue → « ? »
	}
	for _, c := range checks {
		if got := th.BandColor(c.band); got != c.bg {
			t.Errorf("BandColor(%q) = %q, want %q", c.band, got, c.bg)
		}
		if got := th.BandText(c.band); got != c.text {
			t.Errorf("BandText(%q) = %q, want %q", c.band, got, c.text)
		}
	}
}

func TestBandStyleRequiresBG(t *testing.T) {
	var c Colors
	if err := yaml.Unmarshal([]byte("bands:\n  \"5\": { text: \"#fff\" }\n"), &c); err == nil {
		t.Fatal("une bande sans bg devrait être refusée")
	}
}

func TestDefaultThemeBands(t *testing.T) {
	th, err := Load(".", "default", false)
	if err != nil {
		t.Fatal(err)
	}
	// couleurs de référence du topo de Bouilland, sauf le texte des bandes 3 et 7 (noir : le blanc
	// ne donnait que 1,6:1 et 2,9:1 ; chaque bande doit atteindre 4,5:1, WCAG AA)
	want := map[string][2]string{
		"2": {"#cfff88", "#000000"}, "3": {"#e7b9ff", "#000000"}, "4": {"#f1d750", "#000000"},
		"5": {"#008000", "#ffffff"}, "6": {"#0055d4", "#ffffff"}, "7": {"#ff6600", "#000000"},
		"8": {"#800000", "#ffffff"}, "9": {"#720072", "#ffffff"}, "?": {"#cccccc", "#000000"},
	}
	for b, w := range want {
		if th.BandColor(b) != w[0] || th.BandText(b) != w[1] {
			t.Errorf("bande %s = %s/%s, want %s/%s", b, th.BandColor(b), th.BandText(b), w[0], w[1])
		}
		if r := contrastRatio(th.BandColor(b), th.BandText(b)); r < 4.5 {
			t.Errorf("bande %s : contraste %.2f:1 (4,5:1 au moins)", b, r)
		}
	}
}

// Un niveau a la même couleur dans tous les styles embarqués : seul le ton change (même teinte à 25° près), et le texte
// reste lisible (WCAG AA). « Old school » est à l'encre noire : ses niveaux n'ont pas de couleur.
func TestVariantBandsStandard(t *testing.T) {
	hue := func(h string) float64 {
		r, g, b := parseHex(h)
		return math.Mod(math.Atan2(math.Sqrt(3)*(g-b), 2*r-g-b)*180/math.Pi+360, 360)
	}
	def, err := Load(".", "default", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range Variants() {
		th, err := Load(t.TempDir(), v.Name, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range []string{"2", "3", "4", "5", "6", "7", "8", "9"} {
			c := th.BandColor(b)
			if d := math.Abs(hue(c) - hue(def.BandColor(b))); min(d, 360-d) > 25 && !th.Look.Schema {
				t.Errorf("%s, bande %s : %s n'est pas la couleur standard %s (%.0f° d'écart)", v.Name, b, c, def.BandColor(b), min(d, 360-d))
			}
			if r := contrastRatio(c, th.BandText(b)); r < 4.5 {
				t.Errorf("%s, bande %s : contraste %.2f:1 (4,5:1 au moins)", v.Name, b, r)
			}
		}
		_ = th.Close()
	}
}

// contrastRatio : rapport de contraste WCAG de deux couleurs « #rrggbb ».
func contrastRatio(a, b string) float64 {
	lum := func(h string) float64 {
		var c [3]float64
		for i := range c {
			v, _ := strconv.ParseInt(h[1+2*i:3+2*i], 16, 32)
			f := float64(v) / 255
			if f <= 0.03928 {
				c[i] = f / 12.92
			} else {
				c[i] = math.Pow((f+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

func TestUserThemeOverridesOneBand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("colors:\n  bands:\n    \"6\": \"#123456\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := Load(dir, ".", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := th.BandColor("6"); got != "#123456" {
		t.Errorf("bande 6 surchargée = %q", got)
	}
	if got := th.BandColor("7"); got != "#ff6600" {
		t.Errorf("bande 7 héritée du thème embarqué = %q", got)
	}
}

func writeTheme(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// F03 : un lien symbolique du thème qui sort de son dossier n'est jamais lu ni exporté.
func TestThemeOutgoingSymlinkRefused(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	topo := t.TempDir()
	writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": "name: th\n"})
	for _, l := range []string{"web/assets/leak.css", "typst/leak.typ", "fonts/leak.ttf"} {
		p := filepath.Join(topo, "th", l)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, p); err != nil {
			t.Fatal(err)
		}
	}
	// lien relatif qui remonte hors du thème
	if err := os.Symlink("../../../"+filepath.Base(filepath.Dir(secret))+"/secret.txt", filepath.Join(topo, "th", "web", "up.css")); err != nil {
		t.Fatal(err)
	}
	th, err := Load(topo, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"web/assets/leak.css", "typst/leak.typ", "fonts/leak.ttf", "web/up.css"} {
		if b, err := th.ReadFile(f); err == nil {
			t.Errorf("ReadFile(%s) a lu %q hors du thème", f, b)
		}
	}
	out, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	if err := th.Export("fonts", out); err == nil {
		t.Error("Export aurait dû échouer sur un lien sortant")
	}
	if _, err := os.Stat(filepath.Join(out.Name(), "fonts", "leak.ttf")); err == nil {
		t.Error("le fichier visé par le lien a été exporté")
	}
}

// Un lien interne au thème (qui reste dans son dossier) reste utilisable.
func TestThemeInternalSymlinkAllowed(t *testing.T) {
	topo := t.TempDir()
	writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": "name: th\n", "web/assets/a.css": "body{}"})
	if err := os.Symlink("a.css", filepath.Join(topo, "th", "web", "assets", "b.css")); err != nil {
		t.Fatal(err)
	}
	th, err := Load(topo, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := th.ReadFile("web/assets/b.css"); err != nil || string(b) != "body{}" {
		t.Errorf("lien interne : %q %v", b, err)
	}
}

// F03 : un thème hors du dossier du topo exige --allow-external-theme.
func TestExternalThemeNeedsOptIn(t *testing.T) {
	topo := t.TempDir()
	ext := t.TempDir()
	writeTheme(t, ext, map[string]string{"theme.yaml": "name: ext\n"})
	if _, err := Load(topo, ext, false); err == nil {
		t.Error("thème à chemin absolu hors du topo accepté")
	}
	rel, _ := filepath.Rel(topo, ext)
	if _, err := Load(topo, rel, false); err == nil {
		t.Error("thème « ../… » accepté")
	}
	if _, err := Load(topo, ext, true); err != nil {
		t.Errorf("thème externe refusé malgré l'option : %v", err)
	}
	// un lien dans le topo vers un thème extérieur est un thème extérieur
	if err := os.Symlink(ext, filepath.Join(topo, "lien")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(topo, "lien", false); err == nil {
		t.Error("lien vers un thème extérieur accepté")
	}
	// thème dans le topo : accepté
	writeTheme(t, filepath.Join(topo, "mien"), map[string]string{"theme.yaml": "name: mien\n"})
	if _, err := Load(topo, "mien", false); err != nil {
		t.Errorf("thème du topo refusé : %v", err)
	}
}

// F10 : couleurs et polices validées au chargement.
func TestThemeValueValidation(t *testing.T) {
	bad := map[string]string{
		"accent":       "colors:\n  accent: \"red\"\n",
		"injection":    "colors:\n  accent: \"#fff;}</style><script>alert(1)</script>\"\n",
		"bande":        "colors:\n  bands:\n    \"6\": \"#12345\"\n",
		"bande texte":  "colors:\n  bands:\n    \"6\": { bg: \"#123456\", text: \"url(x)\" }\n",
		"nom bande":    "colors:\n  bands:\n    \"a;b\": \"#123456\"\n",
		"police":       "fonts:\n  title: \"x\\\"}</style>\"\n",
		"police vide":  "fonts:\n  body: \"\"\n",
		"badge":        "colors:\n  badge: \"#12\"\n",
		"halo couleur": "pitches:\n  halo:\n    color: \"red\"\n",
		"halo alpha":   "pitches:\n  halo:\n    color: \"#00000080\"\n",
		"halo largeur": "pitches:\n  halo:\n    width: 99\n",
		"halo négatif": "pitches:\n  halo:\n    width: -1\n",
		"halo opacité": "pitches:\n  halo:\n    opacity: 1.5\n",
	}
	for name, y := range bad {
		topo := t.TempDir()
		writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": y})
		if _, err := Load(topo, "th", false); err == nil {
			t.Errorf("%s : thème invalide accepté", name)
		}
	}
	good := "colors:\n  accent: \"1F6FB5\"\n  badge: \"#fff\"\n  bands:\n    \"6\": { bg: \"#0055D4FF\", text: \"#11223380\" }\n    \"7\": \"#0af\"\nfonts:\n  title: \"Open Sans\"\n"
	topo := t.TempDir()
	writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": good})
	th, err := Load(topo, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Colors.Badge != "#ffffff" || th.BandColor("7") != "#00aaff" {
		t.Errorf("couleurs #rgb : %q %q", th.Colors.Badge, th.BandColor("7"))
	}
	if th.Colors.Accent != "#1f6fb5" || th.BandColor("6") != "#0055d4" || th.BandText("6") != "#11223380" {
		t.Errorf("valeurs normalisées : %q %q %q", th.Colors.Accent, th.BandColor("6"), th.BandText("6"))
	}
}

func TestThemeTextScale(t *testing.T) {
	// défauts du thème embarqué
	th, err := Load(t.TempDir(), "default", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Text != (Text{Grade: 1, Name: 1, Badge: 1}) {
		t.Errorf("défauts : %+v", th.Text)
	}
	// fusion par clé : une clé absente garde sa valeur
	topo := t.TempDir()
	writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": "text:\n  grade: 1.5\n  badge: 0.8\n"})
	th, err = Load(topo, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Text != (Text{Grade: 1.5, Name: 1, Badge: 0.8}) {
		t.Errorf("fusion : %+v", th.Text)
	}
	// bornes [0,3 ; 3] incluses ; hors bornes refusé
	for _, y := range []string{"0.3", "3", "3.0", "1"} {
		writeTheme(t, filepath.Join(topo, "ok"), map[string]string{"theme.yaml": "text:\n  name: " + y + "\n"})
		if _, err := Load(topo, "ok", false); err != nil {
			t.Errorf("%s refusé : %v", y, err)
		}
	}
	for _, y := range []string{"0.29", "3.01", "0", "-1", ".nan", ".inf"} {
		for _, k := range []string{"grade", "name", "badge"} {
			writeTheme(t, filepath.Join(topo, "bad"), map[string]string{"theme.yaml": "text:\n  " + k + ": " + y + "\n"})
			if _, err := Load(topo, "bad", false); err == nil || !strings.Contains(err.Error(), "text."+k) {
				t.Errorf("text.%s = %s accepté (%v)", k, y, err)
			}
		}
	}
}

func TestCloseReleasesUserTheme(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("name: Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := Load(dir, ".", false)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := th.ReadFile("extra.txt"); err != nil || string(b) != "ok" {
		t.Fatalf("lecture avant Close : %q %v", b, err)
	}
	if err := th.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := th.ReadFile("extra.txt"); err == nil {
		t.Fatal("lecture après Close : le dossier est encore ouvert")
	}
	if err := th.Close(); err != nil { // idempotent
		t.Fatal(err)
	}
}

func TestThemeBelayDefault(t *testing.T) {
	th, err := Load(t.TempDir(), "default", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Belay.Default != "relais" || th.BelayDefault() != "relais" {
		t.Errorf("défaut embarqué : %+v", th.Belay)
	}
	topo := t.TempDir()
	for _, id := range []string{"relais", "moulinette", "rappel", "chaine", "non_relie", "arbre", "sommet", "a_equiper"} {
		writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": "belay:\n  default: " + id + "\n"})
		th, err := Load(topo, "th", false)
		if err != nil || th.BelayDefault() != id {
			t.Errorf("%s : %v", id, err)
		}
	}
	for _, v := range []string{"lune", "\"\"", "Relais", "\"x}</style>\""} {
		writeTheme(t, filepath.Join(topo, "bad"), map[string]string{"theme.yaml": "belay:\n  default: " + v + "\n"})
		if _, err := Load(topo, "bad", false); err == nil || !strings.Contains(err.Error(), "belay.default") {
			t.Errorf("belay.default = %s accepté (%v)", v, err)
		}
	}
	writeTheme(t, filepath.Join(topo, "bad"), map[string]string{"theme.yaml": "belay:\n  defaut: rappel\n"})
	if _, err := Load(topo, "bad", false); err == nil {
		t.Error("clé inconnue acceptée")
	}
}

func TestThemePitchHalo(t *testing.T) {
	th, err := Load(t.TempDir(), "default", false)
	if err != nil {
		t.Fatal(err)
	}
	h := th.Pitches.Halo
	if !h.Visible() || h.Color != "#1c1c1c" || h.Width != 2.3 || h.Opacity != 0.9 {
		t.Errorf("halo par défaut : %+v", h)
	}
	// un thème local ne réécrit que ce qu'il donne ; width: 0 supprime le halo
	topo := t.TempDir()
	writeTheme(t, filepath.Join(topo, "th"), map[string]string{"theme.yaml": "pitches:\n  halo:\n    color: \"#FFF\"\n    opacity: 0.6\n"})
	th, err = Load(topo, "th", false)
	if err != nil {
		t.Fatal(err)
	}
	if h := th.Pitches.Halo; h.Color != "#ffffff" || h.Width != 2.3 || h.Opacity != 0.6 {
		t.Errorf("halo local : %+v", h)
	}
	writeTheme(t, filepath.Join(topo, "th0"), map[string]string{"theme.yaml": "pitches:\n  halo:\n    width: 0\n"})
	th, err = Load(topo, "th0", false)
	if err != nil {
		t.Fatal(err)
	}
	if th.Pitches.Halo.Visible() {
		t.Error("width: 0 doit supprimer le halo")
	}
}

func TestHaloOn(t *testing.T) {
	for hex, want := range map[string]string{
		"#f1d750": HaloDark, "#cfff88": HaloDark, "#e7b9ff": HaloDark, "#cccccc": HaloDark, // jaune, vert pomme, lilas, gris
		"#008000": "#ffffff", "#0055d4": "#ffffff", "#ff6600": "#ffffff", "#800000": "#ffffff", "#720072": "#ffffff",
	} {
		if got := HaloOn(hex); got != want {
			t.Errorf("HaloOn(%s) = %s, attendu %s", hex, got, want)
		}
	}
}
