package model

// ForSector renvoie le topo réduit à UN secteur : un petit topo autonome dont on tire
// l'aperçu des pages de ce secteur (aperçu de la mise en page du PDF dans l'éditeur).
// Comme ForSite, il ne touche pas au topo d'origine ; en plus, il n'a ni couverture,
// ni introduction, ni panorama, ni page libre de site : seul le secteur compte.
// site est le slug du site ; vide, le secteur doit alors être unique dans le topo
// (nil si plusieurs sites en ont un). Renvoie nil si le secteur est introuvable.
func (t *Topo) ForSector(site, sector string) *Topo {
	var st *Site
	var sec *Sector
	if site != "" {
		if st = t.Site(site); st != nil {
			sec = st.Sector(sector)
		}
	} else if refs := t.FindSectors(sector); len(refs) == 1 {
		st, sec = refs[0].Site, refs[0].Sector
	}
	if sec == nil {
		return nil
	}
	s := *st // copie : le site d'origine garde tous ses secteurs
	s.Sectors = []*Sector{sec}
	s.Order = nil
	s.Pages = nil
	s.Panorama = nil
	s.Cover, s.CoverAbs = "", ""
	c := *t
	c.Sites = []*Site{&s}
	c.Title = sec.Name
	c.Subtitle = st.Name
	c.Slug = t.Slug + "-" + st.Slug + "-" + sec.Slug
	c.Intro = ""
	c.Panorama = nil
	c.SiteOrder = []string{st.Slug}
	c.Cover, c.CoverAbs = "", ""
	c.Banner, c.BannerAbs = "", ""
	return &c
}
