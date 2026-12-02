package model

// ForSite renvoie le topo réduit au site slug : un petit topo autonome dont on tire le
// PDF du site seul (téléchargeable depuis sa page web). Titre : le nom du site ;
// sous-titre : le titre du topo ; couverture : celle du site (cover), sinon sa vignette
// (thumb), sinon une mosaïque de ses photos ; introduction : la description du site.
// Auteurs, licence, thème, système de cotation et réglages du PDF sont ceux du topo ;
// les crédits des ouvreurs ne reprennent que les voies du site. Le topo d'origine
// n'est pas modifié (les secteurs et le site sont partagés, en lecture seule).
func (t *Topo) ForSite(slug string) *Topo {
	st := t.Site(slug)
	if st == nil {
		return nil
	}
	c := *t
	c.Sites, c.DraftSites = []*Site{st}, nil
	c.Title = st.Name
	c.Subtitle = t.Title
	c.Slug = t.Slug + "-" + st.Slug
	c.Intro = st.Description
	c.Panorama = nil // panorama d'ensemble du topo : celui du site le remplace (voir le PDF)
	c.SiteOrder = []string{st.Slug}
	c.Cover, c.CoverAbs = "", ""
	switch {
	case st.CoverAbs != "":
		c.Cover, c.CoverAbs = st.Cover, st.CoverAbs
	case st.ThumbAbs != "":
		c.Cover, c.CoverAbs = st.Thumb, st.ThumbAbs
	}
	c.Banner, c.BannerAbs = "", ""
	return &c
}
