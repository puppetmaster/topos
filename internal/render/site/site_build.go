// Construction des pages du site (secteurs, voies, tracés, étiquettes).

package site

import (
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
	// variables CSS du thème
	var css strings.Builder
	css.WriteString(rc.Theme.FontFaceCSS()) // polices ajoutées par le thème du topo
	afc, aerr := b.annotFontCSS()           // polices de la machine nommées par les annotations
	if aerr != nil {
		return nil, aerr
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
	p.ThemeCSS = template.CSS(css.String())
	for _, k := range append(t.System.Bands(), "?") {
		p.Bands = append(p.Bands, BandView{k, rc.Theme.BandColor(k), rc.Theme.BandText(k)})
	}
	p.Multi = t.MultiSite()
	for _, st := range t.DraftSites {
		p.Drafts = append(p.Drafts, st.Name)
	}
	var err error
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
	unknown := p.Labels["unknown"]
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
			if !model.ValidSlug(s.Slug) {
				return nil, fmt.Errorf("identifiant de secteur invalide %q", s.Slug)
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
			for i := range s.Photos {
				ph := &s.Photos[i]
				if !model.ValidID(ph.ID) {
					return nil, fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, ph.ID)
				}
				img, err := b.images(ph.Abs, imgPrefix+"-"+ph.ID)
				if err != nil {
					return nil, err
				}
				img.Alt = fmt.Sprintf("%s — %s", s.Name, p.Labels["photo"])
				if ph.Caption != "" {
					img.Alt = ph.Caption
				}
				pv := &PhotoView{ID: ph.ID, Image: *img, Caption: mdInline(ph.Caption), Credit: ph.Credit, Aspect: ph.Aspect(), VBW: 1000, Overlay: ph.EffOverlay()}
				sc := render.PhotoScales(rc.Theme, ph)
				pv.GradeScale, pv.BadgeScale = sc.Grade, sc.Badge
				pv.VBH = int(1000/ph.Aspect() + 0.5)
				pv.Annots = annotSet(ph.Annotations, ph.Aspect(), t.Lang)
				photoByID[ph.ID] = pv
				sv.Photos = append(sv.Photos, pv)
				if sv.Thumb == nil {
					th, err := b.thumb(ph.Abs, imgPrefix+"-"+ph.ID, img)
					if err != nil {
						return nil, err
					}
					th.Alt = s.Name
					sv.Thumb = th
				}
				lvs := render.Lines(rc, s, ph)
				for _, lv := range lvs {
					lw := lineView(lv, pv)
					lw.Halo = len(lw.Pieces) > 0 && rc.Theme.Pitches.Halo.Visible()
					if lw.Common != nil {
						lw.Common.Halo = len(lw.Common.Pieces) > 0 && rc.Theme.Pitches.Halo.Visible()
					}
					pv.Lines = append(pv.Lines, lw)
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
					return nil, err
				}
				img.Alt = il.Caption
				if img.Alt == "" {
					img.Alt = s.Name
				}
				dark, err := b.cutout(il.Abs, fmt.Sprintf("%s-illus%d", imgPrefix, i))
				if err != nil {
					return nil, err
				}
				sv.Illustrations = append(sv.Illustrations, &IllustrationView{Image: *img, Dark: dark, Caption: mdInline(il.Caption), Credit: il.Credit})
			}
			placeIllustrations(sv.Illustrations, len(s.Routes))
			for _, r := range s.Routes {
				color := rc.Theme.BandColor(r.Parsed.Band)
				g := r.EffGrade()
				if g == "" {
					g = "?"
				}
				op := unknown
				if len(r.Openers) > 0 {
					op = strings.Join(r.Openers, ", ")
				}
				rv := &RouteView{
					ID: routeID(r.Num), Num: r.Num, Name: r.Name, Grade: g, Band: r.Parsed.Band, Color: color,
					TextColor: rc.Theme.BandText(r.Parsed.Band), Desc: mdInline(r.Description), Openers: op, Meta: routeMeta(r),
					Status: r.Status, Sector: sv, HasLine: slices.ContainsFunc(r.AllLines(), func(l *model.Line) bool { return photoByID[l.Photo] != nil }), Rank: r.Parsed.Rank,
					SectorKey: s.Name, SectorLabel: s.Name, Length: r.EffLength(),
				}
				if p.Multi {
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
				sv.Routes = append(sv.Routes, rv)
				p.Routes = append(p.Routes, rv)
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
		Color: lv.Color, TextColor: lv.TextColor, Path: d.String(), Dotted: lv.Dotted, Warned: lv.Warned, WarnSide: lv.WarnSide, WarnOwn: lv.WarnOwn,
		LabelPos: PctPoint{lv.Label.X * 100, lv.Label.Y * 100},
		Grade:    lv.Grade, GradePos: PctPoint{lv.GradePos.X * 100, lv.GradePos.Y * 100},
	}
	if lv.Leader {
		v.Leader = "M" + f(lv.Foot) + " L" + f(lv.Label)
	}
	for _, r := range lv.Relays {
		v.Relays = append(v.Relays, RelayView{r.Pos.X * 100, r.Pos.Y * 100, r.Type})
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

func labels(lang string) map[string]string {
	if lang == "fr" {
		return map[string]string{
			"warning": "Attention", "draft": "En construction", "routes": "voies", "route": "voie", "sectors": "Secteurs", "unknown": "Inconnu", "photo": "Photo",
			"all": "Toutes", "filter": "Filtrer par cotation", "route_index": "Index des voies", "search": "Rechercher une voie…",
			"prev": "Secteur précédent", "next": "Secteur suivant", "home": "Accueil", "map": "Voir sur la carte",
			"credits": "Crédits", "license": "Licence", "openers": "Les voies ont été ouvertes par", "approach": "Approche", "grades": "Cotations", "sectors_one": "secteur",
			"orientation": "Orientation", "orient_known": "Indiquée pour %d secteur(s) sur %d.", "sort": "Trier", "by_name": "Nom", "by_grade": "Cotation", "by_sector": "Secteur",
			"no_result": "Aucune voie ne correspond.", "published": "Parution", "download_pdf": "Télécharger le PDF", "download_site_pdf": "Télécharger le PDF du site", "read_more": "À lire", "zoom": "Agrandir la photo", "zoom_in": "Zoomer", "zoom_out": "Dézoomer", "pdf_full": "Topo complet", "pdf_site": "Site seul", "choose_pdf": "Télécharger un PDF", "close": "Fermer", "download": "Télécharger", "sector": "Secteur", "grade": "Cotation",
			"opener": "Ouvreur", "view_routes": "Toutes les voies", "skip": "Aller au contenu", "intro": "Présentation",
			"panorama": "Vue d'ensemble", "sites": "Sites", "sectors_lc": "secteurs", "site": "Site", "breadcrumb": "Fil d'Ariane", "sectors_of": "Secteurs", "site_index": "Retour au site", "access": "Accès", "belay_legend": "Légende", "illustrations": "Illustrations", "offline_wait": "Mise en cache pour l'usage hors ligne…", "sites_lc": "sites", "grades_from": "du", "grades_to": "au", "explore_sites": "Explorer les sites", "explore_sectors": "Explorer les secteurs", "key_figures": "En chiffres", "offline_ready": "Disponible hors ligne", "made_with": "Réalisé avec",
			"parking": "Parking", "foot": "Pied de la falaise", "site_point": "Position du site",
			"route_parking": "Itinéraire vers le parking", "route_foot": "Itinéraire vers le pied de la falaise", "route_site": "Itinéraire vers le site",
			"google_maps": "Google Maps", "maps_app": "Application de cartes", "copy": "Copier les coordonnées", "copy_short": "Copier", "copied": "Copié", "route_short": "Itinéraire", "more_links": "Autres liens",
			"bolts": "dég.", "pitches": "Longueurs", "filters": "Filtres", "length": "Longueur (m)", "min": "mini", "max": "maxi", "all_sites": "Tous les sites", "all_sectors": "Tous les secteurs",
			"reset": "Effacer les filtres", "search_label": "Rechercher par nom, numéro, cotation ou mot-clé",
			"grade_range": "Cotation", "only_multi": "Grandes voies seulement", "only_warn": "Avec un avertissement", "hide_closed": "Masquer projets et voies fermées",
			"search_routes": "Rechercher une voie", "search_go": "Rechercher",
			"tap_hint": "Touchez une voie pour voir ses infos, appui long pour la retrouver dans la liste.", "see_in_list": "Voir dans la liste",
		}
	}
	return map[string]string{
		"warning": "Warning", "draft": "Under construction", "routes": "routes", "route": "route", "sectors": "Sectors", "unknown": "Unknown", "photo": "Photo",
		"all": "All", "filter": "Filter by grade", "route_index": "Route index", "search": "Search a route…",
		"prev": "Previous sector", "next": "Next sector", "home": "Home", "map": "Show on map",
		"credits": "Credits", "license": "License", "openers": "Routes opened by", "approach": "Approach", "grades": "Grades", "sectors_one": "sector",
		"orientation": "Orientation", "orient_known": "Given for %d of %d sectors.", "sort": "Sort", "by_name": "Name", "by_grade": "Grade", "by_sector": "Sector",
		"no_result": "No matching route.", "published": "Published", "download_pdf": "Download the PDF", "download_site_pdf": "Download this crag's PDF", "read_more": "Read more", "zoom": "Enlarge the photo", "zoom_in": "Zoom in", "zoom_out": "Zoom out", "pdf_full": "Full guidebook", "pdf_site": "This crag only", "choose_pdf": "Download a PDF", "close": "Close", "download": "Download", "sector": "Sector", "grade": "Grade",
		"opener": "Opener", "view_routes": "All routes", "skip": "Skip to content", "intro": "Introduction",
		"panorama": "Overview", "sites": "Sites", "sectors_lc": "sectors", "site": "Site", "breadcrumb": "Breadcrumb", "sectors_of": "Sectors", "site_index": "Back to the site", "access": "Access", "belay_legend": "Legend", "illustrations": "Illustrations", "offline_wait": "Caching for offline use…", "sites_lc": "sites", "grades_from": "from", "grades_to": "to", "explore_sites": "Explore the crags", "explore_sectors": "Explore the sectors", "key_figures": "Key figures", "offline_ready": "Available offline", "made_with": "Made with",
		"parking": "Parking", "foot": "Foot of the cliff", "site_point": "Site position",
		"route_parking": "Directions to the parking", "route_foot": "Directions to the foot of the cliff", "route_site": "Directions to the site",
		"google_maps": "Google Maps", "maps_app": "Maps app", "copy": "Copy coordinates", "copy_short": "Copy", "copied": "Copied", "route_short": "Directions", "more_links": "More links",
		"bolts": "bolts", "pitches": "Pitches", "filters": "Filters", "length": "Length (m)", "min": "min", "max": "max", "all_sites": "All sites", "all_sectors": "All sectors",
		"reset": "Clear filters", "search_label": "Search by name, number, grade or keyword",
		"grade_range": "Grade", "only_multi": "Multi-pitch only", "only_warn": "With a warning", "hide_closed": "Hide projects and closed routes",
		"search_routes": "Search a route", "search_go": "Search",
		"tap_hint": "Tap a route to see its info, long-press to find it in the list.", "see_in_list": "See in list",
	}
}
