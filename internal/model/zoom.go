package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"math"
	"slices"
)

// Vues zoomées. Une photo découpée dans une autre (la vue d'ensemble d'un secteur large) porte
// sa place dans celle-ci (Photo.Zoom) : un tracé fait sur le zoom se reporte alors par simple
// calcul sur la vue d'ensemble. Les voies ne se tracent qu'une fois, sur le zoom ; le rendu
// (Sector.RoutesOn) déduit leur tracé sur la vue d'ensemble, sans rien écrire dans le YAML.
// Un tracé fait à la main sur la vue d'ensemble l'emporte sur le tracé déduit.

// Zoom : place d'une photo dans une autre. Rect = [x, y, largeur, hauteur] en fraction de la
// photo Of (origine en haut à gauche) : le point (u, v) du zoom est le point
// (x + u·largeur, y + v·hauteur) de la photo Of.
type Zoom struct {
	Of   string     `yaml:"of" json:"of"`
	Rect [4]float64 `yaml:"rect,flow" json:"rect"`
}

// ValidRect indique si le cadre tient dans la photo et n'est pas vide.
func (z *Zoom) ValidRect() bool {
	x, y, w, h := z.Rect[0], z.Rect[1], z.Rect[2], z.Rect[3]
	const eps = 1e-6
	return x >= 0 && y >= 0 && w > 0.01 && h > 0.01 && x+w <= 1+eps && y+h <= 1+eps
}

// Out renvoie le point p du zoom dans la photo Of.
func (z *Zoom) Out(p [2]float64) [2]float64 {
	return [2]float64{z.Rect[0] + p[0]*z.Rect[2], z.Rect[1] + p[1]*z.Rect[3]}
}

// In renvoie le point p de la photo Of dans le zoom (hors [0,1] s'il est hors du cadre).
func (z *Zoom) In(p [2]float64) [2]float64 {
	return [2]float64{(p[0] - z.Rect[0]) / z.Rect[2], (p[1] - z.Rect[1]) / z.Rect[3]}
}

// Contains indique si le point p de la photo Of est dans le cadre.
func (z *Zoom) Contains(p [2]float64) bool {
	q := z.In(p)
	const eps = 1e-6
	return q[0] >= -eps && q[0] <= 1+eps && q[1] >= -eps && q[1] <= 1+eps
}

// mapLine renvoie une copie du tracé l, sur la photo photo, dont chaque position passe par pt
// et chaque décalage de poignée par vec (autres départs compris). Relais, étiquettes (fractions de la longueur), nom et
// départ commun sont gardés. Les positions de pastille, cotation et longueurs sont ramenées
// dans [0,1] ; les points ne le sont pas (voir MoveLineToZoom).
func mapLine(l *Line, photo string, pt func([2]float64) [2]float64, vec func([2]float64) [2]float64) *Line {
	c := *l
	c.Photo = photo
	c.Points = make([][2]float64, len(l.Points))
	for i, p := range l.Points {
		c.Points[i] = round4(pt(p))
	}
	pos := func(p *[2]float64) *[2]float64 {
		if p == nil {
			return nil
		}
		q := clamp01(round4(pt(*p)))
		return &q
	}
	c.Label, c.GradePos = pos(l.Label), pos(l.GradePos)
	if l.Starts != nil {
		c.Starts = make([]Start, len(l.Starts))
		for i, s := range l.Starts {
			c.Starts[i] = Start{At: s.At, Points: make([][2]float64, len(s.Points))}
			for j, p := range s.Points {
				c.Starts[i].Points[j] = round4(pt(p))
			}
		}
	}
	if l.PitchPos != nil {
		c.PitchPos = make(map[int][2]float64, len(l.PitchPos))
		for k, p := range l.PitchPos {
			c.PitchPos[k] = clamp01(round4(pt(p)))
		}
	}
	if l.Nodes != nil {
		c.Nodes = make([]Node, len(l.Nodes))
		for i, n := range l.Nodes {
			c.Nodes[i] = n
			if n.In != nil {
				v := round4(vec(*n.In))
				c.Nodes[i].In = &v
			}
			if n.Out != nil {
				v := round4(vec(*n.Out))
				c.Nodes[i].Out = &v
			}
		}
	}
	return &c
}

func round4(p [2]float64) [2]float64 {
	return [2]float64{math.Round(p[0]*1e4) / 1e4, math.Round(p[1]*1e4) / 1e4}
}

func clamp01(p [2]float64) [2]float64 {
	return [2]float64{min(max(p[0], 0), 1), min(max(p[1], 0), 1)}
}

// OutLine renvoie le tracé l (fait sur le zoom) reporté sur la photo Of.
func (z *Zoom) OutLine(l *Line) *Line {
	return mapLine(l, z.Of, z.Out, func(v [2]float64) [2]float64 { return [2]float64{v[0] * z.Rect[2], v[1] * z.Rect[3]} })
}

// InLine renvoie le tracé l (fait sur la photo Of) reporté sur le zoom zoomID, ou nil si un
// de ses points sort du cadre.
func (z *Zoom) InLine(l *Line, zoomID string) *Line {
	for _, p := range l.Points {
		if !z.Contains(p) {
			return nil
		}
	}
	c := mapLine(l, zoomID, z.In, func(v [2]float64) [2]float64 { return [2]float64{v[0] / z.Rect[2], v[1] / z.Rect[3]} })
	for i, p := range c.Points {
		c.Points[i] = clamp01(p) // erreurs d'arrondi au bord du cadre
	}
	return c
}

// DerivedLine renvoie le tracé de la voie r déduit sur la photo id : le report de son tracé sur
// le premier zoom de cette photo (ordre des photos) qui en porte un ; nil si la voie a un tracé
// fait à la main sur la photo, ou aucun sur ses zooms.
func (s *Sector) DerivedLine(r *Route, id string) *Line {
	if r.LineOn(id) != nil {
		return nil
	}
	for i := range s.Photos {
		z := s.Photos[i].Zoom
		if z == nil || z.Of != id || !z.ValidRect() {
			continue
		}
		if l := r.LineOn(s.Photos[i].ID); l != nil && len(l.Points) >= 2 {
			return z.OutLine(l)
		}
	}
	return nil
}

// IsOverview indique si la photo id est une vue d'ensemble : une autre photo du secteur en est
// un zoom (cadre valide). Ses tracés sont alors en tirets par défaut (render.EffLineStyle).
func (s *Sector) IsOverview(id string) bool {
	for i := range s.Photos {
		if z := s.Photos[i].Zoom; z != nil && z.Of == id && z.ValidRect() {
			return true
		}
	}
	return false
}

// RoutesOn renvoie la vue des voies sur la photo id, comme RoutesOnPhoto, avec en plus les
// tracés déduits de ses zooms (DerivedLine) pour les voies qui n'y sont pas tracées à la main.
// Derived dit lesquels (indices dans la vue).
func (s *Sector) RoutesOn(id string) (view []*Route, derived map[int]bool) {
	view = RoutesOnPhoto(s.Routes, id)
	for i, r := range s.Routes {
		if view[i].Line != nil {
			continue
		}
		if l := s.DerivedLine(r, id); l != nil {
			view[i].Line = l
			if derived == nil {
				derived = map[int]bool{}
			}
			derived[i] = true
		}
	}
	return view, derived
}

// checkZoom : place d'une photo dans une autre (photo connue, différente, elle-même sans zoom ;
// cadre dans la photo). byID : photos du secteur.
func checkZoom(c *checker, where string, p *Photo, byID map[string]*Photo) {
	z := p.Zoom
	if z == nil {
		return
	}
	of := byID[z.Of]
	switch {
	case z.Of == "" || of == nil:
		c.errf(where, "photo %q : zoom.of %q inconnue", p.ID, z.Of)
	case z.Of == p.ID:
		c.errf(where, "photo %q : zoom.of désigne la photo elle-même", p.ID)
	case of.Zoom != nil:
		c.errf(where, "photo %q : zoom.of %q est elle-même un zoom", p.ID, z.Of)
	}
	if !z.ValidRect() {
		c.errf(where, "photo %q : zoom.rect %v hors de la photo (x, y, largeur, hauteur dans [0,1])", p.ID, z.Rect)
	}
	if of != nil && of.Width > 0 && p.Width > 0 && z.ValidRect() {
		// proportions : le zoom doit avoir celles de son cadre (à 3 % près), sinon les tracés se déforment
		want := of.Aspect() * z.Rect[2] / z.Rect[3]
		if r := p.Aspect() / want; r < 0.97 || r > 1.03 {
			c.warnf(where, "photo %q : proportions %.2f, celles de son cadre dans %q sont %.2f (tracés déduits déformés)", p.ID, p.Aspect(), z.Of, want)
		}
	}
}

// ZoomPhotoName : nom de fichier proposé pour le zoom d'une photo (sans extension).
func ZoomPhotoName(sector, part string) string {
	s := Slugify(part)
	if s == "" {
		s = "zoom"
	}
	return fmt.Sprintf("%s-%s", sector, s)
}

// zoomMoves : tracés de la photo Of qui passent sur le nouveau zoom zoomID (tous leurs points dans
// le cadre). Une voie à départ commun ne passe que si sa référence passe aussi. Renvoie, par indice
// de voie, le tracé à retirer (celui de la photo Of) et celui à ajouter (sur le zoom).
func zoomMoves(routes []*Route, z *Zoom, zoomID string) map[int][2]*Line {
	moves := map[int][2]*Line{}
	for i, r := range routes {
		if l := r.LineOn(z.Of); l != nil && len(l.Points) >= 2 {
			if zl := z.InLine(l, zoomID); zl != nil {
				moves[i] = [2]*Line{l, zl}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for i, m := range moves {
			if f := m[0].From; f != nil {
				ref := RouteByNum(routes, f.Route)
				j := slices.Index(routes, ref)
				if _, ok := moves[j]; ref == nil || !ok {
					delete(moves, i)
					changed = true
				}
			}
		}
	}
	return moves
}

// CreateZoom ajoute au secteur s (chargé à la date modTimeNano) la photo p, vue zoomée découpée
// dans la photo p.Zoom.Of (son image est déjà écrite), et y déplace les tracés de cette photo
// qui tiennent dans le cadre : la vue d'ensemble les retrouve par déduction (Sector.RoutesOn).
// Renvoie la nouvelle date du fichier et les numéros des voies déplacées.
func CreateZoom(s *Sector, p Photo, modTimeNano int64) (int64, []string, error) {
	z := p.Zoom
	if z == nil || !z.ValidRect() || s.Photo(z.Of) == nil || s.Photo(z.Of).Zoom != nil || s.Photo(p.ID) != nil {
		return 0, nil, i18n.Errorf("zoom invalide")
	}
	if err := ValidPart(p.Part); err != nil {
		return 0, nil, i18n.Errorf("sous-secteur : %w", err)
	}
	if p.References == nil { // calques de la vue d'ensemble, recalés sur le zoom
		of := s.Photo(z.Of)
		for _, r := range of.References {
			if nr, ok := z.RefIn(r, of); ok {
				p.References = append(p.References, nr)
			}
		}
	}
	moves := zoomMoves(s.Routes, z, p.ID)
	mt, err := AddPhoto(s.Path, p, modTimeNano)
	if err != nil || len(moves) == 0 {
		return mt, nil, err
	}
	e := SectorEdit{Name: s.Name, Description: s.Description}
	var nums []string
	for i, r := range s.Routes {
		re := RouteEdit{Orig: i, Route: *r}
		if m, ok := moves[i]; ok {
			old, add := m[0], m[1]
			if r.Line == old {
				re.Line = add
			} else {
				re.Lines = append(slices.DeleteFunc(slices.Clone(r.Lines), func(l *Line) bool { return l == old }), add)
				re.LinesSet = true
			}
			nums = append(nums, r.Num)
		}
		e.Routes = append(e.Routes, re)
	}
	mt, err = SaveSector(s.Path, e, mt)
	return mt, nums, err
}

// RefIn recale une image de référence de la photo découpée (z.Of, photo of) sur la vue zoomée : même
// fichier, même opacité, calage recalculé pour que le calque tombe au même endroit de la falaise.
// Le calage (Reference.Transform, dessiné par applyRef dans l'éditeur) place le coin haut gauche de
// l'image à (dx·W, dy·H), lui donne la largeur échelle·W et la tourne autour de son centre : on garde
// le centre et la taille en pixels de la photo d'origine. ok est faux si le calque ne touche pas le cadre.
func (z *Zoom) RefIn(r Reference, of *Photo) (Reference, bool) {
	t := r.EffTransform()
	W, H := float64(of.Width), float64(of.Height)
	if W <= 0 || H <= 0 {
		W, H = 1, 1/of.Aspect()
	}
	asp := 1.0
	if r.Width > 0 && r.Height > 0 {
		asp = float64(r.Width) / float64(r.Height)
	}
	rw, rh := t[2]*W, t[2]*W/asp // taille du calque, en pixels de la photo d'origine
	cx, cy := t[0]*W+rw/2, t[1]*H+rh/2
	x0, y0, zw, zh := z.Rect[0]*W, z.Rect[1]*H, z.Rect[2]*W, z.Rect[3]*H
	// recouvrement (boîte englobante du calque tourné)
	a := t[3] * math.Pi / 180
	bw := (math.Abs(rw*math.Cos(a)) + math.Abs(rh*math.Sin(a))) / 2
	bh := (math.Abs(rw*math.Sin(a)) + math.Abs(rh*math.Cos(a))) / 2
	if cx+bw <= x0 || cx-bw >= x0+zw || cy+bh <= y0 || cy-bh >= y0+zh {
		return r, false
	}
	s := t[2] * W / zw
	nr := r
	r4 := func(v float64) float64 { return math.Round(v*1e4) / 1e4 }
	nr.Transform = []float64{r4((cx - x0 - rw/2) / zw), r4((cy - y0 - rh/2) / zh), r4(s), t[3]}
	return nr, true
}
