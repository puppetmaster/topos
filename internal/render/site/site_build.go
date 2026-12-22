// Construction des pages du site (secteurs, voies, tracés, étiquettes).

package site

import (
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
		Topo: t, Lang: t.Lang, Title: t.Title, Date: t.Date, Authors: t.Authors,
		Labels: labels(t.Lang), CoverTitle: t.ShowCoverTitle(),
		Intro: mdBlock(t.Intro), LicenseURL: model.LicenseURL(t.License), MadeWith: render.MadeWith(),
		Openers: t.OpenerCredits(), ThemeColor: rc.Theme.Colors.Accent,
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
		stv.Access = accessView(st, p.Labels)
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
	t := rc.Topo
	if !model.ValidID(ph.ID) {
		return fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, ph.ID)
	}
	img, err := b.images(ph.Abs, imgPrefix+"-"+ph.ID)
	if err != nil {
		return err
	}
	img.Alt = fmt.Sprintf("%s — %s", s.Name, photoLabel)
	if ph.Caption != "" {
		img.Alt = ph.Caption
	}
	pv := &PhotoView{ID: ph.ID, Image: *img, Caption: mdInline(ph.Caption), Credit: ph.Credit, Aspect: ph.Aspect(), VBW: 1000, Overlay: s.EffOverlay(ph)}
	sc := render.PhotoScales(rc.Theme, ph)
	pv.GradeScale, pv.BadgeScale = sc.Grade, sc.Badge
	pv.VBH = int(1000/ph.Aspect() + 0.5)
	pv.Annots = annotSet(ph.Annotations, ph.Aspect(), t.Lang)
	photoByID[ph.ID] = pv
	sv.Photos = append(sv.Photos, pv)
	if sv.Thumb == nil {
		th, err := b.thumb(ph.Abs, imgPrefix+"-"+ph.ID, img)
		if err != nil {
			return err
		}
		th.Alt = s.Name
		sv.Thumb = th
	}
	lvs := render.Lines(rc, s, ph)
	if pv.Overlay == model.OverlayLines {
		render.PlaceNums(lvs, ph.Aspect(), sc.Badge)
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
			usedBelays[r.Type] = true
		}
	}
	if pv.Overlay == model.OverlayFull {
		for _, id := range render.LegendTypes(lvs) {
			pv.Legend = append(pv.Legend, LegendItem{Type: id, Label: belay.Label(id, t.Lang)})
		}
		if rc.Theme.Pitches.Halo.Visible() && render.HasPitchHalo(lvs) {
			pv.Legend = append(pv.Legend, LegendItem{Type: render.HaloLegendType, Label: render.HaloLegendLabel(t.Lang)})
		}
	}
	return nil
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
	op := "" // pas d'ouvreur : rien (« Inconnu » sur chaque ligne n'était que du bruit) ; le PDF garde « Inconnu »
	if len(r.Openers) > 0 {
		op = strings.Join(r.Openers, ", ")
	}
	rv := &RouteView{
		ID: routeID(r.Num), Num: r.Num, Name: r.Name, Grade: g, Band: r.Parsed.Band, Color: color,
		TextColor: rc.Theme.BandText(r.Parsed.Band), Desc: mdInline(r.Description), Openers: op, Meta: routeMeta(r),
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
				N: fmt.Sprintf("L%d", i+1), Grade: pt.Grade, Color: rc.Theme.BandColor(pg.Band), TextColor: rc.Theme.BandText(pg.Band),
				Name: pt.Name, Length: pt.Length, Bolts: pt.Bolts, Desc: mdInline(pt.Description),
			})
			rv.PitchDetails = rv.PitchDetails || pt.Length > 0 || pt.Bolts > 0 || pt.Name != "" || pt.Description != ""
		}
	}
	rv.Warn, rv.WarnText = render.RouteWarned(st, s, r), mdInline(render.WarningText(r.Warning))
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
	if r.Status == "closed" {
		parts = append(parts, "fermée")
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
			if i == 0 {
				b.WriteString("M" + f(s.P0))
			}
			b.WriteString(" C" + f(s.C1) + " " + f(s.C2) + " " + f(s.P1))
		}
		return b.String()
	}
	d.WriteString(segPath(lv.Segs))
	v := &LineView{
		RouteID: routeID(lv.Route.Num), Num: lv.Route.Num, Label: lv.Route.Name, Band: lv.Route.Parsed.Band,
		Color: lv.Color, TextColor: lv.TextColor, Path: d.String(), Dotted: lv.Dotted, LineWidth: lv.Width, Dash: lv.Dash, LineHalo: lv.Halo, Warned: lv.Warned, WarnSide: lv.WarnSide, WarnOwn: lv.WarnOwn,
		LabelPos:  PctPoint{lv.Label.X * 100, lv.Label.Y * 100},
		BadgeEasy: lv.BadgeEasy, BadgeHard: lv.BadgeHard,
		Grade: lv.Grade, GradePos: PctPoint{lv.GradePos.X * 100, lv.GradePos.Y * 100},
		HasNum: lv.NumPos != (geom.Point{}), NumPos: PctPoint{lv.NumPos.X * 100, lv.NumPos.Y * 100},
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
		v.Pieces = append(v.Pieces, PieceView{Path: segPath(lv.Segs[pc.Seg0:pc.Seg1]), Color: pc.Color})
	}
	if c := lv.Common; c != nil {
		cv := &CommonView{Path: segPath(c.Segs), Color: c.Color}
		for _, pc := range c.Pieces {
			cv.Pieces = append(cv.Pieces, PieceView{Path: segPath(c.Segs[pc.Seg0:pc.Seg1]), Color: pc.Color})
			if pc.Index >= 0 {
				cv.Pitches = append(cv.Pitches, PitchSegView{N: fmt.Sprintf("L%d", pc.Index+1), Color: pc.Color, Path: segPath(c.Segs[pc.Seg0:pc.Seg1])})
			}
		}
		v.Common = cv
	}
	for _, pl := range lv.PitchLabels {
		v.Pitches = append(v.Pitches, PitchSegView{N: pl.Text, Grade: pl.Grade, Color: pl.Color, Path: segPath(lv.Segs[pl.Seg0:pl.Seg1]), Pos: PctPoint{pl.Pos.X * 100, pl.Pos.Y * 100}})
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
var siteLabels = map[string]render.Label{
	"access":            {"Accès", "Access"},
	"all":               {"Toutes", "All"},
	"all_sectors":       {"Tous les secteurs", "All sectors"},
	"all_sites":         {"Tous les sites", "All sites"},
	"approach":          {"Approche", "Approach"},
	"belay_legend":      {"Légende", "Legend"},
	"bolts":             {"dég.", "bolts"},
	"breadcrumb":        {"Fil d'Ariane", "Breadcrumb"},
	"by_grade":          {"Cotation", "Grade"},
	"by_name":           {"Nom", "Name"},
	"by_sector":         {"Secteur", "Sector"},
	"choose_pdf":        {"Télécharger un PDF", "Download a PDF"},
	"close":             {"Fermer", "Close"},
	"copied":            {"Copié", "Copied"},
	"copy":              {"Copier les coordonnées", "Copy coordinates"},
	"copy_short":        {"Copier", "Copy"},
	"credits":           {"Crédits", "Credits"},
	"download":          {"Télécharger", "Download"},
	"download_pdf":      {"Télécharger le PDF", "Download the PDF"},
	"download_site_pdf": {"Télécharger le PDF du site", "Download this crag's PDF"},
	"draft":             {"En construction", "Under construction"},
	"explore_sectors":   {"Explorer les secteurs", "Explore the sectors"},
	"explore_sites":     {"Explorer les sites", "Explore the crags"},
	"filter":            {"Filtrer par cotation", "Filter by grade"},
	"filters":           {"Filtres", "Filters"},
	"foot":              {"Pied de la falaise", "Foot of the cliff"},
	"google_maps":       {"Google Maps", "Google Maps"},
	"grade":             {"Cotation", "Grade"},
	"grade_range":       {"Cotation", "Grade"},
	"grades":            {"Cotations", "Grades"},
	"grades_from":       {"du", "from"},
	"grades_to":         {"au", "to"},
	"hide_closed":       {"Masquer projets et voies fermées", "Hide projects and closed routes"},
	"home":              {"Accueil", "Home"},
	"illustrations":     {"Illustrations", "Illustrations"},
	"intro":             {"Présentation", "Introduction"},
	"key_figures":       {"En chiffres", "Key figures"},
	"length":            {"Longueur (m)", "Length (m)"},
	"license":           {"Licence", "License"},
	"made_with":         {"Réalisé avec", "Made with"},
	"map":               {"Voir sur la carte", "Show on map"},
	"maps_app":          {"Application de cartes", "Maps app"},
	"max":               {"maxi", "max"},
	"min":               {"mini", "min"},
	"more_links":        {"Autres liens", "More links"},
	"next":              {"Secteur suivant", "Next sector"},
	"no_result":         {"Aucune voie ne correspond.", "No matching route."},
	"offline_ready":     {"Disponible hors ligne", "Available offline"},
	"offline_wait":      {"Mise en cache pour l'usage hors ligne…", "Caching for offline use…"},
	"only_multi":        {"Grandes voies seulement", "Multi-pitch only"},
	"only_warn":         {"Avec un avertissement", "With a warning"},
	"opener":            {"Ouvreur", "Opener"},
	"openers":           {"Les voies ont été ouvertes par", "Routes opened by"},
	"orient_known":      {"Indiquée pour %d secteur(s) sur %d.", "Given for %d of %d sectors."},
	"orientation":       {"Orientation", "Orientation"},
	"panorama":          {"Vue d'ensemble", "Overview"},
	"parking":           {"Parking", "Parking"},
	"pdf_full":          {"Topo complet", "Full guidebook"},
	"pdf_site":          {"Site seul", "This crag only"},
	"photo":             {"Photo", "Photo"},
	"neighbors":         {"Voies voisines", "Neighbouring routes"},
	"pitches":           {"Longueurs", "Pitches"},
	"prev":              {"Secteur précédent", "Previous sector"},
	"published":         {"Parution", "Published"},
	"read_more":         {"À lire", "Read more"},
	"more_filters":      {"Filtres", "Filters"},
	"reset":             {"Effacer les filtres", "Clear filters"},
	"route":             {"voie", "route"},
	"route_foot":        {"Itinéraire vers le pied de la falaise", "Directions to the foot of the cliff"},
	"route_index":       {"Toutes les voies", "All routes"},
	"route_parking":     {"Itinéraire vers le parking", "Directions to the parking"},
	"route_short":       {"Itinéraire", "Directions"},
	"route_site":        {"Itinéraire vers le site", "Directions to the site"},
	"routes":            {"voies", "routes"},
	"search":            {"Rechercher une voie…", "Search a route…"},
	"search_go":         {"Rechercher", "Search"},
	"search_label":      {"Rechercher par nom, numéro, cotation ou mot-clé", "Search by name, number, grade or keyword"},
	"search_routes":     {"Rechercher une voie", "Search a route"},
	"sector":            {"Secteur", "Sector"},
	"sectors":           {"Secteurs", "Sectors"},
	"sectors_lc":        {"secteurs", "sectors"},
	"sectors_of":        {"Secteurs", "Sectors"},
	"sectors_one":       {"secteur", "sector"},
	"see_in_list":       {"Voir dans la liste", "See in list"},
	"site":              {"Site", "Site"},
	"site_index":        {"Retour au site", "Back to the site"},
	"site_point":        {"Position du site", "Site position"},
	"sites":             {"Sites", "Sites"},
	"sites_lc":          {"sites", "sites"},
	"skip":              {"Aller au contenu", "Skip to content"},
	"sort":              {"Trier", "Sort"},
	"tap_hint":          {"Touchez une voie pour voir ses infos, appui long pour la retrouver dans la liste.", "Tap a route to see its info, long-press to find it in the list."},
	"parts":             {"Sous-secteurs", "Sub-sectors"},
	"view_routes":       {"Toutes les voies", "All routes"},
	"warning":           {"Attention", "Warning"},
	"zoom":              {"Agrandir la photo", "Enlarge the photo"},
	"zoom_in":           {"Zoomer", "Zoom in"},
	"zoom_out":          {"Dézoomer", "Zoom out"},
}

func labels(lang string) map[string]string { return render.Labels(siteLabels, lang) }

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
