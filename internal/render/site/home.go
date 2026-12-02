package site

import (
	"strings"

	"github.com/puppetmaster/topos/internal/model"
)

// HomeStats : chiffres clés de l'accueil (« 4 sites · 47 secteurs · 811 voies · du 3 au 8 »).
type HomeStats struct {
	Sites, Sectors, Routes int
	GradeMin, GradeMax     string
}

// gradeRange : « min – max » des bandes présentes d'un histogramme (dans l'ordre du système
// de cotation, « ? » exclu) ; une seule bande : elle seule ; aucune : vide.
func gradeRange(h []HistView) string {
	var bands []string
	for _, b := range h {
		if b.Band != "?" && b.Count > 0 {
			bands = append(bands, b.Band)
		}
	}
	switch len(bands) {
	case 0:
		return ""
	case 1:
		return bands[0]
	}
	return bands[0] + " – " + bands[len(bands)-1]
}

// homeStats : totaux des sites ; cotations extrêmes dans l'ordre du système (bands).
func homeStats(p *Page, bands []string) HomeStats {
	s := HomeStats{Sites: len(p.Sites), Sectors: len(p.Sectors)}
	counts := map[string]int{}
	for _, st := range p.Sites {
		s.Routes += st.NumRoutes
		for _, b := range st.Histogram {
			counts[b.Band] += b.Count
		}
	}
	for _, b := range bands {
		if counts[b] > 0 {
			if s.GradeMin == "" {
				s.GradeMin = b
			}
			s.GradeMax = b
		}
	}
	return s
}

// heroArt : images de l'en-tête de l'accueil : la bannière choisie ; sinon, sans image de
// couverture, le panorama ou une mosaïque des vignettes des sites (ou secteurs).
func heroArt(p *Page) []*Image {
	if p.Banner != nil {
		return []*Image{p.Banner}
	}
	if p.Cover != nil {
		return nil
	}
	if p.Panorama != nil {
		return []*Image{p.Panorama}
	}
	var out []*Image
	add := func(im *Image) {
		if im != nil && len(out) < 4 {
			out = append(out, im)
		}
	}
	if p.Multi {
		for _, st := range p.Sites {
			add(st.Thumb)
		}
	}
	for _, s := range p.Sectors {
		if len(out) >= 4 || (p.Multi && len(out) >= len(p.Sites)) {
			break
		}
		add(s.Thumb)
	}
	return out
}

// placeIllustrations répartit les illustrations d'un secteur dans la grille des voies
// (habillage) : la première ouvre la colonne de droite, les suivantes alternent de côté,
// espacées le long de la liste ; chacune couvre 3 à 6 rangées selon sa forme (une
// illustration haute en prend plus). Sur une colonne, elles s'intercalent toutes les
// quelques voies.
func placeIllustrations(ils []*IllustrationView, routes int) {
	n := len(ils)
	if n == 0 {
		return
	}
	rows2 := (routes + 1) / 2 // rangées de cartes sur deux colonnes
	step := max(rows2/n, 1)
	next := 1 // première rangée libre après l'illustration précédente (jamais deux côte à côte)
	for i, il := range ils {
		ratio := 1.0
		if il.Image.W > 0 {
			ratio = float64(il.Image.H) / float64(il.Image.W)
		}
		il.Rows = min(max(int(ratio*3+1.5), 3), 6)
		il.Col = 2 - i%2
		il.Row = max(1+i*step, next)
		next = il.Row + il.Rows + 1
		il.MRow = 3 + i*max(routes/n, 3) + i // après la 3e voie, puis régulièrement
	}
}

// relHistogram : hauteur de chaque bande rapportée à la plus fournie (HistView.Rel).
func relHistogram(h []HistView) {
	top := 0
	for _, b := range h {
		top = max(top, b.Count)
	}
	for i := range h {
		if top > 0 {
			h[i].Rel = 100 * float64(h[i].Count) / float64(top)
		}
	}
}

// siteOrientations : orientations renseignées des secteurs du site, avec leur nombre de
// secteurs, dans l'ordre de première apparition (sans distinguer la casse).
func siteOrientations(st *model.Site, lang string) []OrientView {
	var out []OrientView
	idx := map[string]int{}
	for _, s := range st.Sectors {
		o := strings.TrimSpace(s.Orientation)
		if o == "" {
			continue
		}
		// orientation reconnue : regroupée par direction (« SE » et « Sud-Est » ensemble), nommée en clair
		k, name := strings.ToLower(o), o
		if dirs := parseOrientation(o); len(dirs) > 0 {
			k, name = "dir:"+strings.Join(dirs, "/"), dirNames(dirs, lang)
		}
		if i, ok := idx[k]; ok {
			out[i].Sectors++
			continue
		}
		idx[k] = len(out)
		out = append(out, OrientView{Name: name, Sectors: 1})
	}
	return out
}

// siteHero : photo d'en-tête d'un site sans vignette ni couverture : la première photo
// de ses secteurs (en pleine taille, pas sa vignette), sinon son panorama (souvent
// annoté de textes, moins beau en fond).
func siteHero(st *SiteView) *Image {
	for _, s := range st.Sectors {
		if len(s.Photos) > 0 {
			im := s.Photos[0].Image
			im.Alt = st.Name
			return &im
		}
	}
	return st.Panorama
}
