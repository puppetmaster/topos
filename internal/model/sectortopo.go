package model

// SectorTopo : le topo réduit à un seul secteur, pour en montrer la page sans construire tout le site (image à partager
// depuis l'éditeur) ; nil si le site ou le secteur n'existe pas. Les adresses restent celles du topo complet (MultiSite).
// Sont laissés de côté les images, pages et langues qui ne servent pas au secteur.
func (t *Topo) SectorTopo(site, sector string) *Topo {
	st := t.Site(site)
	if st == nil {
		return nil
	}
	for _, s := range st.Sectors {
		if s.Slug != sector {
			continue
		}
		sec, one, c := *s, *st, *t
		sec.Illustrations = nil
		one.Sectors, one.Pages, one.Panorama = []*Sector{&sec}, nil, nil
		one.ThumbAbs, one.CoverAbs = "", ""
		c.Sites, c.DraftSites, c.Langs = []*Site{&one}, nil, nil
		for _, o := range t.Sites {
			if o != st {
				c.DraftSites = append(c.DraftSites, o)
			}
		}
		c.Cover, c.CoverAbs, c.Banner, c.BannerAbs, c.Panorama = "", "", "", "", nil
		return &c
	}
	return nil
}
