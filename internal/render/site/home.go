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

// heroArt : images de l'en-tête de l'accueil quand le topo n'a pas d'image de couverture.
func heroArt(p *Page) []*Image {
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
