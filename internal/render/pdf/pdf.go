// Package pdf génère build/pdf/data.json puis appelle typst pour produire le PDF.
package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// DefaultTypstTimeout est la durée maximale d'un appel à typst.
const DefaultTypstTimeout = 5 * time.Minute

func typstTimeout(rc *render.Context) time.Duration {
	if rc.TypstTimeout > 0 {
		return rc.TypstTimeout
	}
	if v := os.Getenv("TOPO_TYPST_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return DefaultTypstTimeout
}

// MaxPreviewPages : nombre maximal de pages rendues par un aperçu.
const MaxPreviewPages = 12

// Scopes de data.json (champ "scope", lu par le gabarit) ; "" = document complet.
const (
	ScopeFront  = "front"
	ScopeSector = "sector"
	ScopeSample = "sample"
)

// ParseScope décode rc.PDFScope : "" (complet), "front", "sample" ou
// "sector:<slug>" (slug valide).
func ParseScope(s string) (kind, slug string, err error) {
	switch {
	case s == "":
		return "", "", nil
	case s == ScopeFront || s == ScopeSample:
		return s, "", nil
	case strings.HasPrefix(s, "sector:"):
		slug = strings.TrimPrefix(s, "sector:")
		if !model.ValidSlug(slug) {
			return "", "", fmt.Errorf("périmètre : identifiant de secteur invalide %q", slug)
		}
		return ScopeSector, slug, nil
	}
	return "", "", fmt.Errorf("périmètre inconnu %q (front, sample ou sector:<slug>)", s)
}

// sampleSector choisit le secteur le plus représentatif du thème : parmi ceux
// qui ont une photo portant au moins un tracé, celui dont les voies couvrent le
// plus de bandes de cotation (le premier en cas d'égalité) ; à défaut, le
// premier qui a une photo, sinon le premier.
func sampleSector(secs []*model.Sector) *model.Sector {
	var best, withPhoto *model.Sector
	bestN := 0
	for _, s := range secs {
		if len(s.Photos) == 0 {
			continue
		}
		if withPhoto == nil {
			withPhoto = s
		}
		bands := map[string]bool{}
		drawn := false
		for _, r := range s.Routes {
			bands[r.Parsed.Band] = true
			if r.Line != nil && len(r.Line.Points) >= 2 {
				drawn = true
			}
		}
		if drawn && len(bands) > bestN {
			best, bestN = s, len(bands)
		}
	}
	switch {
	case best != nil:
		return best
	case withPhoto != nil:
		return withPhoto
	case len(secs) > 0:
		return secs[0]
	}
	return nil
}

// Renderer est le rendu PDF (via Typst).
type Renderer struct{}

// Name implémente render.Renderer.
func (Renderer) Name() string { return "pdf" }

// Render implémente render.Renderer.
func (Renderer) Render(ctx context.Context, rc *render.Context) error {
	// build/pdf est recréé à chaque génération (comme build/site) : tout ce qui
	// s'y trouvait, liens symboliques compris, est supprimé sans être suivi.
	root, err := safefs.ResetDir(rc.OutDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	rc.Out = root
	defer func() { rc.Out = nil }()
	data, err := BuildData(rc)
	if err != nil {
		return err
	}
	js, err := json.MarshalIndent(data, "", " ")
	if err != nil {
		return err
	}
	if err := safefs.WriteFile(root, "data.json", js, 0o644); err != nil {
		return err
	}
	// Gabarit(s) Typst du thème, aplatis à côté de data.json ; polices.
	for _, f := range rc.Theme.Files("typst") {
		b, err := rc.Theme.ReadFile(f)
		if err != nil {
			return err
		}
		if err := safefs.WriteFile(root, filepath.Base(f), b, 0o644); err != nil {
			return err
		}
	}
	if err := rc.Theme.Export("fonts", root); err != nil {
		return err
	}
	typst, err := exec.LookPath("typst")
	if err != nil {
		return fmt.Errorf("typst introuvable dans le PATH (nécessaire pour le PDF) : %w", err)
	}
	// Dossiers de paquets vides : un gabarit de thème ne peut rien importer de local.
	pkgs := ".packages"
	for _, d := range []string{pkgs + "/local", pkgs + "/cache"} {
		if err := safefs.MkdirAll(root, d, 0o755); err != nil {
			return err
		}
	}
	out := rc.Topo.Slug + ".pdf"
	args := []string{
		"compile", "--root", rc.OutDir, "--font-path", filepath.Join(rc.OutDir, "fonts"), "--ignore-system-fonts",
		"--package-path", filepath.Join(rc.OutDir, pkgs, "local"),
		"--package-cache-path", filepath.Join(rc.OutDir, pkgs, "cache"),
	}
	if rc.PreviewPPI > 0 {
		// aperçu : une image par page, au plus MaxPreviewPages
		out = "p-{0p}.png"
		args = append(args, "--format", "png", "--ppi", strconv.Itoa(rc.PreviewPPI),
			"--pages", "1-"+strconv.Itoa(MaxPreviewPages))
	}
	args = append(args, "topo.typ", out)
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	cmd := exec.CommandContext(tctx, typst, args...)
	cmd.Dir = rc.OutDir
	// Typst n'a pas d'option « hors ligne » : les paquets @preview sont téléchargés
	// au besoin. On le prive de réseau en le faisant passer par un proxy inexistant.
	cmd.Env = append(os.Environ(),
		"HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "ALL_PROXY=http://127.0.0.1:1",
		"http_proxy=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1", "all_proxy=http://127.0.0.1:1",
		"NO_PROXY=", "no_proxy=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("typst compile : délai dépassé (%s) ; TOPO_TYPST_TIMEOUT ou --typst-timeout pour l'allonger", typstTimeout(rc))
		}
		return fmt.Errorf("typst compile : %w\n%s", err, stderr.String())
	}
	if s := strings.TrimSpace(stderr.String()); s != "" {
		rc.Logf("typst : %s", s)
	}
	if rc.PreviewPPI == 0 {
		rc.Logf("PDF : %s", filepath.Join(rc.OutDir, out))
	}
	return nil
}

// ---- données passées au gabarit Typst ----

// Data est le contenu de data.json.
type Data struct {
	Title       string            `json:"title"`
	Subtitle    string            `json:"subtitle"`
	Date        string            `json:"date"`
	Scope       string            `json:"scope,omitempty"` // aperçu partiel : front | sector | sample (absent : complet)
	Lang        string            `json:"lang"`
	License     string            `json:"license"`
	LicenseURL  string            `json:"license_url"`
	Paper       string            `json:"paper"`
	Orientation string            `json:"orientation"`
	Labels      map[string]string `json:"labels"`
	Fonts       theme.Fonts       `json:"fonts"`
	Colors      map[string]string `json:"colors"`
	Bands       []Band            `json:"bands"`
	Cover       string            `json:"cover"`
	CoverTitle  bool              `json:"cover_title"`
	Panorama    *Panorama         `json:"panorama"`
	Intro       string            `json:"intro"`
	Authors     []Credit          `json:"authors"`
	Openers     []string          `json:"openers"`
	Sectors     []Sector          `json:"sectors"`
	Index       []IndexEntry      `json:"index"`
}

// Band : couleur d'une bande de cotation.
type Band struct {
	Key   string `json:"key"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

// Panorama image d'ensemble.
type Panorama struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
}

// Credit rôle + noms.
type Credit struct {
	Role  string   `json:"role"`
	Names []string `json:"names"`
}

// Sector secteur.
type Sector struct {
	Name          string         `json:"name"`
	Slug          string         `json:"slug"`
	Description   string         `json:"description"`
	Approach      string         `json:"approach"`
	Orientation   string         `json:"orientation"`
	NumRoutes     int            `json:"num_routes"`
	Histogram     []HistBar      `json:"histogram"`
	Photos        []Photo        `json:"photos"`
	Illustrations []Illustration `json:"illustrations"`
	Routes        []Route        `json:"routes"`
}

// HistBar : voies d'une bande.
type HistBar struct {
	Band  string `json:"band"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

// Photo avec ses tracés.
type Photo struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	NoTitle bool   `json:"no_title"`
	// Overlay : full | badges | none (ce que le gabarit dessine sur la photo).
	Overlay string `json:"overlay"`
	// TextScale : facteurs effectifs (thème × photo) de la taille des cotations,
	// des noms et des pastilles ; 1 = taille de base. Le gabarit applique le
	// facteur après les bornes min/max de la taille de base.
	TextScale TextScale `json:"text_scale"`
	Lines     []Line    `json:"lines"`
	// Legend : types de relais à légender sous la photo (vide : aucune légende,
	// toujours le cas hors overlay full).
	Legend []LegendItem `json:"legend"`
}

// TextScale : facteurs de taille du texte d'une photo.
type TextScale struct {
	Grade float64 `json:"grade"`
	Name  float64 `json:"name"`
	Badge float64 `json:"badge"`
}

// Illustration décorative.
type Illustration struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
}

// Relay : un relais (position normalisée) et son type (internal/belay).
type Relay struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Type string  `json:"type"`
}

// LegendItem : un type de relais utilisé sur la photo, avec son libellé.
type LegendItem struct {
	Type  string `json:"type"`
	Label string `json:"label"`
}

// Line : tracé d'une voie (coordonnées normalisées ; segments = c1x c1y c2x c2y x y).
type Line struct {
	Num      string       `json:"num"`
	Color    string       `json:"color"`
	Text     string       `json:"text"`
	Dotted   bool         `json:"dotted"`
	Start    [2]float64   `json:"start"`
	Segs     [][6]float64 `json:"segs"`
	Relays   []Relay      `json:"relays"`
	Label    [2]float64   `json:"label"`
	Grade    string       `json:"grade"`
	GradePos [2]float64   `json:"grade_pos"`
	// Nom écrit le long du tracé : texte, ligne de base (polyligne normalisée,
	// dans le sens de lecture) et corps en fraction de la largeur de la photo.
	// Absents : pas de nom. name_size est le corps de base (réduction automatique
	// comprise, sans le facteur utilisateur), name_factor le facteur thème ×
	// photo × voie à appliquer ensuite.
	NameText   string       `json:"name_text,omitempty"`
	NamePath   [][2]float64 `json:"name_path,omitempty"`
	NameSize   float64      `json:"name_size,omitempty"`
	NameFactor float64      `json:"name_factor,omitempty"`
}

// Route voie ; Desc est du balisage Typst (Markdown converti), le reste du texte brut.
type Route struct {
	Num     string `json:"num"`
	Name    string `json:"name"`
	Grade   string `json:"grade"`
	Band    string `json:"band"`
	Color   string `json:"color"`
	Text    string `json:"text"`
	Desc    string `json:"desc"`
	Openers string `json:"openers"`
	Meta    string `json:"meta"`
	Status  string `json:"status"`
}

// IndexEntry : ligne de l'index alphabétique.
type IndexEntry struct {
	Name   string `json:"name"`
	Num    string `json:"num"`
	Grade  string `json:"grade"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Sector string `json:"sector"`
	Slug   string `json:"slug"`
}

// BuildData prépare les images et le modèle résolu pour Typst.
func BuildData(rc *render.Context) (*Data, error) {
	t := rc.Topo
	kind, slug, err := ParseScope(rc.PDFScope)
	if err != nil {
		return nil, err
	}
	var chosen *model.Sector // secteur rendu par les périmètres sector et sample
	switch kind {
	case ScopeSector:
		if chosen = t.Sector(slug); chosen == nil {
			return nil, fmt.Errorf("secteur %q introuvable", slug)
		}
	case ScopeSample:
		if chosen = sampleSector(t.Sectors); chosen == nil {
			return nil, errors.New("aucun secteur à montrer")
		}
	}
	front := kind == "" || kind == ScopeFront // couverture, présentation, crédits
	root := rc.Out
	if root == nil {
		var err error
		if root, err = safefs.OpenDir(rc.OutDir); err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }() // rien en attente d'écriture
	}
	if err := safefs.RemoveAll(root, "img"); err != nil {
		return nil, err
	}
	// fichier PDF-prêt : max 3000 px de large, JPEG q85. name ne contient que
	// des identifiants validés (slug de secteur, id de photo).
	maxW := 3000
	if rc.PreviewPPI > 0 {
		maxW = 1800 // un aperçu n'a pas besoin de la pleine définition
	}
	prep := func(src, name string) (string, int, int, error) {
		v, err := rc.Cache.Resize(src, maxW, 85)
		if err != nil {
			return "", 0, 0, err
		}
		if err := rc.Cache.CopyTo(root, "img/"+name+".jpg", v); err != nil {
			return "", 0, 0, err
		}
		return "img/" + name + ".jpg", v.Width, v.Height, nil
	}

	d := &Data{
		Scope: kind,
		Title: t.Title, Subtitle: t.Subtitle, Lang: t.Lang, License: t.License,
		LicenseURL: licenseURL(t.License), Paper: t.PDF.Paper, Orientation: t.PDF.Orientation,
		Date: formatDate(t.Date, t.Lang), Labels: labels(t.Lang), Fonts: rc.Theme.Fonts,
		CoverTitle: t.ShowCoverTitle(), Authors: []Credit{}, Openers: []string{}, Sectors: []Sector{}, Index: []IndexEntry{},
		Colors: map[string]string{
			"text": rc.Theme.Colors.Text, "muted": rc.Theme.Colors.Muted,
			"background": rc.Theme.Colors.Background, "accent": rc.Theme.Colors.Accent, "badge": rc.Theme.Colors.Badge,
		},
	}
	keys := append(t.System.Bands(), "?")
	for _, k := range keys {
		d.Bands = append(d.Bands, Band{k, rc.Theme.BandColor(k), rc.Theme.BandText(k)})
	}
	if t.Cover != "" && front {
		f, _, _, err := prep(t.CoverAbs, "cover")
		if err != nil {
			return nil, err
		}
		d.Cover = f
	}
	if t.Panorama != nil && front {
		f, w, h, err := prep(t.Panorama.Abs, "panorama")
		if err != nil {
			return nil, err
		}
		d.Panorama = &Panorama{f, w, h, mdtypst.Inline(t.Panorama.Caption)}
	}
	if front {
		d.Intro = mdtypst.Blocks(t.Intro)
	}
	for _, a := range t.Authors {
		d.Authors = append(d.Authors, Credit{Role: a.Role, Names: append([]string{}, a.Names...)})
	}
	d.Openers = append(d.Openers, t.Openers()...)

	unknownOpener := labels(t.Lang)["unknown"]
	for _, s := range t.Sectors {
		if !model.ValidSlug(s.Slug) {
			return nil, fmt.Errorf("identifiant de secteur invalide %q", s.Slug)
		}
		ds := Sector{
			Name: s.Name, Slug: s.Slug, Description: mdtypst.Blocks(s.Description),
			Approach: mdtypst.Inline(s.Approach), Orientation: s.Orientation, NumRoutes: len(s.Routes),
			Histogram: []HistBar{}, Photos: []Photo{}, Illustrations: []Illustration{}, Routes: []Route{},
		}
		for _, h := range t.Histogram(s) {
			ds.Histogram = append(ds.Histogram, HistBar{h.Band, rc.Theme.BandColor(h.Band), h.Count})
		}
		if kind == ScopeFront {
			d.Sectors = append(d.Sectors, ds) // la table des secteurs seule : ni photos ni voies
			continue
		}
		if chosen != nil && s != chosen {
			continue
		}
		for i := range s.Photos {
			p := &s.Photos[i]
			if !model.ValidID(p.ID) {
				return nil, fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, p.ID)
			}
			f, w, h, err := prep(p.Abs, fmt.Sprintf("%s-%s", s.Slug, p.ID))
			if err != nil {
				return nil, err
			}
			dp := Photo{ID: p.ID, File: f, Width: w, Height: h, Caption: mdtypst.Inline(p.Caption), Credit: p.Credit, NoTitle: p.NoTitle, Overlay: p.EffOverlay(), Lines: []Line{}, Legend: []LegendItem{}}
			sc := render.PhotoScales(rc.Theme, p)
			dp.TextScale = TextScale{Grade: sc.Grade, Name: sc.Name, Badge: sc.Badge}
			lvs := render.Lines(rc, s, p)
			if dp.Overlay == model.OverlayFull {
				for _, id := range render.LegendTypes(lvs) {
					dp.Legend = append(dp.Legend, LegendItem{Type: id, Label: belay.Label(id, t.Lang)})
				}
			}
			for _, lv := range lvs {
				l := Line{Num: lv.Route.Num, Color: lv.Color, Text: lv.TextColor, Dotted: lv.Dotted,
					Label: [2]float64{lv.Label.X, lv.Label.Y}, Segs: [][6]float64{}, Relays: []Relay{},
					Grade: lv.Grade, GradePos: [2]float64{lv.GradePos.X, lv.GradePos.Y}}
				l.Start = [2]float64{lv.Segs[0].P0.X, lv.Segs[0].P0.Y}
				for _, sg := range lv.Segs {
					l.Segs = append(l.Segs, [6]float64{sg.C1.X, sg.C1.Y, sg.C2.X, sg.C2.Y, sg.P1.X, sg.P1.Y})
				}
				for _, r := range lv.Relays {
					l.Relays = append(l.Relays, Relay{X: r.Pos.X, Y: r.Pos.Y, Type: r.Type})
				}
				if lv.NameText != "" && len(lv.NamePath) >= 2 {
					l.NameText, l.NameFactor = lv.NameText, lv.NameFactor
					l.NameSize = render.NameFontSize * lv.NameScale / lv.NameFactor
					for _, q := range lv.NamePath {
						l.NamePath = append(l.NamePath, [2]float64{q.X, q.Y})
					}
				}
				dp.Lines = append(dp.Lines, l)
			}
			ds.Photos = append(ds.Photos, dp)
		}
		for i, il := range s.Illustrations {
			f, w, h, err := prep(il.Abs, fmt.Sprintf("%s-illus%d", s.Slug, i))
			if err != nil {
				return nil, err
			}
			ds.Illustrations = append(ds.Illustrations, Illustration{f, w, h, mdtypst.Inline(il.Caption), il.Credit})
		}
		for _, r := range s.Routes {
			color := rc.Theme.BandColor(r.Parsed.Band)
			g := r.Grade
			if g == "" {
				g = "?"
			}
			op := unknownOpener
			if len(r.Openers) > 0 {
				op = strings.Join(r.Openers, ", ")
			}
			dr := Route{
				Num: r.Num, Name: r.Name, Grade: g,
				Band: r.Parsed.Band, Color: color, Text: rc.Theme.BandText(r.Parsed.Band),
				Desc: mdtypst.Inline(r.Description), Openers: op, Meta: meta(r), Status: r.Status,
			}
			ds.Routes = append(ds.Routes, dr)
			d.Index = append(d.Index, IndexEntry{dr.Name, dr.Num, dr.Grade, color, dr.Text, ds.Name, s.Slug})
		}
		d.Sectors = append(d.Sectors, ds)
	}
	sort.SliceStable(d.Index, func(i, j int) bool {
		return model.Slugify(d.Index[i].Name) < model.Slugify(d.Index[j].Name)
	})
	return d, nil
}

func meta(r *model.Route) string {
	var parts []string
	if r.Length > 0 {
		parts = append(parts, fmt.Sprintf("%d m", r.Length))
	}
	if len(r.Pitches) > 0 {
		var ps []string
		for i, p := range r.Pitches {
			s := fmt.Sprintf("L%d %s", i+1, p.Grade)
			if p.Length > 0 {
				s += fmt.Sprintf(" %d m", p.Length)
			}
			ps = append(ps, s)
		}
		parts = append(parts, strings.Join(ps, " · "))
	}
	if r.Status == "closed" {
		parts = append(parts, "fermée")
	}
	return strings.Join(parts, " · ")
}

func licenseURL(l string) string { return model.LicenseURL(l) }

var monthsFR = []string{"Janvier", "Février", "Mars", "Avril", "Mai", "Juin", "Juillet", "Août", "Septembre", "Octobre", "Novembre", "Décembre"}
var monthsEN = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

func formatDate(s, lang string) string {
	var y, m int
	if _, err := fmt.Sscanf(s, "%d-%d", &y, &m); err != nil || m < 1 || m > 12 {
		return s
	}
	names := monthsEN
	if lang == "fr" {
		names = monthsFR
	}
	return fmt.Sprintf("%s %d", names[m-1], y)
}

func labels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{
			"unknown": "Inconnu", "openers": "Les voies ont été ouvertes par :", "credits": "Crédits",
			"published": "Parution", "license": "Document sous licence", "sectors": "Secteurs",
			"index": "Index des voies", "routes": "voies", "page": "p.", "topo_of": "Topo de", "photo": "Photo", "preview": "aperçu",
		}
	}
	return map[string]string{
		"unknown": "Unknown", "openers": "Routes opened by:", "credits": "Credits",
		"published": "Published", "license": "Licensed under", "sectors": "Sectors",
		"index": "Route index", "routes": "routes", "page": "p.", "topo_of": "Topo of", "photo": "Photo", "preview": "preview",
	}
}
