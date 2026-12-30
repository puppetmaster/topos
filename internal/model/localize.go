package model

// Localized renvoie une copie du topo dont les textes sont ceux de lang : chaque texte traduit (i18n/<lang>.yaml,
// fichiers Markdown <nom>.<lang>.md) remplace l'original, les autres restent dans la langue principale. Lang de
// la copie devient lang : les libellés générés suivent. Les textes repris sont ceux que listent TopoTexts et
// SiteTexts. Les sites, secteurs, voies, photos et illustrations sont copiés, jamais modifiés ; le reste (tracés,
// images, réglages) est partagé avec t, à lire seulement. lang vide ou principale : t lui-même.
func (t *Topo) Localized(lang string) *Topo {
	if lang == "" || lang == t.Lang {
		return t
	}
	c := *t
	c.Lang, c.mainLang = lang, t.Lang
	tx := func(s string) string { return t.Text(lang, s) }
	c.Title, c.Subtitle = tx(t.Title), tx(t.Subtitle)
	c.Intro = t.IntroIn(lang)
	if t.Authors != nil {
		c.Authors = make([]Credit, len(t.Authors))
		for i, a := range t.Authors {
			c.Authors[i] = Credit{Role: tx(a.Role), Names: a.Names}
		}
	}
	c.CoverDesign = localizedCover(t.CoverDesign, tx)
	c.Panorama = localizedPanorama(t.Panorama, tx)
	sites := map[*Site]*Site{}
	loc := func(src []*Site) []*Site {
		if src == nil {
			return nil
		}
		out := make([]*Site, len(src))
		for i, st := range src {
			if sites[st] == nil {
				sites[st] = st.localized(lang)
			}
			out[i] = sites[st]
		}
		return out
	}
	c.Sites, c.DraftSites = loc(t.Sites), loc(t.DraftSites)
	return &c
}

// PublishedLangs : les langues dans lesquelles le topo est publié (site, PDF), la principale d'abord, puis celles
// de langs qui ont un catalogue de libellés générés (voir Langs), sans doublon. Les autres sont signalées par
// croquis check.
func (t *Topo) PublishedLangs() []string {
	out := []string{t.Lang}
	for _, l := range t.Langs {
		if ValidLangCode(l) && inList(Langs, l) && !inList(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// FileBase : nom des fichiers produits pour le topo, sans extension (PDF, miniature, fichiers de l'imprimerie) :
// le slug, suivi de la langue pour une copie traduite (« demo.en »).
func (t *Topo) FileBase() string {
	if t.mainLang != "" && t.Lang != t.mainLang {
		return t.Slug + "." + t.Lang
	}
	return t.Slug
}

// localized : copie du site dans lang (voir Topo.Localized).
func (st *Site) localized(lang string) *Site {
	c := *st
	tx := func(s string) string { return st.Text(lang, s) }
	c.Name, c.Description, c.Approach = tx(st.Name), tx(st.Description), tx(st.Approach)
	c.Warning = localizedWarning(st.Warning, tx)
	c.CoverDesign = localizedCover(st.CoverDesign, tx)
	c.Panorama = localizedPanorama(st.Panorama, tx)
	if st.Pages != nil {
		c.Pages = make([]SitePage, len(st.Pages))
		for i := range st.Pages {
			p := st.Pages[i]
			p.Title, p.Text = tx(p.Title), st.Pages[i].TextIn(lang)
			c.Pages[i] = p
		}
	}
	if st.Sectors != nil {
		c.Sectors = make([]*Sector, len(st.Sectors))
		for i, s := range st.Sectors {
			c.Sectors[i] = s.localized(tx)
		}
	}
	return &c
}

// localized : copie du secteur, de ses photos, illustrations et voies, textes passés par tx.
func (s *Sector) localized(tx func(string) string) *Sector {
	c := *s
	c.Name, c.Description, c.Approach = tx(s.Name), tx(s.Description), tx(s.Approach)
	c.Warning = localizedWarning(s.Warning, tx)
	if s.Photos != nil {
		c.Photos = make([]Photo, len(s.Photos))
		for i, p := range s.Photos {
			p.Caption = tx(p.Caption)
			p.Annotations = localizedAnnotations(p.Annotations, tx)
			p.Schema = localizedSchema(p.Schema, tx)
			if f := p.SchemaFrom; f != nil {
				p.SchemaFrom = &SchemaRef{Site: f.Site, Sector: f.Sector, Name: f.Name, items: localizedSchema(f.items, tx), annots: f.annots}
			}
			c.Photos[i] = p
		}
	}
	if s.Illustrations != nil {
		c.Illustrations = make([]Illustration, len(s.Illustrations))
		for i, il := range s.Illustrations {
			il.Caption = tx(il.Caption)
			c.Illustrations[i] = il
		}
	}
	if s.Routes != nil {
		c.Routes = make([]*Route, len(s.Routes))
		for i, r := range s.Routes {
			rc := *r
			rc.Name, rc.Description = tx(r.Name), tx(r.Description)
			rc.Warning = localizedWarning(r.Warning, tx)
			if r.Pitches != nil {
				rc.Pitches = make([]Pitch, len(r.Pitches))
				for j, p := range r.Pitches {
					p.Name, p.Description = tx(p.Name), tx(p.Description)
					rc.Pitches[j] = p
				}
			}
			if ch := r.Choice; ch != nil {
				rc.Choice = &Choice{Draws: ch.Draws, Why: tx(ch.Why), Crux: tx(ch.Crux), Tips: tx(ch.Tips), Frame: ch.Frame}
			}
			c.Routes[i] = &rc
		}
	}
	return &c
}

// localizedWarning : l'avertissement traduit, s'il reste un avertissement valide (une ligne, longueur bornée) ;
// sinon l'original.
func localizedWarning(s string, tx func(string) string) string {
	if v := tx(s); ValidWarning(v) == nil {
		return v
	}
	return s
}

func localizedCover(d *CoverDesign, tx func(string) string) *CoverDesign {
	if d == nil || len(d.Texts) == 0 {
		return d
	}
	c := *d
	c.Texts = make([]CoverText, len(d.Texts))
	for i, t := range d.Texts {
		t.Text = tx(t.Text)
		c.Texts[i] = t
	}
	return &c
}

func localizedPanorama(p *Panorama, tx func(string) string) *Panorama {
	if p == nil {
		return nil
	}
	c := *p
	c.Caption = tx(p.Caption)
	c.Annotations = localizedAnnotations(p.Annotations, tx)
	return &c
}

func localizedAnnotations(as []Annotation, tx func(string) string) []Annotation {
	if as == nil {
		return nil
	}
	out := make([]Annotation, len(as))
	for i, a := range as {
		a.Text = tx(a.Text)
		out[i] = a
	}
	return out
}
