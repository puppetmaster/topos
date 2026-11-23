// Package render définit l'interface des rendus et les calculs communs au PDF
// et au site (tracés lissés, couleurs de bande).
package render

import (
	"context"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Context regroupe ce dont un rendu a besoin.
type Context struct {
	Topo   *model.Topo
	Theme  *theme.Theme
	OutDir string // dossier de sortie du rendu (ex. build/pdf)
	Cache  *imgproc.Cache
	Logf   func(format string, a ...any)
}

// Renderer produit une sortie à partir d'un topo.
type Renderer interface {
	Name() string
	Render(ctx context.Context, rc *Context) error
}

// LineView est un tracé prêt à dessiner.
type LineView struct {
	Route     *model.Route
	Color     string
	TextColor string
	Dotted    bool
	Segs      []geom.Bezier
	Relays    []geom.Point
	Label     geom.Point // centre de la pastille numérotée
}

// Lines calcule les tracés des voies du secteur portés par la photo.
func Lines(rc *Context, s *model.Sector, p *model.Photo) []LineView {
	var out []LineView
	for _, r := range s.Routes {
		l := r.Line
		if l == nil || l.Photo != p.ID || len(l.Points) < 2 {
			continue
		}
		pts := make([]geom.Point, len(l.Points))
		for i, q := range l.Points {
			pts[i] = geom.Point{X: q[0], Y: q[1]}
		}
		color := rc.Theme.BandColor(r.Parsed.Band)
		lv := LineView{
			Route:     r,
			Color:     color,
			TextColor: theme.TextOn(color),
			Dotted:    r.IsProject(),
			Segs:      geom.SmoothAspect(pts, p.Aspect()),
			Label:     pts[0],
		}
		if l.Label != nil {
			lv.Label = geom.Point{X: l.Label[0], Y: l.Label[1]}
		}
		seen := map[int]bool{len(pts) - 1: true}
		for _, b := range l.Belays {
			seen[b] = true
		}
		for i := range pts {
			if seen[i] {
				lv.Relays = append(lv.Relays, pts[i])
			}
		}
		out = append(out, lv)
	}
	return out
}
