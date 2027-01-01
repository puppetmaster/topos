// Affiche d'un site (model.Poster) : une page A3, en portrait, compilée depuis poster.typ. Le gabarit est celui de
// croquis pour tous les thèmes ; le style « photo » reprend les polices et les couleurs du topo.

package pdf

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/qr"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// ScopePoster : l'affiche du site seul (rc.Topo : model.Topo.PosterTopo).
const ScopePoster = "poster"

//go:embed poster.typ posterfonts
var posterFS embed.FS

// posterFont : police du style « 1955 » (posterfonts/).
const posterFont = "Besley Affiche"

// posterSide : plus grand côté de l'image, en pixels (environ 300 dpi sur la largeur d'une page A3).
const posterSide = 3600

// PosterData est le contenu de data.json pour poster.typ.
type PosterData struct {
	Title   string      `json:"title"`
	Lead    string      `json:"lead"` // « 155 voies, 11 secteurs, du 5b au 8c+ »
	Style   string      `json:"style"`
	Lang    string      `json:"lang"`
	Fonts   theme.Fonts `json:"fonts"`
	Warning string      `json:"warning"` // couleur des interdictions
	// Image : la falaise (nil : aucune) ; Pins : ses secteurs placés.
	Image *PosterImage `json:"image"`
	Pins  []PosterPin  `json:"pins"`
	Rows  []PosterRow  `json:"rows"`
	// Alerts : interdictions du site et des secteurs, en balisage Typst.
	Alerts   []string          `json:"alerts"`
	Approach string            `json:"approach"`
	Bars     []HistBar         `json:"bars"`
	QR       []string          `json:"qr"` // vide : adresse du topo inconnue
	Address  string            `json:"address"`
	Foot     []string          `json:"foot"`
	Labels   map[string]string `json:"labels"`
}

// PosterImage : image préparée, dimensions en pixels.
type PosterImage struct {
	File   string `json:"file"`
	Width  int    `json:"w"`
	Height int    `json:"h"`
}

// PosterPin : numéro d'un secteur sur l'image, en fractions.
type PosterPin struct {
	N    int     `json:"n"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Warn bool    `json:"warn"`
}

// PosterRow : une ligne de la table des secteurs. Low, High : cotations extrêmes, la couleur de leur niveau et celle du texte dessus (vides sans voie cotée).
type PosterRow struct {
	N         int    `json:"n"`
	Name      string `json:"name"`
	Routes    string `json:"routes"`
	Low       string `json:"low"`
	High      string `json:"high"`
	LowColor  string `json:"low_color"`
	HighColor string `json:"high_color"`
	LowText   string `json:"low_text"`
	HighText  string `json:"high_text"`
	Warn      bool   `json:"warn"`
	WarnText  string `json:"warn_text"`
}

func posterLabels(lang string) map[string]string {
	return render.Labels(map[string]string{
		"access": i18n.K("Accès"), "levels": i18n.K("Voies par niveau"), "to": i18n.K("à"), "scan": i18n.K("Le topo complet, gratuit"),
	}, lang)
}

// gradeBounds : les voies cotées les plus facile et difficile (nil sans aucune) ; un projet ne compte pas.
func gradeBounds(routes []*model.Route) (lo, hi *model.Route) {
	for _, r := range routes {
		if r.IsProject() || r.Parsed.IsUnknown() {
			continue
		}
		if lo == nil || r.Parsed.Rank < lo.Parsed.Rank {
			lo = r
		}
		if hi == nil || r.Parsed.Rank > hi.Parsed.Rank {
			hi = r
		}
	}
	return lo, hi
}

// posterData prépare l'affiche du seul site de rc.Topo ; prep réduit l'image.
func posterData(rc *render.Context, prep func(src string) (*PosterImage, error)) (*PosterData, error) {
	t := rc.Topo
	st := t.Sites[0]
	p := st.Poster
	if p == nil {
		return nil, errors.New("affiche : ce site n'en demande pas")
	}
	n := func(k int, one, many string) string {
		return strconv.Itoa(k) + " " + i18n.T(t.Lang, map[bool]string{true: one, false: many}[k < 2])
	}
	rang := func(rs []*model.Route) string {
		lo, hi := gradeBounds(rs)
		switch {
		case lo == nil:
			return ""
		case lo.Parsed.Raw == hi.Parsed.Raw:
			return lo.Parsed.Raw
		}
		return i18n.T(t.Lang, "du %s au %s", lo.Parsed.Raw, hi.Parsed.Raw)
	}
	d := &PosterData{
		Title: st.Name, Style: p.Style, Lang: t.Lang, Fonts: rc.Theme.Fonts, Warning: rc.Theme.WarningColor(),
		Pins: []PosterPin{}, Rows: []PosterRow{}, Alerts: []string{}, Bars: []HistBar{}, QR: []string{}, Foot: []string{},
		Approach: mdtypst.Inline(st.Approach), Labels: posterLabels(t.Lang),
	}
	if p.Style == model.Poster1955 {
		d.Fonts = theme.Fonts{Title: posterFont, Body: posterFont}
	}
	var all []*model.Route
	bands := map[string]int{}
	type alert struct {
		text    string
		sectors []string
	}
	var alerts []alert
	for i, s := range st.Sectors {
		all = append(all, s.Routes...)
		for _, b := range t.Histogram(s) {
			bands[b.Band] += b.Count
		}
		row := PosterRow{N: i + 1, Name: s.Name, Routes: n(len(s.Routes), "voie", "voies")}
		if lo, hi := gradeBounds(s.Routes); lo != nil {
			row.Low, row.High = lo.Parsed.Raw, hi.Parsed.Raw
			row.LowColor, row.HighColor = rc.Theme.BandColor(lo.Parsed.Band), rc.Theme.BandColor(hi.Parsed.Band)
			row.LowText, row.HighText = rc.Theme.BandText(lo.Parsed.Band), rc.Theme.BandText(hi.Parsed.Band)
		}
		if w := render.WarningText(s.Warning); w != "" {
			row.Warn, row.WarnText = true, mdtypst.Inline(w)
			if k := slices.IndexFunc(alerts, func(a alert) bool { return a.text == w }); k >= 0 {
				alerts[k].sectors = append(alerts[k].sectors, s.Name)
			} else {
				alerts = append(alerts, alert{w, []string{s.Name}})
			}
		}
		if at, ok := p.Sectors[s.Slug]; ok {
			d.Pins = append(d.Pins, PosterPin{N: i + 1, X: at[0], Y: at[1], Warn: row.Warn})
		}
		d.Rows = append(d.Rows, row)
	}
	for _, w := range render.SiteWarnings(st) {
		d.Alerts = append(d.Alerts, mdtypst.Inline(w.Text))
	}
	for _, a := range alerts {
		text := mdtypst.Inline(a.text)
		if len(a.sectors) == len(st.Sectors) { // tout le site : dit une fois, sans le répéter à chaque secteur
			for i := range d.Rows {
				d.Rows[i].WarnText = ""
			}
		} else {
			text = mdtypst.Inline(strings.Join(a.sectors, ", ")) + i18n.T(t.Lang, " : ") + text
		}
		d.Alerts = append(d.Alerts, text)
	}
	lead := []string{n(len(all), "voie", "voies"), n(len(st.Sectors), "secteur", "secteurs")}
	if r := rang(all); r != "" {
		lead = append(lead, r)
	}
	d.Lead = strings.Join(lead, ", ")
	for _, b := range t.System.Bands() {
		if bands[b] > 0 {
			d.Bars = append(d.Bars, HistBar{b, rc.Theme.BandColor(b), rc.Theme.BandText(b), bands[b]})
		}
	}
	if src := st.PosterImage(); src != "" {
		img, err := prep(src)
		if err != nil {
			return nil, err
		}
		d.Image = img
	} else {
		d.Pins = []PosterPin{}
	}
	if u := t.SiteURL(); u != "" {
		mat, err := qr.Encode(u)
		if err != nil {
			return nil, i18n.Errorf("code QR de l'affiche : %w", err)
		}
		d.QR = qrRows(mat)
		_, addr, _ := strings.Cut(u, "://")
		d.Address = strings.TrimSuffix(addr, "/")
	}
	if p.Credit != "" && d.Image != nil {
		d.Foot = append(d.Foot, i18n.T(t.Lang, "Image")+i18n.T(t.Lang, " : ")+p.Credit)
	}
	for _, a := range t.CreditedAuthors() { // le premier rôle seulement : les auteurs du topo
		d.Foot = append(d.Foot, a.Role+i18n.T(t.Lang, " : ")+strings.Join(a.Names, ", "))
		break
	}
	for _, s := range []string{t.License, formatDate(t.Date, t.Lang), render.MadeWith()} {
		if s != "" {
			d.Foot = append(d.Foot, s)
		}
	}
	return d, nil
}

// renderPoster : data.json, poster.typ, image et polices dans root (déjà vidé), puis la compilation.
func (r Renderer) renderPoster(ctx context.Context, rc *render.Context, root *os.Root) error {
	written := map[string]bool{}
	d, err := posterData(rc, func(src string) (*PosterImage, error) {
		v, err := rc.Cache.Resize(src, pdfWidth(src, posterSide), printQuality)
		if err != nil {
			return nil, err
		}
		const file = "img/affiche.jpg"
		if err := rc.Cache.CopyTo(root, file, v); err != nil {
			return nil, err
		}
		written[file] = true
		return &PosterImage{file, v.Width, v.Height}, nil
	})
	if err != nil {
		return err
	}
	if err := safefs.Prune(root, "img", written); err != nil {
		return err
	}
	js, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return err
	}
	if err := safefs.WriteFile(root, "data.json", js, 0o644); err != nil {
		return err
	}
	if err := rc.Theme.Export("fonts", root); err != nil {
		return err
	}
	for from, to := range map[string]string{"poster.typ": "poster.typ", "posterfonts/BesleyAffiche-Regular.ttf": "fonts/BesleyAffiche-Regular.ttf", "posterfonts/BesleyAffiche-Bold.ttf": "fonts/BesleyAffiche-Bold.ttf"} {
		b, err := posterFS.ReadFile(from)
		if err != nil {
			return err
		}
		if err := safefs.MkdirAll(root, path.Dir(to), 0o755); err != nil {
			return err
		}
		if err := safefs.WriteFile(root, to, b, 0o644); err != nil {
			return err
		}
	}
	typst, err := typstReady(root)
	if err != nil {
		return err
	}
	out := rc.Topo.FileBase() + ".pdf"
	if err := runTypst(ctx, rc, typst, "poster.typ", out); err != nil {
		return err
	}
	rc.Logf("PDF : %s", filepath.Join(rc.OutDir, out))
	if r.Cover {
		return runTypst(ctx, rc, typst, "poster.typ", rc.Topo.FileBase()+"-cover.png", "--ppi", strconv.Itoa(CoverPPI))
	}
	return nil
}
