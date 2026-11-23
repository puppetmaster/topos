// Package pdf génère build/pdf/data.json puis appelle typst pour produire le PDF.
package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Renderer est le rendu PDF (via Typst).
type Renderer struct{}

// Name implémente render.Renderer.
func (Renderer) Name() string { return "pdf" }

// Render implémente render.Renderer.
func (Renderer) Render(ctx context.Context, rc *render.Context) error {
	if err := os.MkdirAll(rc.OutDir, 0o755); err != nil {
		return err
	}
	data, err := BuildData(rc)
	if err != nil {
		return err
	}
	js, err := json.MarshalIndent(data, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(rc.OutDir, "data.json"), js, 0o644); err != nil {
		return err
	}
	// Gabarit(s) Typst du thème, aplatis à côté de data.json ; polices.
	for _, f := range rc.Theme.Files("typst") {
		b, err := rc.Theme.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(rc.OutDir, filepath.Base(f)), b, 0o644); err != nil {
			return err
		}
	}
	if err := rc.Theme.Export("fonts", rc.OutDir); err != nil {
		return err
	}
	typst, err := exec.LookPath("typst")
	if err != nil {
		return fmt.Errorf("typst introuvable dans le PATH (nécessaire pour le PDF) : %w", err)
	}
	out := rc.Topo.Slug + ".pdf"
	args := []string{"compile", "--root", rc.OutDir, "--font-path", filepath.Join(rc.OutDir, "fonts"), "--ignore-system-fonts", "topo.typ", out}
	cmd := exec.CommandContext(ctx, typst, args...)
	cmd.Dir = rc.OutDir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("typst compile : %w\n%s", err, stderr.String())
	}
	if s := strings.TrimSpace(stderr.String()); s != "" {
		rc.Logf("typst : %s", s)
	}
	rc.Logf("PDF : %s", filepath.Join(rc.OutDir, out))
	return nil
}

// ---- données passées au gabarit Typst ----

// Data est le contenu de data.json.
type Data struct {
	Title       string            `json:"title"`
	Subtitle    string            `json:"subtitle"`
	Date        string            `json:"date"`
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
	Lines   []Line `json:"lines"`
}

// Illustration décorative.
type Illustration struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
}

// Line : tracé d'une voie (coordonnées normalisées ; segments = c1x c1y c2x c2y x y).
type Line struct {
	Num    string       `json:"num"`
	Color  string       `json:"color"`
	Text   string       `json:"text"`
	Dotted bool         `json:"dotted"`
	Start  [2]float64   `json:"start"`
	Segs   [][6]float64 `json:"segs"`
	Relays [][2]float64 `json:"relays"`
	Label  [2]float64   `json:"label"`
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
	img := filepath.Join(rc.OutDir, "img")
	if err := os.RemoveAll(img); err != nil {
		return nil, err
	}
	// fichier PDF-prêt : max 3000 px de large, JPEG q85.
	prep := func(src, name string) (string, int, int, error) {
		v, err := rc.Cache.Resize(src, 3000, 85)
		if err != nil {
			return "", 0, 0, err
		}
		dst := filepath.Join(img, name+".jpg")
		if err := copyFile(dst, v.Path); err != nil {
			return "", 0, 0, err
		}
		return "img/" + name + ".jpg", v.Width, v.Height, nil
	}

	d := &Data{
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
		c := rc.Theme.BandColor(k)
		d.Bands = append(d.Bands, Band{k, c, theme.TextOn(c)})
	}
	if t.Cover != "" {
		f, _, _, err := prep(filepath.Join(t.Dir, t.Cover), "cover")
		if err != nil {
			return nil, err
		}
		d.Cover = f
	}
	if t.Panorama != nil {
		f, w, h, err := prep(filepath.Join(t.Dir, t.Panorama.Image), "panorama")
		if err != nil {
			return nil, err
		}
		d.Panorama = &Panorama{f, w, h, mdtypst.Inline(t.Panorama.Caption)}
	}
	d.Intro = mdtypst.Blocks(t.Intro)
	for _, a := range t.Authors {
		c := Credit{Role: a.Role, Names: []string{}}
		for _, n := range a.Names {
			c.Names = append(c.Names, n)
		}
		d.Authors = append(d.Authors, c)
	}
	for _, o := range t.Openers() {
		d.Openers = append(d.Openers, o)
	}

	unknownOpener := labels(t.Lang)["unknown"]
	for _, s := range t.Sectors {
		ds := Sector{
			Name: s.Name, Slug: s.Slug, Description: mdtypst.Blocks(s.Description),
			Approach: mdtypst.Inline(s.Approach), Orientation: s.Orientation, NumRoutes: len(s.Routes),
			Histogram: []HistBar{}, Photos: []Photo{}, Illustrations: []Illustration{}, Routes: []Route{},
		}
		for _, h := range t.Histogram(s) {
			ds.Histogram = append(ds.Histogram, HistBar{h.Band, rc.Theme.BandColor(h.Band), h.Count})
		}
		for i := range s.Photos {
			p := &s.Photos[i]
			f, w, h, err := prep(p.Abs, fmt.Sprintf("%s-%s", s.Slug, p.ID))
			if err != nil {
				return nil, err
			}
			dp := Photo{ID: p.ID, File: f, Width: w, Height: h, Caption: mdtypst.Inline(p.Caption), Credit: p.Credit, NoTitle: p.NoTitle, Lines: []Line{}}
			for _, lv := range render.Lines(rc, s, p) {
				l := Line{Num: lv.Route.Num, Color: lv.Color, Text: lv.TextColor, Dotted: lv.Dotted,
					Label: [2]float64{lv.Label.X, lv.Label.Y}, Segs: [][6]float64{}, Relays: [][2]float64{}}
				l.Start = [2]float64{lv.Segs[0].P0.X, lv.Segs[0].P0.Y}
				for _, sg := range lv.Segs {
					l.Segs = append(l.Segs, [6]float64{sg.C1.X, sg.C1.Y, sg.C2.X, sg.C2.Y, sg.P1.X, sg.P1.Y})
				}
				for _, r := range lv.Relays {
					l.Relays = append(l.Relays, [2]float64{r.X, r.Y})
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
				Band: r.Parsed.Band, Color: color, Text: theme.TextOn(color),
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

func copyFile(dst, src string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

var ccRe = regexp.MustCompile(`(?i)^CC[ -]((?:BY|NC|SA|ND)(?:[- ](?:NC|SA|ND))*)[ -](\d\.\d)$`)

func licenseURL(l string) string {
	m := ccRe.FindStringSubmatch(strings.TrimSpace(l))
	if m == nil {
		return ""
	}
	return fmt.Sprintf("https://creativecommons.org/licenses/%s/%s/", strings.ToLower(strings.ReplaceAll(m[1], " ", "-")), m[2])
}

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
			"index": "Index des voies", "routes": "voies", "page": "p.", "topo_of": "Topo de", "photo": "Photo",
		}
	}
	return map[string]string{
		"unknown": "Unknown", "openers": "Routes opened by:", "credits": "Credits",
		"published": "Published", "license": "Licensed under", "sectors": "Sectors",
		"index": "Route index", "routes": "routes", "page": "p.", "topo_of": "Topo of", "photo": "Photo",
	}
}
