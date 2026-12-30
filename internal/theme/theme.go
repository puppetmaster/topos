// Package theme charge un thème : le thème embarqué sert de base, un dossier de
// thème utilisateur surcharge fichier par fichier.
package theme

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/safefs"
)

var (
	colorRe = regexp.MustCompile(`^#[0-9a-f]{6}([0-9a-f]{2})?$`)
	fontRe  = regexp.MustCompile(`^[\p{L}\p{N} ._'-]{1,64}$`)
	bandRe  = regexp.MustCompile(`^[A-Za-z0-9?]{1,8}$`)
)

// Theme est un thème résolu.
type Theme struct {
	Name string `yaml:"name"`
	// Label, Description : nom et phrase montrés dans l'éditeur (variantes embarquées).
	Label       string `yaml:"label"`
	Description string `yaml:"description"`
	// Base : variante embarquée sur laquelle se pose un thème local (voir Variants) ;
	// vide ou « default » : le thème par défaut.
	Base   string `yaml:"base"`
	Fonts  Fonts  `yaml:"fonts"`
	Colors Colors `yaml:"colors"`
	Text   Text   `yaml:"text"`
	// Lines : style des tracés (épaisseur, trait, liseré), ajustable par photo et par voie.
	Lines model.LineStyle `yaml:"lines"`
	Belay Belay           `yaml:"belay"`
	// Routes : présentation de la liste des voies (PDF et site).
	Routes Routes `yaml:"routes"`
	// Look : traits propres à un style (pastilles, photos en deux tons, motif de fond), PDF et site.
	Look Look `yaml:"look"`
	// Pitches : réglages des grandes voies.
	Pitches Pitches `yaml:"pitches"`
	// PDF : allure du PDF (le format papier et l'orientation sont des réglages du topo).
	PDF PDFStyle `yaml:"pdf"`

	layers []fs.FS // du plus prioritaire au moins prioritaire

	mu    sync.Mutex
	roots []*os.Root // dossiers de thème ouverts (à fermer par Close)
	// dir : dossier d'un thème utilisateur (vide : thème embarqué ou variante)
	dir string

	fontsOnce sync.Once
	faces     []FontFace
}

// Dir : dossier d'un thème utilisateur (gabarits, JavaScript et Typst qui lui sont propres : du code, exécuté
// tel quel dans le site et le PDF) ; vide pour le thème embarqué et ses variantes.
func (t *Theme) Dir() string { return t.dir }

// Close libère les descripteurs des thèmes utilisateur ouverts par Load.
// Le thème ne doit plus être lu après Close.
func (t *Theme) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var err error
	for _, r := range t.roots {
		err = errors.Join(err, r.Close())
	}
	t.roots = nil
	return err
}

// Fonts : familles de polices.
type Fonts struct {
	Title string `yaml:"title" json:"title"`
	Body  string `yaml:"body" json:"body"`
}

// Text : facteurs multiplicatifs de la taille du texte écrit sur les tracés
// (1 = taille de base), valeur par défaut du topo ; chaque photo et chaque voie
// peut l'ajuster (voir model.TextScale).
type Text struct {
	Grade float64 `yaml:"grade" json:"grade"` // cotations sur les tracés
	Name  float64 `yaml:"name" json:"name"`   // noms le long des tracés
	Badge float64 `yaml:"badge" json:"badge"` // pastilles numérotées
}

// Belay : réglages des relais. Default est le type des relais que la voie ne
// précise pas (voir internal/belay).
type Belay struct {
	Default string `yaml:"default" json:"default"`
}

// Routes : présentation de la liste des voies d'un secteur, dans le PDF et sur le site. Layout : une de
// RouteLayouts (vide : classic).
// Font : police de la liste (vide : celle des textes), une de celles du thème.
type Routes struct {
	Layout string `yaml:"layout" json:"layout"`
	Font   string `yaml:"font,omitempty" json:"-"`
}

// RouteLayouts : dispositions de la liste des voies.
//   - classic : une entrée par voie, nom et cotation sur une ligne, description dessous, filet de couleur
//   - trail : parcours balisé, chaque voie marquée d'une marque peinte reliée par un pointillé (Balisage)
//   - legend : légende de carte, pavé numéroté, points de conduite jusqu'à la cotation ; profil de la
//     paroi sous la photo (Relief)
//   - poster : grande pastille ronde portant la cotation (Affiche)
//   - typed : tapée à la machine, chaque voie en un paragraphe : numéro, nom souligné, cotation, description, ouvreurs
//     entre parenthèses (Old school)
var RouteLayouts = []string{"classic", "trail", "legend", "poster", "typed"}

// Look : traits propres à un style, dans le PDF et sur le site.
//   - Badge : forme des pastilles numérotées sur la photo (BadgeShapes ; vide : square)
//   - Duotone : photos des secteurs en deux tons, [foncé, clair] (vide : en couleurs)
//   - Pattern : motif de fond des pages (Patterns ; vide : aucun)
type Look struct {
	Badge   string   `yaml:"badge" json:"badge"`
	Duotone []string `yaml:"duotone,omitempty" json:"duotone,omitempty"`
	Pattern string   `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	// Schema : une photo dont la falaise est dessinée (schema: dans son secteur) est remplacée par son dessin.
	Schema bool `yaml:"schema,omitempty" json:"schema,omitempty"`
}

// BadgeShapes : square (carré arrondi, liseré de couleur), blaze (marque peinte), ring (anneau),
// disc (disque plein). Patterns : contours (courbes de niveau).
var (
	BadgeShapes = []string{"square", "blaze", "ring", "disc"}
	Patterns    = []string{"contours"}
)

// BadgeShape renvoie la forme des pastilles (square si vide).
func (t *Theme) BadgeShape() string {
	if t.Look.Badge == "" {
		return "square"
	}
	return t.Look.Badge
}

// RouteLayout renvoie la disposition de la liste des voies (classic si vide).
func (t *Theme) RouteLayout() string {
	if t.Routes.Layout == "" {
		return "classic"
	}
	return t.Routes.Layout
}

// Pitches : réglages des grandes voies. Labels : écrire « L1 », « L2 »… sur la
// photo, au milieu de chaque longueur (défaut : oui ; false les masque).
type Pitches struct {
	Labels *bool `yaml:"labels"`
	// Halo : bande continue sous toute la grande voie, du pied au sommet.
	Halo Halo `yaml:"halo"`
}

// Halo : la bande translucide qui distingue une grande voie d'une voie d'une
// longueur et unit ses longueurs. Color : #rrggbb ; Width : largeur totale en
// multiple de l'épaisseur du trait (0 : pas de halo) ; Opacity : de 0 à 1.
type Halo struct {
	Color   string  `yaml:"color" json:"color"`
	Width   float64 `yaml:"width" json:"width"`
	Opacity float64 `yaml:"opacity" json:"opacity"`
}

// MaxHaloWidth : borne haute de Halo.Width.
const MaxHaloWidth = 12.0

// Visible indique si le halo se dessine (largeur et opacité non nulles).
func (h Halo) Visible() bool { return h.Width > 0 && h.Opacity > 0 && h.Color != "" }

// PitchLabels indique si les étiquettes de longueurs sont affichées.
func (t *Theme) PitchLabels() bool { return t.Pitches.Labels == nil || *t.Pitches.Labels }

// BelayDefault renvoie le type de relais par défaut du thème (belay.Default si vide).
func (t *Theme) BelayDefault() string {
	if t.Belay.Default == "" {
		return belay.Default
	}
	return t.Belay.Default
}

// PDFStyle : allure du PDF. Scale : échelle des textes et des espacements (MinPDFScale à
// MaxPDFScale) ; Margin : marges en mm (MinPDFMargin à MaxPDFMargin) ; Corners : rayon des
// coins des photos en mm (0 à MaxPDFCorners) ; IllustrationCorners : celui des illustrations
// (0 : coins carrés, le défaut) ; Titles : style des titres (PDFTitleStyles) ;
// Footer : pied de page (PDFFooters).
type PDFStyle struct {
	Scale   float64 `yaml:"scale" json:"scale"`
	Margin  float64 `yaml:"margin" json:"margin"`
	Corners float64 `yaml:"corners" json:"corners"`
	// IllustrationCorners : rayon des coins des illustrations en mm (0 à MaxPDFCorners), PDF et site.
	IllustrationCorners float64 `yaml:"illustration_corners" json:"illustration_corners"`
	Titles              string  `yaml:"titles" json:"titles"`
	Footer              string  `yaml:"footer" json:"footer"`
	// Portrait : pages en format portrait quand le document est en paysage (PDFPortraits) ;
	// leur contenu continue sur autant de pages portrait qu'il faut. Vide : aucune.
	Portrait []string `yaml:"portrait,omitempty" json:"portrait,omitempty"`
}

// Bornes et choix de PDFStyle.
const (
	MinPDFScale   = 0.8
	MaxPDFScale   = 1.25
	MinPDFMargin  = 6.0
	MaxPDFMargin  = 25.0
	MaxPDFCorners = 8.0
)

// PDFTitleStyles : rule (filets de part et d'autre), plain (texte seul), band (bandeau de la
// couleur d'accent), trail (marque blanche et rouge des sentiers, titre à gauche), map (titre à gauche
// sur un filet, comme une carte), poster (grand bandeau foncé, disque de l'accent), frame (cadre noir et son ombre, à gauche). PDFFooters : pages (« 6 / 37 »), number (« 6 »), none.
var (
	PDFTitleStyles = []string{"rule", "plain", "band", "trail", "map", "poster", "frame"}
	PDFFooters     = []string{"pages", "number", "none"}
)

// PDFPortraits : pages que pdf.portrait peut mettre en format portrait dans un document
// paysage (cover : couverture ; intro : présentation du topo et crédits ; site : page
// d'ouverture d'un site ; pages : pages libres des sites ; stats : table des secteurs ;
// index : index alphabétique des voies). Toutes par défaut : en paysage, seuls les
// secteurs le restent (« rotation automatique » de l'éditeur ; vide : tout en paysage).
var PDFPortraits = []string{"cover", "intro", "site", "pages", "stats", "index"}

// Colors : couleurs du thème.
type Colors struct {
	Text       string `yaml:"text"`
	Muted      string `yaml:"muted"`
	Background string `yaml:"background"`
	Accent     string `yaml:"accent"`
	Badge      string `yaml:"badge"`
	// Warning : fond des bandeaux d'interdiction et du sens interdit (texte blanc
	// dessus). Vide : DefaultWarning. Le contraste avec le blanc doit atteindre
	// WarningMinContrast (WCAG AA).
	Warning string               `yaml:"warning"`
	Bands   map[string]BandStyle `yaml:"bands"`
}

// DefaultWarning est la couleur des avertissements quand le thème n'en donne pas
// (thèmes locaux anciens) : un rouge dont le contraste avec le blanc dépasse 7.
const DefaultWarning = "#b3001b"

// WarningMinContrast : contraste minimal (WCAG AA, texte normal) du blanc sur la
// couleur des avertissements.
const WarningMinContrast = 4.5

// WarningColor renvoie la couleur des avertissements (DefaultWarning si vide).
func (t *Theme) WarningColor() string {
	if t.Colors.Warning == "" {
		return DefaultWarning
	}
	return t.Colors.Warning
}

// BandStyle : couleurs d'une bande de cotation. Dans theme.yaml on écrit soit
// une simple couleur de fond ("#008000"), soit { bg: "#008000", text: "#ffffff" }.
// Sans couleur de texte, on prend le blanc ou le noir le plus lisible.
type BandStyle struct {
	BG   string `yaml:"bg"`
	Text string `yaml:"text"`
}

// UnmarshalYAML accepte la forme courte (fond seul) ou la forme complète.
func (b *BandStyle) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		b.BG, b.Text = NormalizeHex(n.Value), ""
		return nil
	}
	var full struct {
		BG   string `yaml:"bg"`
		Text string `yaml:"text"`
	}
	if err := n.Decode(&full); err != nil {
		return err
	}
	if full.BG == "" {
		return i18n.Errorf("ligne %d : couleur de bande sans « bg »", n.Line)
	}
	b.BG, b.Text = NormalizeHex(full.BG), NormalizeHex(full.Text)
	return nil
}

// NormalizeHex écrit une couleur sous la forme "#rrggbb" : ajoute le « # »
// manquant, passe en minuscules, développe #rgb en #rrggbb et retire un canal alpha opaque ("ff").
func NormalizeHex(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" {
		return ""
	}
	h = "#" + strings.TrimPrefix(h, "#")
	if len(h) == 4 { // #rgb -> #rrggbb
		h = string([]byte{'#', h[1], h[1], h[2], h[2], h[3], h[3]})
	}
	if len(h) == 9 && strings.HasSuffix(h, "ff") {
		h = h[:7]
	}
	return h
}

// Load charge le thème "name" : nom embarqué ou chemin (relatif à baseDir, le
// dossier du topo). Un thème est du code (gabarits HTML, JS, Typst) : un dossier
// qui sort de baseDir est refusé sauf si allowExternal est vrai. Les fichiers
// d'un thème utilisateur sont lus par os.Root : un lien symbolique qui sort du
// dossier du thème est refusé. Les couleurs et polices sont validées.
func Load(baseDir, name string, allowExternal bool) (*Theme, error) {
	t, err := newDefault()
	if err != nil {
		return nil, err
	}
	if name == "" || name == "default" {
		return t, t.validate()
	}
	if IsVariant(name) {
		if err := t.addVariant(name); err != nil {
			return nil, err
		}
		return t, t.validate()
	}
	dir := name
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(baseDir, dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, i18n.Errorf("thème %q introuvable (%s)", name, dir)
	}
	if !allowExternal {
		realDir, err1 := filepath.EvalSymlinks(dir)
		realBase, err2 := filepath.EvalSymlinks(baseDir)
		if err1 != nil || err2 != nil || !safefs.Within(realBase, realDir) {
			return nil, fmt.Errorf("thème %q refusé : il se trouve hors du dossier du topo (un thème est du code ; "+
				"n'utilisez --allow-external-theme que pour un thème de confiance)", name)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	// Le dossier reste ouvert tant que le thème est utilisé : Close le libère.
	// Il est fermé ici si le chargement échoue.
	t.roots = append(t.roots, root)
	t.dir = dir
	sub := root.FS()
	// variante de base (clé base) : posée avant le thème local, qui la surcharge
	if base, err := readBase(sub); err != nil {
		_ = t.Close()
		return nil, err
	} else if base != "" && base != "default" {
		if !IsVariant(base) {
			_ = t.Close()
			return nil, i18n.Errorf("thème : base %q inconnue (%s)", base, strings.Join(VariantNames(), ", "))
		}
		if err := t.addVariant(base); err != nil {
			_ = t.Close()
			return nil, err
		}
	}
	t.layers = append([]fs.FS{sub}, t.layers...)
	if err := t.overlayYAML(sub); err != nil {
		_ = t.Close()
		return nil, err
	}
	if err := t.validate(); err != nil {
		_ = t.Close()
		return nil, err
	}
	return t, nil
}

// validate refuse toute valeur de thème qui pourrait sortir du contexte CSS,
// SVG ou Typst où elle est insérée.
func (t *Theme) validate() error {
	color := func(what, v string, allowEmpty bool) error {
		if v == "" && allowEmpty {
			return nil
		}
		if !colorRe.MatchString(v) {
			return i18n.Errorf("thème : couleur %s invalide %q (attendu #rrggbb ou #rrggbbaa)", what, v)
		}
		return nil
	}
	c := &t.Colors
	for _, f := range []struct {
		n string
		v *string
	}{{"text", &c.Text}, {"muted", &c.Muted}, {"background", &c.Background}, {"accent", &c.Accent}, {"badge", &c.Badge}} {
		*f.v = NormalizeHex(*f.v)
		if err := color(f.n, *f.v, false); err != nil {
			return err
		}
	}
	c.Warning = NormalizeHex(c.Warning)
	if c.Warning != "" {
		if err := color("warning", c.Warning, false); err != nil {
			return err
		}
		if len(c.Warning) != 7 {
			return i18n.Errorf("thème : colors.warning %q doit être opaque (#rrggbb)", c.Warning)
		}
		if cr := Contrast("#ffffff", c.Warning); cr < WarningMinContrast {
			return i18n.Errorf("thème : colors.warning %q : contraste %.1f avec le texte blanc, %.1f au moins attendu (WCAG AA)", c.Warning, cr, WarningMinContrast)
		}
	}
	for k, b := range c.Bands {
		if !bandRe.MatchString(k) {
			return i18n.Errorf("thème : nom de bande invalide %q", k)
		}
		if err := color("bands."+k+".bg", b.BG, false); err != nil {
			return err
		}
		if err := color("bands."+k+".text", b.Text, true); err != nil {
			return err
		}
	}
	h := &t.Pitches.Halo
	h.Color = NormalizeHex(h.Color)
	if h.Color != "" && (!colorRe.MatchString(h.Color) || len(h.Color) != 7) {
		return i18n.Errorf("thème : pitches.halo.color invalide %q (attendu #rrggbb ; l'opacité se règle à part)", h.Color)
	}
	if !(h.Width >= 0 && h.Width <= MaxHaloWidth) {
		return i18n.Errorf("thème : pitches.halo.width = %v hors de [0, %v]", h.Width, MaxHaloWidth)
	}
	if !(h.Opacity >= 0 && h.Opacity <= 1) {
		return i18n.Errorf("thème : pitches.halo.opacity = %v hors de [0, 1]", h.Opacity)
	}
	if err := t.Lines.Validate(); err != nil {
		return i18n.Errorf("thème : lines.%w", err)
	}
	for n, v := range map[string]float64{"grade": t.Text.Grade, "name": t.Text.Name, "badge": t.Text.Badge} {
		if !model.ValidTextScale(v) { // NaN refusé aussi
			return i18n.Errorf("thème : text.%s = %v hors de [%v, %v]", n, v, model.MinTextScale, model.MaxTextScale)
		}
	}
	if f := t.Routes.Font; f != "" && (len(f) > 80 || strings.ContainsAny(f, "\"\\;{}<>\n")) {
		return i18n.Errorf("thème : routes.font %q invalide", f)
	}
	if t.Routes.Layout != "" && !slices.Contains(RouteLayouts, t.Routes.Layout) {
		return i18n.Errorf("thème : routes.layout %q inconnu (%s)", t.Routes.Layout, strings.Join(RouteLayouts, "|"))
	}
	if err := t.Look.validate(); err != nil {
		return err
	}
	if !belay.Valid(t.Belay.Default) {
		return i18n.Errorf("thème : belay.default %q inconnu (%s)", t.Belay.Default, strings.Join(belay.IDs(), "|"))
	}
	for n, f := range map[string]string{"title": t.Fonts.Title, "body": t.Fonts.Body} {
		if !fontRe.MatchString(f) {
			return errors.New("thème : police " + n + " invalide " + strconv.Quote(f))
		}
	}
	return t.PDF.Validate()
}

// Validate vérifie les bornes et les choix de l'allure du PDF.
func (p PDFStyle) Validate() error {
	switch {
	case !(p.Scale >= MinPDFScale && p.Scale <= MaxPDFScale):
		return i18n.Errorf("thème : pdf.scale = %v hors de [%v, %v]", p.Scale, MinPDFScale, MaxPDFScale)
	case !(p.Margin >= MinPDFMargin && p.Margin <= MaxPDFMargin):
		return i18n.Errorf("thème : pdf.margin = %v hors de [%v, %v] mm", p.Margin, MinPDFMargin, MaxPDFMargin)
	case !(p.Corners >= 0 && p.Corners <= MaxPDFCorners):
		return i18n.Errorf("thème : pdf.corners = %v hors de [0, %v] mm", p.Corners, MaxPDFCorners)
	case !(p.IllustrationCorners >= 0 && p.IllustrationCorners <= MaxPDFCorners):
		return i18n.Errorf("thème : pdf.illustration_corners = %v hors de [0, %v] mm", p.IllustrationCorners, MaxPDFCorners)
	case !slices.Contains(PDFTitleStyles, p.Titles):
		return i18n.Errorf("thème : pdf.titles %q inconnu (%s)", p.Titles, strings.Join(PDFTitleStyles, "|"))
	case !slices.Contains(PDFFooters, p.Footer):
		return i18n.Errorf("thème : pdf.footer %q inconnu (%s)", p.Footer, strings.Join(PDFFooters, "|"))
	}
	for _, r := range p.Portrait {
		if !slices.Contains(PDFPortraits, r) {
			return i18n.Errorf("thème : pdf.portrait %q inconnu (%s)", r, strings.Join(PDFPortraits, "|"))
		}
	}
	return nil
}

func (t *Theme) overlayYAML(f fs.FS) error {
	b, err := fs.ReadFile(f, "theme.yaml")
	if err != nil {
		return nil // pas de theme.yaml : on garde les valeurs par défaut
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true) // une faute de frappe dans le thème est une erreur
	return dec.Decode(t)  // fusionne dans les valeurs existantes
}

func mustRead(f fs.FS, name string) []byte {
	b, err := fs.ReadFile(f, name)
	if err != nil {
		panic(err)
	}
	return b
}

// ReadFile lit un fichier du thème (surcharge utilisateur prioritaire).
func (t *Theme) ReadFile(name string) ([]byte, error) {
	for _, l := range t.layers {
		b, err := fs.ReadFile(l, name)
		if err == nil {
			return b, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			// p. ex. lien symbolique sortant du dossier du thème : refusé, sans repli
			return nil, i18n.Errorf("fichier de thème %s refusé : %w", name, err)
		}
	}
	return nil, i18n.Errorf("fichier de thème introuvable : %s", name)
}

// Files liste les fichiers (chemins relatifs, séparateur "/") sous prefix, union des couches.
func (t *Theme) Files(prefix string) []string {
	set := map[string]bool{}
	for _, l := range t.layers {
		_ = fs.WalkDir(l, prefix, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				set[p] = true
			}
			return nil
		})
	}
	var out []string
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Export écrit les fichiers du thème sous prefix dans dst (en gardant les
// chemins), sans suivre de lien symbolique.
func (t *Theme) Export(prefix string, dst *os.Root) error {
	for _, f := range t.Files(prefix) {
		b, err := t.ReadFile(f)
		if err != nil {
			return err
		}
		if err := safefs.WriteFile(dst, f, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// band renvoie le style d'une bande (celui de « ? » pour une bande inconnue).
func (t *Theme) band(band string) BandStyle {
	if s, ok := t.Colors.Bands[band]; ok {
		return s
	}
	return t.Colors.Bands["?"]
}

// StyleOf renvoie le style brut d'une bande (texte vide : automatique).
func (t *Theme) StyleOf(band string) BandStyle { return t.band(band) }

// BandColor renvoie la couleur de fond d'une bande.
func (t *Theme) BandColor(band string) string { return t.band(band).BG }

// BandText renvoie la couleur du texte posé sur une bande : celle du thème si
// elle est donnée, sinon le blanc ou le noir le plus lisible.
func (t *Theme) BandText(band string) string {
	if s := t.band(band); s.Text != "" {
		return s.Text
	}
	return TextOn(t.BandColor(band))
}

// TextOn renvoie "#ffffff" ou "#111111" selon le contraste avec le fond hex.
func TextOn(hex string) string {
	r, g, b := parseHex(hex)
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	if l > 0.30 {
		return "#111111"
	}
	return "#ffffff"
}

// HaloDark : liseré des tracés et des textes de couleur claire.
const HaloDark = "#1a1a1a"

// HaloOn renvoie le liseré d'un tracé ou d'un texte de couleur hex posé sur une
// photo : blanc pour une couleur foncée, HaloDark pour une couleur claire
// (luminance > 0,45 : jaune, vert pomme, lilas, gris), qu'un liseré blanc
// noierait dans le calcaire. Même règle dans topo.typ (halo-of) et l'éditeur.
func HaloOn(hex string) string {
	if luminance(hex) > 0.45 {
		return HaloDark
	}
	return "#ffffff"
}

// luminance : luminance relative WCAG d'une couleur hex.
func luminance(hex string) float64 {
	r, g, b := parseHex(hex)
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// Contrast renvoie le rapport de contraste WCAG (1 à 21) entre deux couleurs hex.
func Contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func parseHex(h string) (r, g, b float64) {
	h = strings.TrimPrefix(h, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)
}

func (l *Look) validate() error {
	if l.Badge != "" && !slices.Contains(BadgeShapes, l.Badge) {
		return i18n.Errorf("thème : look.badge %q inconnu (%s)", l.Badge, strings.Join(BadgeShapes, "|"))
	}
	if l.Pattern != "" && !slices.Contains(Patterns, l.Pattern) {
		return i18n.Errorf("thème : look.pattern %q inconnu (%s)", l.Pattern, strings.Join(Patterns, "|"))
	}
	if len(l.Duotone) == 0 {
		return nil
	}
	if len(l.Duotone) != 2 {
		return i18n.Errorf("thème : look.duotone attend deux couleurs [foncée, claire]")
	}
	for i, c := range l.Duotone {
		l.Duotone[i] = NormalizeHex(c)
		if !colorRe.MatchString(l.Duotone[i]) || len(l.Duotone[i]) != 7 {
			return i18n.Errorf("thème : look.duotone : couleur %q invalide (#rrggbb)", c)
		}
	}
	return nil
}
