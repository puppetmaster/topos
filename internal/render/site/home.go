package site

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

// sectorLayout : disposition d'une page de secteur sur grand écran. Avec une seule photo
// portant des tracés, la photo reste visible pendant qu'on fait défiler la liste : à
// côté de la liste si elle est en hauteur ou presque carrée (largeur < 1,3 × hauteur),
// en bandeau au-dessus sinon. Plusieurs photos : disposition simple (vide).
func sectorLayout(photos []*PhotoView) string {
	if len(photos) != 1 || len(photos[0].Lines) == 0 {
		return ""
	}
	if photos[0].Aspect < 1.3 {
		return "side"
	}
	return "top"
}
