// Construction des pages du site (secteurs, voies, tracés, étiquettes).

package site

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"cmp"
	"fmt"
	"html/template"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

func (b *builder) build() (*Page, error) {
	rc := b.rc
	t := rc.Topo
	p := &Page{
		Topo: t, Lang: t.Lang, Title: t.Title, Date: i18n.MonthYear(t.Lang, t.Date, true), Authors: t.CreditedAuthors(),
		Labels: labels(t.Lang), CoverTitle: t.ShowCoverTitle(),
		Intro: mdBlock(t.Intro), LicenseURL: model.LicenseURL(t.License), MadeWith: render.MadeWith(), MadeWithURL: render.MadeWithURL,
		RouteLayout: rc.Theme.RouteLayout(), Badge: rc.Theme.BadgeShape(), Openers: t.OpenerCredits(), ThemeColor: rc.Theme.Colors.Accent,
	}
	if t.Title != "" && t.Subtitle != "" {
		p.Title = t.Title + " — " + t.Subtitle
	}
	css, err := b.themeCSS()
	if err != nil {
		return nil, err
	}
	p.ThemeCSS = css
	for _, k := range append(t.System.Bands(), "?") {
		p.Bands = append(p.Bands, BandView{k, rc.Theme.BandColor(k), rc.Theme.BandText(k)})
	}
	p.Multi = t.MultiSite()
	for _, st := range t.DraftSites {
		p.Drafts = append(p.Drafts, st.Name)
	}
	if t.Cover != "" {
		if p.Cover, err = b.images(t.CoverAbs, "cover"); err != nil {
			return nil, err
		}
		p.Cover.Alt = t.Title
	}
	// panorama du topo : celle de la page d'accueil ; avec un seul site, c'est
	// celle du site s'il en a une (topo hérité : celle de topo.yaml, la même).
	if t.BannerAbs != "" { // bannière choisie : l'en-tête de l'accueil
		if p.Banner, err = b.images(t.BannerAbs, "banniere"); err != nil {
			return nil, err
		}
		p.Banner.Alt = t.Title
	}
	pano := t.Panorama
	if !p.Multi && t.Sites[0].Panorama != nil {
		pano = t.Sites[0].Panorama
	}
	if pano != nil {
		if p.Panorama, err = b.images(pano.Abs, "panorama"); err != nil {
			return nil, err
		}
		p.Panorama.Alt = pano.Caption
		p.PanoramaCaption = mdInline(pano.Caption)
		p.PanoramaAnnots = annotSet(pano.Annotations, imgAspect(p.Panorama), t.Lang)
		p.PanoramaSprite = annotSprite(p.PanoramaAnnots)
	}
	for _, st := range t.Sites {
		if !model.ValidSlug(st.Slug) {
			return nil, fmt.Errorf("identifiant de site invalide %q", st.Slug)
		}
		stv := &SiteView{
			Slug: st.Slug, Name: st.Name, Approach: st.Approach, Description: mdBlock(st.Description),
			NumSectors: len(st.Sectors), NumRoutes: st.NumRoutes(), URL: st.Slug + "/index.html", Draft: st.Draft,
		}
		stv.Banner, stv.Warn = banner(render.SiteWarnings(st), t.Lang, p.Labels), render.SiteHasWarning(st)
		if !p.Multi {
			p.HomeBanner = stv.Banner
		}
		stv.Access = accessView(st, t.Lang, p.Labels)
		if !p.Multi {
			p.Access = stv.Access
		}
		if loc := st.Location; loc != nil {
			stv.MapURL = fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.5f&mlon=%.5f#map=14/%.5f/%.5f", loc.Lat, loc.Lon, loc.Lat, loc.Lon)
		}
		if p.Multi && st.Panorama != nil {
			if stv.Panorama, err = b.images(st.Panorama.Abs, st.Slug+"-panorama"); err != nil {
				return nil, err
			}
			stv.Panorama.Alt = st.Panorama.Caption
			stv.PanoramaCaption = mdInline(st.Panorama.Caption)
			stv.PanoramaAnnots = annotSet(st.Panorama.Annotations, imgAspect(stv.Panorama), t.Lang)
			stv.PanoramaSprite = annotSprite(stv.PanoramaAnnots)
		}
		if st.ThumbAbs != "" { // vignette choisie (site.yaml : thumb) ; sinon la première photo de ses secteurs
			img, err := b.images(st.ThumbAbs, st.Slug+"-vignette")
			if err != nil {
				return nil, err
			}
			if stv.Thumb, err = b.thumb(st.ThumbAbs, st.Slug+"-vignette", img); err != nil {
				return nil, err
			}
			stv.Thumb.Alt = st.Name
			stv.Hero = img // la vignette sert aussi d'en-tête (la couverture du PDF porte souvent son titre)
		}
		if p.Multi && stv.Hero == nil && st.CoverAbs != "" { // couverture du PDF : souvent titrée, en repli

			if stv.Hero, err = b.images(st.CoverAbs, st.Slug+"-couverture"); err != nil {
				return nil, err
			}
		}
		if !p.Multi {
			p.MapURL = stv.MapURL
		}
		for _, pg := range st.Pages {
			pv, err := b.sitePage(st, &pg, p.Multi)
			if err != nil {
				return nil, err
			}
			if pv != nil {
				stv.Pages = append(stv.Pages, pv)
			}
		}
		if !p.Multi {
			p.Pages = stv.Pages
		}
		siteCounts := map[string]int{}
		for _, s := range st.Sectors {
			if err := b.sectorView(p, st, stv, s, siteCounts); err != nil {
				return nil, err
			}
		}
		for _, bk := range append(t.System.Bands(), "?") {
			if n := siteCounts[bk]; n > 0 {
				stv.Histogram = append(stv.Histogram, HistView{Band: bk, Color: rc.Theme.BandColor(bk), Count: n, Pct: 100 * float64(n) / float64(stv.NumRoutes)})
			}
		}
		relHistogram(stv.Histogram)
		stv.GradeRange = gradeRange(stv.Histogram)
		stv.Orientations = siteOrientations(st, t.Lang)
		stv.Compass = siteCompass(stv.Orientations, len(st.Sectors), t.Lang)
		if stv.Hero == nil {
			stv.Hero = siteHero(stv)
		}
		p.Sites = append(p.Sites, stv)
	}
	p.Legend = render.TopoLegend(rc)
	p.LegendSprite = legendSprite(p.Legend)
	p.Stats, p.HeroArt = homeStats(p, t.System.Bands()), heroArt(p)
	sort.SliceStable(p.Routes, func(i, j int) bool {
		return model.Slugify(p.Routes[i].Name) < model.Slugify(p.Routes[j].Name)
	})
	return p, nil
}

// sectorView : un secteur pour le site, ajouté à la page (p.Sectors, p.Routes) et à son site (stv) : présentation,
// avertissement, histogramme, photos et tracés, sprites des relais et annotations, illustrations, voies. Ses
// cotations s'ajoutent à siteCounts.
func (b *builder) sectorView(p *Page, st *model.Site, stv *SiteView, s *model.Sector, siteCounts map[string]int) error {
	rc := b.rc
	t := rc.Topo
	if !model.ValidSlug(s.Slug) {
		return fmt.Errorf("identifiant de secteur invalide %q", s.Slug)
	}
	imgPrefix := s.Slug
	sv := &SectorView{
		Site: stv,
		Slug: s.Slug, Name: s.Name, Approach: s.Approach, Orientation: s.Orientation, OrientIcon: orientIcon(s.Orientation, t.Lang),
		Description: mdBlock(s.Description), NumRoutes: len(s.Routes), URL: "secteurs/" + s.Slug + ".html",
	}
	sv.Banner, sv.Warn = banner(render.SectorWarnings(st, s), t.Lang, p.Labels), render.SectorHasWarning(st, s)
	if p.Multi {
		imgPrefix = st.Slug + "-" + s.Slug
		sv.URL = st.Slug + "/" + s.Slug + ".html"
	}
	gpx := gpxFile // la page d'un secteur est dans le dossier de son site, ou dans secteurs/ pour un topo à un seul site
	if !p.Multi {
		gpx = "../" + gpxFile
	}
	sv.Access = sectorAccess(s, gpx, p.Labels)
	for _, h := range t.Histogram(s) {
		if h.Count == 0 {
			continue
		}
		sv.Histogram = append(sv.Histogram, HistView{Band: h.Band, Color: rc.Theme.BandColor(h.Band), Count: h.Count, Pct: 100 * float64(h.Count) / float64(len(s.Routes))})
	}
	photoByID := map[string]*PhotoView{}
	usedBelays := map[string]bool{}
	photoLabel := p.Labels["photo"]
	for i := range s.Photos {
		if err := b.photoView(s, &s.Photos[i], sv, imgPrefix, photoLabel, photoByID, usedBelays); err != nil {
			return err
		}
	}
	var ids []string
	for _, id := range belay.IDs() {
		if usedBelays[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		sv.BelaySprite = template.HTML(belay.Symbols(ids...)) // SVG constant de internal/belay
	}
	var sets []*AnnotSet
	for _, pv := range sv.Photos {
		sets = append(sets, pv.Annots)
	}
	sv.AnnotSprite = annotSprite(sets...)
	for i, il := range s.Illustrations {
		img, err := b.images(il.Abs, fmt.Sprintf("%s-illus%d", imgPrefix, i))
		if err != nil {
			return err
		}
		img.Alt = il.Caption
		if img.Alt == "" {
			img.Alt = s.Name
		}
		dark, err := b.cutout(il.Abs, fmt.Sprintf("%s-illus%d", imgPrefix, i))
		if err != nil {
			return err
		}
		sv.Illustrations = append(sv.Illustrations, &IllustrationView{Image: *img, Dark: dark, Caption: mdInline(il.Caption), Credit: il.Credit})
	}
	byRoute := map[*model.Route]*RouteView{}
	for _, r := range s.Routes {
		rv := b.routeView(st, s, sv, r, photoByID, p.Multi)
		sv.Routes = append(sv.Routes, rv)
		p.Routes = append(p.Routes, rv)
		byRoute[r] = rv
	}
	sv.Overview, sv.Parts = partViews(s, photoByID, byRoute)
	for _, pv := range sv.Photos {
		if pv.Drawing != nil {
			pv.Drawing.Zones = pv.Zones // la place des sous-secteurs, la même sur le dessin
		}
	}
	if len(sv.Parts) > 0 {
		placeIllustrations(sv.Illustrations, len(sv.Parts[0].Routes)) // avec le premier sous-secteur
	} else {
		placeIllustrations(sv.Illustrations, len(s.Routes))
	}
	for _, h := range t.Histogram(s) {
		siteCounts[h.Band] += h.Count
	}
	if stv.Thumb == nil && sv.Thumb != nil {
		stv.Thumb = sv.Thumb
	}
	sv.GradeRange = gradeRange(sv.Histogram)
	stv.Sectors = append(stv.Sectors, sv)
	p.Sectors = append(p.Sectors, sv)
	return nil
}

// photoView : une photo d'un secteur pour le site, ajoutée à sv (et à photoByID) : image et texte de
// remplacement, tailles de texte, annotations, tracés des voies, légende ; la première fait la vignette du
// secteur. Les types de relais tracés s'ajoutent à usedBelays.
func (b *builder) photoView(s *model.Sector, ph *model.Photo, sv *SectorView, imgPrefix, photoLabel string, photoByID map[string]*PhotoView, usedBelays map[string]bool) error {
	rc := b.rc
	if !model.ValidID(ph.ID) {
		return fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, ph.ID)
	}
	name := imgPrefix + "-" + ph.ID
	pv, err := b.photoLayer(rc, s, ph, name, ph.ID, usedBelays)
	if err != nil {
		return err
	}
	img := &pv.Image
	img.Alt = fmt.Sprintf("%s — %s", s.Name, photoLabel)
	if ph.Caption != "" {
		img.Alt = ph.Caption
	}
	if pv.Drawing, err = b.photoDrawing(s, ph, name, img.Alt); err != nil {
		return err
	}
	photoByID[ph.ID] = pv
	sv.Photos = append(sv.Photos, pv)
	if sv.Thumb == nil {
		cp := *img
		th := &cp // un schéma se suffit à toutes les tailles
		if !render.HasDrawing(rc, ph) {
			if th, err = b.thumb(ph.Abs, name, img); err != nil {
				return err
			}
		}
		th.Alt = s.Name
		sv.Thumb = th
	}
	return nil
}

// photoLayer : l'image d'une photo et ce qui s'y dessine (annotations, tracés, étiquettes), dans le style de rc ; id est
// unique dans la page. Les types de relais tracés s'ajoutent à usedBelays (nil : non relevés).
func (b *builder) photoLayer(rc *render.Context, s *model.Sector, ph *model.Photo, name, id string, usedBelays map[string]bool) (*PhotoView, error) {
	img, err := b.photoImages(rc, ph, name)
	if err != nil {
		return nil, err
	}
	pv := &PhotoView{ID: id, Image: *img, Caption: mdInline(ph.Caption), Credit: ph.Credit, Aspect: ph.Aspect(), VBW: 1000, Overlay: s.EffOverlay(ph)}
	sc := render.PhotoScales(rc.Theme, ph)
	pv.GradeScale, pv.BadgeScale = sc.Grade, sc.Badge
	pv.VBH = int(1000/ph.Aspect() + 0.5)
	pv.Annots = annotSet(render.PhotoAnnots(rc, s, ph), ph.Aspect(), rc.Topo.Lang)
	lvs := render.Lines(rc, s, ph)
	if rc.Theme.RouteLayout() == "legend" && pv.Overlay != model.OverlayNone {
		pv.Profile = render.Profile(lvs)
		for i := range pv.Profile {
			pv.Profile[i].X *= 100 // en %, comme les autres positions de la page
		}
	}
	if pv.Overlay == model.OverlayLines {
		if len(s.PartZones(ph.ID)) == 0 || !render.NumsCrowded(lvs, ph.Aspect(), sc.Badge) {
			render.PlaceNums(lvs, ph.Aspect(), sc.Badge)
		}
		pv.NumSize = render.NumSize * render.One(sc.Badge) * 100
	}
	for _, lv := range lvs {
		lw := lineView(lv, pv)
		lw.Halo = len(lw.Pieces) > 0 && rc.Theme.Pitches.Halo.Visible()
		if lw.Common != nil {
			lw.Common.Halo = len(lw.Common.Pieces) > 0 && rc.Theme.Pitches.Halo.Visible()
		}
		pv.Lines = append(pv.Lines, lw)
		if br := lv.Border; br != nil && pv.Overlay != model.OverlayNone {
			pv.Neighbors = append(pv.Neighbors, NeighborView{Text: render.BorderText(lv.Route.Num, br), Href: lw.Href})
		}
		for _, r := range lv.Relays {
			if usedBelays != nil {
				usedBelays[r.Type] = true
			}
		}
	}
	pv.HasLegend = (len(pv.Lines) > 0 && (pv.Overlay == model.OverlayFull || pv.Overlay == model.OverlayLines)) ||
		(pv.Annots != nil && len(pv.Annots.Legend) > 0)
	return pv, nil
}

// routeUID : l'identifiant caché de la voie r, calculé une fois pour tout le topo.
func (b *builder) routeUID(t *model.Topo, r *model.Route) string {
	if b.uidsOf != t {
		b.uids, b.uidsOf = t.RouteIDs(), t
	}
	return b.uids[r]
}

// routeView : une voie pour le site : cotation et couleur de son niveau, ouvreurs, tracée sur une photo du
// secteur ou non, longueurs, avertissement, texte de recherche ; clé de secteur préfixée du site si multi.
func (b *builder) routeView(st *model.Site, s *model.Sector, sv *SectorView, r *model.Route, photoByID map[string]*PhotoView, multi bool) *RouteView {
	rc := b.rc
	t := rc.Topo
	color := rc.Theme.BandColor(r.Parsed.Band)
	g := r.EffGrade()
	if g == "" {
		g = "?"
	}
	op := "" // pas d'ouvreur : rien (« Inconnu » sur chaque ligne n'était que du bruit)
	if len(r.Openers) > 0 {
		op = strings.Join(r.Openers, ", ")
	}
	rv := &RouteView{
		ID: routeID(r.Num), UID: b.routeUID(t, r), Num: r.Num, Name: r.Name, Grade: g, Band: r.Parsed.Band, Color: color,
		TextColor: rc.Theme.BandText(r.Parsed.Band), Halves: halves(rc.Theme, r.Parsed), Desc: mdInline(r.Description), Openers: op, Meta: routeMeta(r),
		Status: r.Status, Sector: sv, HasLine: slices.ContainsFunc(r.AllLines(), func(l *model.Line) bool { return photoByID[l.Photo] != nil }), Rank: r.Parsed.Rank,
		SectorKey: s.Name, SectorLabel: s.Name, Length: r.EffLength(),
	}
	if multi {
		rv.SectorKey, rv.SectorLabel = st.Name+" — "+s.Name, st.Name+" · "+s.Name
	}
	if r.MultiPitch() {
		for i, pt := range r.Pitches {
			pg, _ := t.System.Parse(pt.Grade)
			rv.Pitches = append(rv.Pitches, PitchRowView{
				N: fmt.Sprintf("L%d", i+1), Grade: pt.Grade, Color: rc.Theme.BandColor(pg.Band), TextColor: rc.Theme.BandText(pg.Band), Halves: halves(rc.Theme, pg),
				Name: pt.Name, Length: pt.Length, Bolts: pt.Bolts, Desc: mdInline(pt.Description),
			})
			rv.PitchDetails = rv.PitchDetails || pt.Length > 0 || pt.Bolts > 0 || pt.Name != "" || pt.Description != ""
		}
	}
	rv.Warn, rv.WarnText = render.RouteWarned(r), mdInline(render.WarningText(r.Warning))
	rv.Concerned = render.RouteConcerned(st, s, r)
	if c := r.Choice; r.Chosen() {
		rv.Draws, rv.DrawsLabel = c.Draws, i18n.T(t.Lang, model.ChoiceLabel(c.Draws))
		lb := labels(t.Lang)
		for _, x := range []struct{ key, text string }{{"choice_why", c.Why}, {"choice_crux", c.Crux}, {"choice_tips", c.Tips}} {
			if strings.TrimSpace(x.text) != "" {
				rv.Choice = append(rv.Choice, ChoiceTextView{lb[x.key], mdBlock(x.text)})
			}
		}
	}
	rv.Text = searchText(r)
	return rv
}

// themeCSS : polices (thème, annotations) et variables CSS du thème (couleurs des niveaux, accent,
// avertissement, polices, halo des grandes voies, coins des illustrations), dans un ordre fixe.
func (b *builder) themeCSS() (template.CSS, error) {
	rc := b.rc
	var css strings.Builder
	css.WriteString(rc.Theme.FontFaceCSS()) // polices ajoutées par le thème du topo
	afc, aerr := b.annotFontCSS()           // polices de la machine nommées par les annotations
	if aerr != nil {
		return "", aerr
	}
	css.WriteString(afc)
	dcss, derr := b.drawnCSS() // version « 1955 » en plus
	if derr != nil {
		return "", derr
	}
	css.WriteString(dcss)
	css.WriteString(":root{")
	// ordre trié : la table Go n'a pas d'ordre fixe, le site doit être reproductible
	bandKeys := make([]string, 0, len(rc.Theme.Colors.Bands))
	for k := range rc.Theme.Colors.Bands {
		bandKeys = append(bandKeys, k)
	}
	sort.Strings(bandKeys)
	for _, k := range bandKeys {
		fmt.Fprintf(&css, "--band-%s:%s;--band-%s-text:%s;", cssKey(k), rc.Theme.BandColor(k), cssKey(k), rc.Theme.BandText(k))
	}
	fmt.Fprintf(&css, "--accent:%s;--warning:%s;--font-title:%q;--font-body:%q;", rc.Theme.Colors.Accent, rc.Theme.WarningColor(), rc.Theme.Fonts.Title, rc.Theme.Fonts.Body)
	if f := rc.Theme.Routes.Font; f != "" {
		fmt.Fprintf(&css, "--font-list:%q;", f)
	}
	if h := rc.Theme.Pitches.Halo; h.Visible() { // halo des grandes voies (couleur, largeur en multiple du trait, opacité)
		fmt.Fprintf(&css, "--pitch-halo:%s;--pitch-halo-w:%s;--pitch-halo-o:%s;", h.Color, strconv.FormatFloat(h.Width, 'f', -1, 64), strconv.FormatFloat(h.Opacity, 'f', -1, 64))
	}
	if r := rc.Theme.PDF.IllustrationCorners; r > 0 { // coins des illustrations (thème, section pdf), en mm comme le PDF
		fmt.Fprintf(&css, "--ill-radius:%smm;", strconv.FormatFloat(r, 'f', -1, 64))
	}
	css.WriteString("}")
	return template.CSS(css.String()), nil
}

func cssKey(k string) string {
	if k == "?" {
		return "unknown"
	}
	return k
}

func routeMeta(r *model.Route) string {
	var parts []string
	if n := r.EffLength(); n > 0 {
		parts = append(parts, fmt.Sprintf("%d m", n))
	}
	return strings.Join(parts, " · ")
}

// nameFontUnits : corps des noms écrits sur les tracés dans un viewBox de 1000
// de large, soit celui des cotations (1,75 % de la largeur de la photo).
const nameFontUnits = 17.5

func lineView(lv render.LineView, pv *PhotoView) *LineView {
	w, h := float64(pv.VBW), float64(pv.VBH)
	var d strings.Builder
	f := func(p geom.Point) string { return fmt.Sprintf("%.1f %.1f", p.X*w, p.Y*h) }
	segPath := func(segs []geom.Bezier) string {
		var b strings.Builder
		for i, s := range segs {
			if i == 0 || s.P0 != segs[i-1].P1 { // partie commune de départ puis d'arrivée : deux morceaux
				b.WriteString("M" + f(s.P0))
			}
			b.WriteString(" C" + f(s.C1) + " " + f(s.C2) + " " + f(s.P1))
		}
		return b.String()
	}
	d.WriteString(segPath(lv.Segs))
	fade := func(color string, fd *render.Fade) template.CSS {
		if fd == nil {
			return ""
		}
		g := FadeView{ID: fmt.Sprintf("fade-%s-%d", model.Slugify(pv.ID), len(pv.Fades)), From: color, To: fd.Color, Y1: fd.A * h, Y2: fd.B * h}
		if fd.Horizontal {
			g.X1, g.Y1, g.X2, g.Y2 = fd.A*w, 0, fd.B*w, 0
		}
		pv.Fades = append(pv.Fades, g)
		return template.CSS("stroke:url(#" + g.ID + ")") //nolint:gosec // G203 : identifiant fait d'un slug et d'un rang
	}
	v := &LineView{
		RouteID: routeID(lv.Route.Num), Num: lv.Route.Num, Label: lv.Route.Name, Band: lv.Route.Parsed.Band,
		Color: lv.Color, TextColor: lv.TextColor, Path: d.String(), Dotted: lv.Dotted, LineWidth: lv.Width, Dash: lv.Dash, LineHalo: lv.Halo, Warned: lv.Warned, WarnSide: lv.WarnSide, WarnOwn: lv.WarnOwn, Closed: lv.Closed,
		LabelPos:  PctPoint{lv.Label.X * 100, lv.Label.Y * 100},
		BadgeEasy: lv.BadgeEasy, BadgeHard: lv.BadgeHard,
		Grade: lv.Grade, GradePos: PctPoint{lv.GradePos.X * 100, lv.GradePos.Y * 100},
		HasNum: lv.NumPos != (geom.Point{}), NumPos: PctPoint{lv.NumPos.X * 100, lv.NumPos.Y * 100},
	}
	if lv.Fade != nil {
		v.Grade2 = grade2(lv.Grade, lv.Fade.Color)
	}
	if lv.Leader {
		v.Leader = "M" + f(lv.Foot) + " L" + f(lv.Label)
	}
	for _, c := range lv.Recalls {
		v.Recalls = append(v.Recalls, PctPoint{c.X * 100, c.Y * 100})
	}
	if br := lv.Border; br != nil {
		// voie voisine : sa fiche est sur la page de son secteur, dans le même dossier que celle-ci
		v.Border, v.Href = true, br.Sector.Slug+".html#"+routeID(br.Route.Num)
		v.RouteID = "voisine-" + model.Slugify(br.Sector.Slug+"-"+br.Route.Num)
	}
	for _, r := range lv.Relays {
		v.Relays = append(v.Relays, RelayView{r.Pos.X * 100, r.Pos.Y * 100, r.Type})
	}
	if len(lv.Starts) > 0 {
		var sp []string
		for _, st := range lv.Starts {
			sp = append(sp, segPath(st))
		}
		v.StartPath, v.StartColor = strings.Join(sp, " "), render.StartColor(lv)
	}
	for _, pc := range lv.PitchPieces {
		v.Pieces = append(v.Pieces, PieceView{Path: segPath(lv.Segs[pc.Seg0:pc.Seg1]), Color: pc.Color, Fade: fade(pc.Color, pc.Fade)})
	}
	if len(v.Pieces) == 0 {
		v.Fade = fade(lv.Color, lv.Fade)
	}
	if c := lv.Common; c != nil {
		cv := &CommonView{Path: segPath(c.Segs), Color: c.Color}
		if c.Mixed(lv.Color) {
			cv.Shared = lv.Color
		}
		if len(c.Pieces) == 0 {
			cv.Fade = fade(c.Color, c.Fade)
		}
		for _, pc := range c.Pieces {
			cv.Pieces = append(cv.Pieces, PieceView{Path: segPath(c.Segs[pc.Seg0:pc.Seg1]), Color: pc.Color, Fade: fade(pc.Color, pc.Fade)})
			if pc.Index >= 0 {
				cv.Pitches = append(cv.Pitches, PitchSegView{N: fmt.Sprintf("L%d", pc.Index+1), Color: pc.Color, Path: segPath(c.Segs[pc.Seg0:pc.Seg1])})
			}
		}
		v.Common = cv
	}
	for _, pl := range lv.PitchLabels {
		v.Pitches = append(v.Pitches, PitchSegView{N: pl.Text, Grade: pl.Grade, Grade2: grade2(pl.Grade, pl.ColorTo), Color: pl.Color, Path: segPath(lv.Segs[pl.Seg0:pl.Seg1]), Pos: PctPoint{pl.Pos.X * 100, pl.Pos.Y * 100}})
	}
	if lv.NameText != "" && len(lv.NamePath) >= 2 {
		var np strings.Builder
		for i, q := range lv.NamePath {
			if i == 0 {
				np.WriteString("M")
			} else {
				np.WriteString(" L")
			}
			np.WriteString(f(q))
		}
		v.NameText, v.NamePath = lv.NameText, np.String()
		v.NameFont = nameFontUnits * lv.NameScale * w / 1000
	}
	return v
}

// siteLabels : libellés du site (gabarits, .Labels).
var siteLabels = map[string]string{
	"access":            i18n.K("Accès"),
	"all":               i18n.K("Toutes"),
	"all_sectors":       i18n.K("Tous les secteurs"),
	"all_sites":         i18n.K("Tous les sites"),
	"approach":          i18n.K("Approche"),
	"belay_legend":      i18n.K("Légende"),
	"legend_intro":      i18n.K("Les symboles dessinés sur les photos de ce topo."),
	"bolts":             i18n.K("dég."),
	"breadcrumb":        i18n.K("Fil d'Ariane"),
	"by_grade":          i18n.K("Cotation"),
	"by_name":           i18n.K("Nom"),
	"by_sector":         i18n.K("Secteur"),
	"choose_pdf":        i18n.K("Télécharger un PDF"),
	"close":             i18n.K("Fermer"),
	"copied":            i18n.K("Copié"),
	"copy":              i18n.K("Copier les coordonnées"),
	"copy_short":        i18n.K("Copier"),
	"credits":           i18n.K("Crédits"),
	"download":          i18n.K("Télécharger"),
	"download_pdf":      i18n.K("Télécharger le PDF"),
	"download_site_pdf": i18n.K("Télécharger le PDF du site"),
	"draft":             i18n.K("En construction"),
	"explore_sectors":   i18n.K("Explorer les secteurs"),
	"explore_sites":     i18n.K("Explorer les sites"),
	"filter":            i18n.K("Filtrer par cotation"),
	"filters":           i18n.K("Filtres"),
	"gpx":               i18n.K("Fichier GPX"),
	"gpx_hint":          i18n.K("Les points d'accès et le sentier, à ouvrir dans une application de randonnée"),
	"foot":              i18n.K("Pied de la falaise"),
	"google_maps":       i18n.K("Google Maps"),
	"grade":             i18n.K("Cotation"),
	"grade_range":       i18n.K("Cotation"),
	"grades":            i18n.K("Cotations"),
	"grades_lc":         i18n.K("cotations"),
	"grades_to":         i18n.K("à"),
	"closed":            i18n.K("Fermée"),
	"hide_closed":       i18n.K("Masquer projets et voies fermées"),
	"home":              i18n.K("Accueil"),
	"illustrations":     i18n.K("Illustrations"),
	"intro":             i18n.K("Présentation"),
	"key_figures":       i18n.K("En chiffres"),
	"language":          i18n.K("Langue"),
	"length":            i18n.K("Longueur (m)"),
	"license":           i18n.K("Licence"),
	"made_with":         i18n.K("Réalisé avec"),
	"map":               i18n.K("Voir sur la carte"),
	"maps_app":          i18n.K("Application de cartes"),
	"max":               i18n.K("maxi"),
	"min":               i18n.K("mini"),
	"more_links":        i18n.K("Autres liens"),
	"next":              i18n.K("Secteur suivant"),
	"no_result":         i18n.K("Aucune voie ne correspond."),
	"offline_ready":     i18n.K("Disponible hors ligne"),
	"offline_wait":      i18n.K("Mise en cache pour l'usage hors ligne…"),
	"only_multi":        i18n.K("Grandes voies seulement"),
	"only_warn":         i18n.K("Avec un avertissement"),
	"opener":            i18n.K("Ouvreur"),
	"openers":           i18n.K("Les voies ont été ouvertes par"),
	"orient_known":      i18n.K("Indiquée pour %d secteur(s) sur %d."),
	"orientation":       i18n.K("Orientation"),
	"panorama":          i18n.K("Vue d'ensemble"),
	"parking":           i18n.K("Parking"),
	"pdf_full":          i18n.K("Topo complet"),
	"pdf_site":          i18n.K("Site seul"),
	"pdf_booklet":       i18n.K("Fascicule"),
	"pdf_1955":          i18n.K("Topo complet, les falaises dessinées au trait"),
	"version_1955":      i18n.K("Version 1955"),
	"drawing_1955":      i18n.K("Dessin 1955"),
	"photo_or_drawing":  i18n.K("Photo ou dessin de la falaise"),
	"choices":           i18n.K("Voies choisies"),
	"choices_lc":        i18n.K("voies choisies"),
	"download_booklet":  i18n.K("Fascicule des voies choisies"),
	"download_poster":   i18n.K("Affiche à imprimer"),
	"choice_why":        i18n.K("Pourquoi on l'aime"),
	"choice_crux":       i18n.K("Le pas clé"),
	"choice_tips":       i18n.K("Conseils"),
	"photo":             i18n.K("Photo"),
	"profile":           i18n.K("Profil de la paroi : chaque voie à son pied, plus haute quand elle est plus dure."),
	"neighbors":         i18n.K("Voies voisines"),
	"pitches":           i18n.K("Longueurs"),
	"prev":              i18n.K("Secteur précédent"),
	"published":         i18n.K("Parution"),
	"read_more":         i18n.K("À lire"),
	"more_filters":      i18n.K("Filtres"),
	"reset":             i18n.K("Effacer les filtres"),
	"route":             i18n.K("voie"),
	"route_sector":      i18n.K("Itinéraire vers le départ du secteur"),
	"sector_foot":       i18n.K("Départ du secteur"),
	"trail":             i18n.K("Sentier d'approche"),
	"route_foot":        i18n.K("Itinéraire vers le pied de la falaise"),
	"route_index":       i18n.K("Toutes les voies"),
	"route_parking":     i18n.K("Itinéraire vers le parking"),
	"route_short":       i18n.K("Itinéraire"),
	"route_site":        i18n.K("Itinéraire vers le site"),
	"routes":            i18n.K("voies"),
	"report":            i18n.K("Signaler une erreur"),
	"report_short":      i18n.K("Signaler"),
	"report_body":       i18n.K("Ce qui ne va pas :"),
	"report_page":       i18n.K("Page"),
	"report_route":      i18n.K("Voie"),
	"report_topo":       i18n.K("Topo"),
	"routes_one":        i18n.K("voie"),
	"search":            i18n.K("Rechercher une voie…"),
	"search_go":         i18n.K("Rechercher"),
	"search_label":      i18n.K("Rechercher par nom, numéro, cotation ou mot-clé"),
	"search_routes":     i18n.K("Rechercher une voie"),
	"sector":            i18n.K("Secteur"),
	"sectors":           i18n.K("Secteurs"),
	"sectors_lc":        i18n.K("secteurs"),
	"sectors_of":        i18n.K("Secteurs"),
	"sectors_one":       i18n.K("secteur"),
	"see_in_list":       i18n.K("Voir dans la liste"),
	"site":              i18n.K("Site"),
	"site_index":        i18n.K("Retour au site"),
	"site_point":        i18n.K("Position du site"),
	"sites":             i18n.K("Sites"),
	"sites_lc":          i18n.K("sites"),
	"sites_one":         i18n.K("site"),
	"share":             i18n.K("Partager"),
	"share_image":       i18n.K("Image à partager"),
	"share_wait":        i18n.K("Préparation de l'image…"),
	"share_error":       i18n.K("L'image n'a pas pu être créée."),
	"skip":              i18n.K("Aller au contenu"),
	"sort":              i18n.K("Trier"),
	"hover_hint":        i18n.K("Survolez une voie pour voir ses infos, cliquez pour la mettre en évidence."),
	"tap_hint":          i18n.K("Touchez une voie pour voir ses infos, appui long pour la retrouver dans la liste."),
	"parts":             i18n.K("Sous-secteurs"),
	"view_routes":       i18n.K("Toutes les voies"),
	"warning":           i18n.K("Attention"),
	"weather":           i18n.K("Météo"),
	"cancel":            i18n.K("Annuler"),
	"save":              i18n.K("Enregistrer"),
	"log":               i18n.K("Carnet"),
	"log_mine":          i18n.K("Mon carnet"),
	"log_done":          i18n.K("Faite"),
	"log_todo":          i18n.K("À faire"),
	"log_none":          i18n.K("Pas dans mon carnet"),
	"log_new":           i18n.K("Pas encore dans mon carnet"),
	"log_count_done":    i18n.K("Faites"),
	"log_date":          i18n.K("Date"),
	"log_note":          i18n.K("Note"),
	"log_show":          i18n.K("Afficher"),
	"log_private":       i18n.K("Votre carnet reste sur cet appareil : personne d'autre ne le voit."),
	"log_backup":        i18n.K("Effacer les données du navigateur l'efface aussi : gardez-en une copie dans un fichier."),
	"log_empty":         i18n.K("Cochez les voies que vous avez faites, dans la page de leur secteur."),
	"log_export":        i18n.K("Garder une copie"),
	"log_import":        i18n.K("Reprendre une copie"),
	"log_loaded":        i18n.K("Voies reprises"),
	"log_bad":           i18n.K("Ce fichier n'est pas un carnet."),
	"log_lost":          i18n.K("Voies de votre carnet qui ne sont plus dans le topo"),
	"log_error":         i18n.K("Le carnet n'a pas pu être enregistré : ce navigateur manque de place."),
	"zoom":              i18n.K("Agrandir la photo"),
	"zoom_in":           i18n.K("Zoomer"),
	"zoom_out":          i18n.K("Dézoomer"),
}

// Plural : libellé one ou other (clés de siteLabels) selon n et la langue de la page.
func (p *Page) Plural(n int, one, other string) string {
	return i18n.Plural(p.Lang, n, p.Labels[one], p.Labels[other])
}

func labels(lang string) map[string]string {
	l := render.Labels(siteLabels, lang)
	l["colon"] = i18n.Colon(lang)
	return l
}

// partViews : vue d'ensemble et sous-secteurs du secteur (nil, nil sans sous-secteur). Ancres
// « sous-secteur-<nom> », uniques dans la page ; une voie déjà listée plus haut y est marquée Dup.
func partViews(s *model.Sector, photoByID map[string]*PhotoView, byRoute map[*model.Route]*RouteView) ([]*PhotoView, []*PartView) {
	overview, parts := s.Parts()
	if parts == nil {
		return nil, nil
	}
	var ov []*PhotoView
	for _, p := range overview {
		ov = append(ov, photoByID[p.ID])
	}
	seen := map[*model.Route]bool{}
	anchors := map[string]bool{}
	var out []*PartView
	for i, pt := range parts {
		a := "sous-secteur-" + cmp.Or(model.Slugify(pt.Name), strconv.Itoa(i+1))
		for k := 2; anchors[a]; k++ {
			a = fmt.Sprintf("sous-secteur-%s-%d", model.Slugify(pt.Name), k)
		}
		anchors[a] = true
		pv := &PartView{Name: pt.Name, Anchor: a}
		for _, p := range pt.Photos {
			pv.Photos = append(pv.Photos, photoByID[p.ID])
		}
		for _, r := range pt.Routes {
			pv.Routes = append(pv.Routes, PartRoute{byRoute[r], seen[r]})
			seen[r] = true
		}
		if n := len(pt.Routes); n == 1 {
			pv.Range = pt.Routes[0].Num
		} else if n > 1 {
			pv.Range = pt.Routes[0].Num + "–" + pt.Routes[n-1].Num
		}
		out = append(out, pv)
	}
	byName := map[string]*PartView{}
	for _, pv := range out {
		byName[pv.Name] = pv
	}
	for _, p := range overview {
		v := photoByID[p.ID]
		if v == nil {
			continue
		}
		for _, z := range s.PartZones(p.ID) {
			if pv := byName[z.Part]; pv != nil {
				r := z.Rect
				const eps = 1e-3 // bord de la photo : pas de trait
				var edge []string
				for _, e := range []struct {
					on   bool
					name string
				}{{r[1] < eps, "t"}, {r[1]+r[3] > 1-eps, "b"}, {r[0] < eps, "l"}, {r[0]+r[2] > 1-eps, "r"}} {
					if e.on {
						edge = append(edge, " e-"+e.name)
					}
				}
				v.Zones = append(v.Zones, ZoneView{Name: pv.Name, Anchor: pv.Anchor, Range: pv.Range,
					Edges: strings.Join(edge, ""), X: r[0] * 100, Y: r[1] * 100, W: r[2] * 100, H: r[3] * 100})
			}
		}
	}
	return ov, out
}
