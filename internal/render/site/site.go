// Package site génère le site web statique (HTML/CSS/JS sans framework).
package site

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Largeurs du srcset et qualité JPEG du site.
var (
	webWidths  = []int{800, 1600, 2400}
	webQuality = 80
)

// Renderer est le rendu du site statique.
type Renderer struct{}

// Name implémente render.Renderer.
func (Renderer) Name() string { return "site" }

// ---- vues passées aux gabarits ----

// Page est le contexte commun à tous les gabarits.
type Page struct {
	Topo            *model.Topo
	Lang            string
	Title           string // <title>
	Root            string // préfixe relatif vers la racine du site ("" ou "../")
	ThemeCSS        template.CSS
	Labels          map[string]string
	Sectors         []*SectorView
	Bands           []BandView
	Cover           *Image
	CoverTitle      bool
	Panorama        *Image
	PanoramaCaption template.HTML
	Intro           template.HTML
	Openers         []string
	Authors         []model.Credit
	LicenseURL      string
	MapURL          string
	Date            string
	Sector          *SectorView // page de secteur
	Prev, Next      *SectorView
	Routes          []*RouteView // page voies.html
	Body            string       // classe du <body>
}

// BandView décrit une bande de cotation (filtres, légende).
type BandView struct{ Key, Color, Text string }

// Image est une image responsive.
type Image struct {
	Src    string // image par défaut
	Srcset string
	W, H   int // dimensions de l'image par défaut
	Alt    string
}

// SectorView est un secteur prêt à afficher.
type SectorView struct {
	Slug, Name, Approach, Orientation string
	Description                       template.HTML
	NumRoutes                         int
	Histogram                         []HistView
	Photos                            []*PhotoView
	Illustrations                     []*IllustrationView
	Routes                            []*RouteView
	Thumb                             *Image
	URL                               string // relatif à la racine du site
}

// HistView : part d'une bande dans le secteur.
type HistView struct {
	Band, Color string
	Count       int
	Pct         float64
}

// PhotoView : photo + tracés.
type PhotoView struct {
	ID       string
	Image    Image
	Caption  template.HTML
	Credit   string
	Aspect   float64
	VBW, VBH int // viewBox du SVG
	Lines    []*LineView
}

// IllustrationView : image décorative d'un secteur, avec légende et crédit.
type IllustrationView struct {
	Image   Image
	Caption template.HTML
	Credit  string
}

// LineView : tracé SVG d'une voie.
type LineView struct {
	RouteID, Num, Label, Band, Color, TextColor string
	Path                                        string
	Dotted                                      bool
	Relays                                      []PctPoint
	LabelPos                                    PctPoint
}

// PctPoint : position en pourcentage de la photo.
type PctPoint struct{ X, Y float64 }

// RouteView : voie.
type RouteView struct {
	ID, Num, Name, Grade, Band, Color, TextColor string
	Desc                                         template.HTML
	Openers, Meta, Status                        string
	Sector                                       *SectorView
	HasLine                                      bool
	Rank                                         int
}

// ---- rendu ----

// Render implémente render.Renderer.
func (Renderer) Render(ctx context.Context, rc *render.Context) error {
	t := rc.Topo
	out := rc.OutDir
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "secteurs"), 0o755); err != nil {
		return err
	}
	b := &builder{rc: rc}
	page, err := b.build()
	if err != nil {
		return err
	}
	if err := b.copyAssets(); err != nil {
		return err
	}
	tpl, err := loadTemplates(rc.Theme)
	if err != nil {
		return err
	}
	write := func(name string, tplName string, p *Page) error {
		var buf bytes.Buffer
		if err := tpl.ExecuteTemplate(&buf, tplName, p); err != nil {
			return fmt.Errorf("gabarit %s : %w", tplName, err)
		}
		dst := filepath.Join(out, filepath.FromSlash(name))
		return os.WriteFile(dst, buf.Bytes(), 0o644)
	}
	page.Body = "home"
	if err := write("index.html", "index", page); err != nil {
		return err
	}
	vp := *page
	vp.Body = "routes"
	vp.Title = page.Labels["route_index"] + " — " + t.Title
	if err := write("voies.html", "voies", &vp); err != nil {
		return err
	}
	for i, s := range page.Sectors {
		sp := *page
		sp.Root = "../"
		sp.Body = "sector"
		sp.Sector = s
		sp.Title = s.Name + " — " + t.Title
		if i > 0 {
			sp.Prev = page.Sectors[i-1]
		}
		if i < len(page.Sectors)-1 {
			sp.Next = page.Sectors[i+1]
		}
		if err := write("secteurs/"+s.Slug+".html", "sector", &sp); err != nil {
			return err
		}
	}
	rc.Logf("site : %s (%d secteurs)", filepath.Join(out, "index.html"), len(page.Sectors))
	return nil
}

type builder struct {
	rc *render.Context
}

func routeID(num string) string {
	n := strings.ReplaceAll(num, "'", "p")
	n = strings.ReplaceAll(n, "’", "p")
	return "voie-" + model.Slugify(n)
}

var md = goldmark.New(goldmark.WithExtensions(extension.Linkify))

func mdBlock(s string) template.HTML {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(s), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(s))
	}
	return template.HTML(buf.String())
}

// mdInline convertit du Markdown en HTML sans le <p> englobant.
func mdInline(s string) template.HTML {
	h := strings.TrimSpace(string(mdBlock(s)))
	h = strings.TrimPrefix(h, "<p>")
	h = strings.TrimSuffix(h, "</p>")
	return template.HTML(h)
}

func (b *builder) images(src, name string) (*Image, error) {
	vs, err := b.rc.Cache.Variants(src, webWidths, webQuality)
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, v := range vs {
		fn := fmt.Sprintf("%s-%d.jpg", name, v.Width)
		if err := imgproc.Copy(filepath.Join(b.rc.OutDir, "images", fn), v.Path); err != nil {
			return nil, err
		}
		parts = append(parts, fmt.Sprintf("images/%s %dw", fn, v.Width))
	}
	// image par défaut : la variante 1600 (ou la plus proche)
	def := vs[0]
	for _, v := range vs {
		if v.Width <= 1600 {
			def = v
		}
	}
	return &Image{
		Src:    fmt.Sprintf("images/%s-%d.jpg", name, def.Width),
		Srcset: strings.Join(parts, ", "),
		W:      def.Width, H: def.Height,
	}, nil
}

func (b *builder) build() (*Page, error) {
	rc := b.rc
	t := rc.Topo
	p := &Page{
		Topo: t, Lang: t.Lang, Title: t.Title, Date: t.Date, Authors: t.Authors,
		Labels: labels(t.Lang), CoverTitle: t.ShowCoverTitle(),
		Intro: mdBlock(t.Intro), LicenseURL: licenseURL(t.License),
		Openers: t.Openers(),
	}
	if t.Title != "" && t.Subtitle != "" {
		p.Title = t.Title + " — " + t.Subtitle
	}
	// variables CSS du thème
	var css strings.Builder
	css.WriteString(":root{")
	for k, v := range rc.Theme.Colors.Bands {
		fmt.Fprintf(&css, "--band-%s:%s;--band-%s-text:%s;", cssKey(k), v, cssKey(k), theme.TextOn(v))
	}
	fmt.Fprintf(&css, "--accent:%s;--font-title:%q;--font-body:%q;", rc.Theme.Colors.Accent, rc.Theme.Fonts.Title, rc.Theme.Fonts.Body)
	css.WriteString("}")
	p.ThemeCSS = template.CSS(css.String())
	for _, k := range append(t.System.Bands(), "?") {
		c := rc.Theme.BandColor(k)
		p.Bands = append(p.Bands, BandView{k, c, theme.TextOn(c)})
	}
	if t.Location != nil {
		p.MapURL = fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.5f&mlon=%.5f#map=14/%.5f/%.5f", t.Location.Lat, t.Location.Lon, t.Location.Lat, t.Location.Lon)
	}
	var err error
	if t.Cover != "" {
		if p.Cover, err = b.images(filepath.Join(t.Dir, t.Cover), "cover"); err != nil {
			return nil, err
		}
		p.Cover.Alt = t.Title
	}
	if t.Panorama != nil {
		if p.Panorama, err = b.images(filepath.Join(t.Dir, t.Panorama.Image), "panorama"); err != nil {
			return nil, err
		}
		p.Panorama.Alt = t.Panorama.Caption
		p.PanoramaCaption = mdInline(t.Panorama.Caption)
	}
	unknown := p.Labels["unknown"]
	for _, s := range t.Sectors {
		sv := &SectorView{
			Slug: s.Slug, Name: s.Name, Approach: s.Approach, Orientation: s.Orientation,
			Description: mdBlock(s.Description), NumRoutes: len(s.Routes), URL: "secteurs/" + s.Slug + ".html",
		}
		for _, h := range t.Histogram(s) {
			if h.Count == 0 {
				continue
			}
			sv.Histogram = append(sv.Histogram, HistView{h.Band, rc.Theme.BandColor(h.Band), h.Count, 100 * float64(h.Count) / float64(len(s.Routes))})
		}
		photoByID := map[string]*PhotoView{}
		for i := range s.Photos {
			ph := &s.Photos[i]
			img, err := b.images(ph.Abs, s.Slug+"-"+ph.ID)
			if err != nil {
				return nil, err
			}
			img.Alt = fmt.Sprintf("%s — %s", s.Name, p.Labels["photo"])
			if ph.Caption != "" {
				img.Alt = ph.Caption
			}
			pv := &PhotoView{ID: ph.ID, Image: *img, Caption: mdInline(ph.Caption), Credit: ph.Credit, Aspect: ph.Aspect(), VBW: 1000}
			pv.VBH = int(1000/ph.Aspect() + 0.5)
			photoByID[ph.ID] = pv
			sv.Photos = append(sv.Photos, pv)
			if sv.Thumb == nil {
				th := *img
				th.Alt = s.Name
				sv.Thumb = &th
			}
			for _, lv := range render.Lines(rc, s, ph) {
				pv.Lines = append(pv.Lines, lineView(lv, pv))
			}
		}
		for i, il := range s.Illustrations {
			img, err := b.images(il.Abs, fmt.Sprintf("%s-illus%d", s.Slug, i))
			if err != nil {
				return nil, err
			}
			img.Alt = il.Caption
			if img.Alt == "" {
				img.Alt = s.Name
			}
			sv.Illustrations = append(sv.Illustrations, &IllustrationView{Image: *img, Caption: mdInline(il.Caption), Credit: il.Credit})
		}
		for _, r := range s.Routes {
			color := rc.Theme.BandColor(r.Parsed.Band)
			g := r.Grade
			if g == "" {
				g = "?"
			}
			op := unknown
			if len(r.Openers) > 0 {
				op = strings.Join(r.Openers, ", ")
			}
			rv := &RouteView{
				ID: routeID(r.Num), Num: r.Num, Name: r.Name, Grade: g, Band: r.Parsed.Band, Color: color,
				TextColor: theme.TextOn(color), Desc: mdInline(r.Description), Openers: op, Meta: routeMeta(r),
				Status: r.Status, Sector: sv, HasLine: r.Line != nil && photoByID[r.Line.Photo] != nil, Rank: r.Parsed.Rank,
			}
			sv.Routes = append(sv.Routes, rv)
			p.Routes = append(p.Routes, rv)
		}
		p.Sectors = append(p.Sectors, sv)
	}
	sort.SliceStable(p.Routes, func(i, j int) bool {
		return model.Slugify(p.Routes[i].Name) < model.Slugify(p.Routes[j].Name)
	})
	return p, nil
}

func cssKey(k string) string {
	if k == "?" {
		return "unknown"
	}
	return k
}

func routeMeta(r *model.Route) string {
	var parts []string
	if r.Length > 0 {
		parts = append(parts, fmt.Sprintf("%d m", r.Length))
	}
	for i, pt := range r.Pitches {
		s := fmt.Sprintf("L%d %s", i+1, pt.Grade)
		if pt.Length > 0 {
			s += fmt.Sprintf(" %d m", pt.Length)
		}
		parts = append(parts, s)
	}
	if r.Status == "closed" {
		parts = append(parts, "fermée")
	}
	return strings.Join(parts, " · ")
}

func lineView(lv render.LineView, pv *PhotoView) *LineView {
	w, h := float64(pv.VBW), float64(pv.VBH)
	var d strings.Builder
	f := func(p geom.Point) string { return fmt.Sprintf("%.1f %.1f", p.X*w, p.Y*h) }
	for i, s := range lv.Segs {
		if i == 0 {
			d.WriteString("M" + f(s.P0))
		}
		d.WriteString(" C" + f(s.C1) + " " + f(s.C2) + " " + f(s.P1))
	}
	v := &LineView{
		RouteID: routeID(lv.Route.Num), Num: lv.Route.Num, Label: lv.Route.Name, Band: lv.Route.Parsed.Band,
		Color: lv.Color, TextColor: lv.TextColor, Path: d.String(), Dotted: lv.Dotted,
		LabelPos: PctPoint{lv.Label.X * 100, lv.Label.Y * 100},
	}
	for _, r := range lv.Relays {
		v.Relays = append(v.Relays, PctPoint{r.X * 100, r.Y * 100})
	}
	return v
}

func labels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{
			"routes": "voies", "route": "voie", "sectors": "Secteurs", "unknown": "Inconnu", "photo": "Photo",
			"all": "Toutes", "filter": "Filtrer par cotation", "route_index": "Index des voies", "search": "Rechercher une voie…",
			"prev": "Secteur précédent", "next": "Secteur suivant", "home": "Accueil", "map": "Voir sur la carte",
			"credits": "Crédits", "license": "Licence", "openers": "Les voies ont été ouvertes par", "approach": "Approche",
			"orientation": "Orientation", "sort": "Trier", "by_name": "Nom", "by_grade": "Cotation", "by_sector": "Secteur",
			"no_result": "Aucune voie ne correspond.", "published": "Parution", "sector": "Secteur", "grade": "Cotation",
			"opener": "Ouvreur", "view_routes": "Toutes les voies", "skip": "Aller au contenu", "intro": "Présentation",
			"panorama": "Vue d'ensemble", "illustrations": "Illustrations", "tap_hint": "Touchez une voie pour la mettre en évidence.",
		}
	}
	return map[string]string{
		"routes": "routes", "route": "route", "sectors": "Sectors", "unknown": "Unknown", "photo": "Photo",
		"all": "All", "filter": "Filter by grade", "route_index": "Route index", "search": "Search a route…",
		"prev": "Previous sector", "next": "Next sector", "home": "Home", "map": "Show on map",
		"credits": "Credits", "license": "License", "openers": "Routes opened by", "approach": "Approach",
		"orientation": "Orientation", "sort": "Sort", "by_name": "Name", "by_grade": "Grade", "by_sector": "Sector",
		"no_result": "No matching route.", "published": "Published", "sector": "Sector", "grade": "Grade",
		"opener": "Opener", "view_routes": "All routes", "skip": "Skip to content", "intro": "Introduction",
		"panorama": "Overview", "illustrations": "Illustrations", "tap_hint": "Tap a route to highlight it.",
	}
}

func licenseURL(l string) string {
	l = strings.ToLower(strings.TrimSpace(l))
	if !strings.HasPrefix(l, "cc ") {
		return ""
	}
	f := strings.Fields(l[3:])
	if len(f) < 2 {
		return ""
	}
	return fmt.Sprintf("https://creativecommons.org/licenses/%s/%s/", f[0], f[len(f)-1])
}

func (b *builder) copyAssets() error {
	th := b.rc.Theme
	out := b.rc.OutDir
	for _, f := range th.Files("web/assets") {
		data, err := th.ReadFile(f)
		if err != nil {
			return err
		}
		dst := filepath.Join(out, "assets", strings.TrimPrefix(f, "web/assets/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	for _, f := range th.Files("fonts") {
		if !strings.HasSuffix(f, ".ttf") && !strings.HasSuffix(f, ".woff2") {
			continue
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return err
		}
		dst := filepath.Join(out, "assets", f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func loadTemplates(th *theme.Theme) (*template.Template, error) {
	root := template.New("").Funcs(template.FuncMap{
		"pct":  func(f float64) string { return fmt.Sprintf("%.3f", f) },
		"join": strings.Join,
		"rel":  func(root, p string) string { return root + p },
		"relset": func(root, set string) string {
			parts := strings.Split(set, ", ")
			for i := range parts {
				parts[i] = root + parts[i]
			}
			return strings.Join(parts, ", ")
		},
	})
	n := 0
	for _, f := range th.Files("web") {
		if !strings.HasSuffix(f, ".tmpl") {
			continue
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if _, err := root.New(filepath.Base(f)).Parse(string(data)); err != nil {
			return nil, fmt.Errorf("%s : %w", f, err)
		}
		n++
	}
	if n == 0 {
		return nil, fmt.Errorf("aucun gabarit web/*.tmpl dans le thème")
	}
	return root, nil
}
