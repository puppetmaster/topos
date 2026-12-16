package model

// ForSite renvoie le topo réduit au site slug : un petit topo autonome dont on tire le
// PDF du site seul (téléchargeable depuis sa page web). Titre : le nom du site ;
// sous-titre : le titre du topo ; couverture : celle du site (cover, cover_design), sinon la
// couverture générée (mosaïque de ses photos et son nom) ; introduction : la description du site.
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
	c.CoverDesign, c.CoverTitle = st.CoverDesign, nil
	// couverture : celle du site (image, textes composés) ; sans elle, la couverture générée (photos du
	// site et cartouche avec son nom) : une vignette n'est pas une couverture, son nom n'y serait pas écrit
	if st.CoverAbs != "" {
		c.Cover, c.CoverAbs = st.Cover, st.CoverAbs
	}
	c.Banner, c.BannerAbs = "", ""
	return &c
}
