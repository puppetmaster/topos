// Construction des données du PDF depuis le modèle.

package pdf

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// BuildData prépare les images et le modèle résolu pour Typst.
func BuildData(rc *render.Context) (*Data, error) {
	t := rc.Topo
	kind, slug, err := ParseScope(rc.PDFScope)
	if err != nil {
		return nil, err
	}
	var chosen *model.Sector // secteur rendu par les périmètres sector et sample
	switch kind {
	case ScopeSector:
		var err error
		if chosen, err = findScopeSector(t, slug); err != nil {
			return nil, err
		}
	case ScopeSample:
		var all []*model.Sector
		for _, s := range t.AllSectors() {
			all = append(all, s)
		}
		if chosen = sampleSector(all); chosen == nil {
			return nil, errors.New("aucun secteur à montrer")
		}
	}
	multi := t.MultiSite()
	front := kind == "" || kind == ScopeFront // couverture, présentation, crédits
	booklet := kind == ScopeChoices           // fascicule des voies choisies : couverture et fiches seules
	root := rc.Out
	if root == nil {
		var err error
		if root, err = safefs.OpenDir(rc.OutDir); err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }() // rien en attente d'écriture
	}
	written := map[string]bool{}
	if rc.Out == nil { // appel direct : pas de Render pour élaguer img/
		if err := safefs.RemoveAll(root, "img"); err != nil {
			return nil, err
		}
	}
	// fichier PDF-prêt : plus grand côté ≤ pdfMaxSide, JPEG pdfQuality. name ne contient
	// que des identifiants validés (slug de secteur, id de photo).
	side, quality := imageSize(rc)
	prepAs := func(src, name string, photo bool) (string, int, int, error) {
		v, err := rc.Cache.Resize(src, pdfWidth(src, side), quality)
		if err != nil {
			return "", 0, 0, err
		}
		if duo := rc.Theme.Look.Duotone; photo && len(duo) == 2 {
			if v, err = rc.Cache.Duotone(v, duo[0], duo[1], quality); err != nil {
				return "", 0, 0, err
			}
		}
		if err := rc.Cache.CopyTo(root, "img/"+name+".jpg", v); err != nil {
			return "", 0, 0, err
		}
		written["img/"+name+".jpg"] = true
		return "img/" + name + ".jpg", v.Width, v.Height, nil
	}
	prep := func(src, name string) (string, int, int, error) { return prepAs(src, name, false) }
	// photo de secteur : en deux tons si le style le demande (theme.Look.Duotone) ; son schéma avec le style « 1955 »,
	// si la falaise est dessinée (render.HasDrawing)
	photo := func(p *model.Photo, name string) (string, int, int, error) {
		if !render.HasDrawing(rc, p) {
			return prepAs(p.Abs, name, true)
		}
		svg, w, h := render.Drawing(rc, p)
		file := "img/" + name + ".svg"
		if err := safefs.WriteFile(root, file, []byte(svg), 0o644); err != nil {
			return "", 0, 0, err
		}
		written[file] = true
		return file, w, h, nil
	}

	haloOn := rc.Theme.Pitches.Halo.Visible()
	d := &Data{
		written: written,
		Scope:   kind,
		Title:   t.Title, Subtitle: t.Subtitle, Lang: t.Lang, License: t.License,
		LicenseURL: model.LicenseURL(t.License), MadeWith: render.MadeWith(), MadeWithURL: render.MadeWithURL, Paper: t.PDF.Paper, Orientation: t.PDF.Orientation,
		Date: formatDate(t.Date, t.Lang), Labels: labels(t.Lang), Fonts: rc.Theme.Fonts, Style: rc.Theme.PDF,
		RouteLayout: rc.Theme.RouteLayout(), ListFont: rc.Theme.Routes.Font, Look: rc.Theme.Look,
		CoverTitle: false, CoverArt: []Panorama{}, Pictos: pictoSVGs(), Authors: []Credit{}, Openers: []string{}, OpenerStats: []OpenerStat{}, Sectors: []Sector{}, Index: []IndexEntry{},
		Colors: map[string]string{
			"text": rc.Theme.Colors.Text, "muted": rc.Theme.Colors.Muted,
			"background": rc.Theme.Colors.Background, "accent": rc.Theme.Colors.Accent, "badge": rc.Theme.Colors.Badge,
		},
	}
	if multi && (kind == "" || kind == ScopeFront) {
		for _, st := range t.DraftSites {
			d.DraftSites = append(d.DraftSites, st.Name)
		}
	}
	if haloOn {
		h := rc.Theme.Pitches.Halo
		d.PitchHalo = &h
	}
	if anyWarning(t) { // rien n'est ajouté à data.json sans avertissement
		d.Colors["warning"] = rc.Theme.WarningColor()
		d.Labels["warning"] = render.WarningLabels(t.Lang)["warning"]
		if !multi {
			d.Warnings = warnItems(render.SiteWarnings(t.Sites[0]), t.Lang)
		}
	}
	if !multi && front { // topo à un seul site : accès sur la page des secteurs
		if d.Access, err = buildAccess(t.Sites[0], t.Lang); err != nil {
			return nil, err
		}
	}
	if multi { // libellés propres aux topos à plusieurs sites (data.json d'un seul site : inchangé)
		for k, v := range multiLabels(t.Lang) {
			d.Labels[k] = v
		}
	}
	keys := append(t.System.Bands(), "?")
	for _, k := range keys {
		d.Bands = append(d.Bands, Band{k, rc.Theme.BandColor(k), rc.Theme.BandText(k)})
	}
	if front {
		if d.CoverDesign, err = coverData(t.CoverAbs, t.CoverDesign, "cover", prep); err != nil {
			return nil, err
		}
		if d.CoverDesign != nil {
			d.Cover = d.CoverDesign.Image
		}
	}
	// panorama du document : celui du topo ; avec un seul site, celui du site s'il
	// en a un (topo hérité : celui de topo.yaml, le même).
	pano := t.Panorama
	if !multi && t.Sites[0].Panorama != nil {
		pano = t.Sites[0].Panorama
	}
	if pano != nil && front {
		f, w, h, err := prep(pano.Abs, "panorama")
		if err != nil {
			return nil, err
		}
		d.Panorama = &Panorama{File: f, Width: w, Height: h, Caption: mdtypst.Inline(pano.Caption)}
		d.Panorama.Annots = annots(pano.Annotations, float64(w)/float64(h))
		d.annotFonts = append(d.annotFonts, render.AnnotFonts(pano.Annotations)...)
	}
	if booklet { // couverture générée : « Voies choisies », le site (ou le topo) en sous-titre
		d.Title, d.Subtitle = choiceLabels(t.Lang)["choices"], t.Title
	}
	if (front && d.CoverDesign == nil) || booklet {
		art, err := coverArt(t, pano, prep)
		if err != nil {
			return nil, err
		}
		if len(art) > 0 {
			d.CoverArt = art
		}
	}
	if front {
		d.Intro = mdtypst.Blocks(t.Intro)
	}
	if !multi && kind == "" {
		if d.Pages, err = sitePages(t.Sites[0], prep); err != nil {
			return nil, err
		}
	}
	for _, a := range t.CreditedAuthors() {
		d.Authors = append(d.Authors, Credit{Role: a.Role, Names: append([]string{}, a.Names...)})
	}
	d.Openers = append(d.Openers, t.OpenerCredits()...)
	for _, o := range t.OpenerStats() {
		st := OpenerStat{Name: o.Name, Routes: o.Routes, Sectors: o.Sectors, Range: o.Easiest, Histogram: []HistBar{}}
		if o.Hardest != o.Easiest {
			st.Range += " – " + o.Hardest
		}
		for _, h := range o.Bands {
			st.Histogram = append(st.Histogram, HistBar{h.Band, rc.Theme.BandColor(h.Band), rc.Theme.BandText(h.Band), h.Count})
		}
		d.OpenerStats = append(d.OpenerStats, st)
	}

	siteRank := map[string]int{}
	for si, st := range t.Sites {
		siteRank[st.Slug] = si
		if kind == ScopePage { // une page libre seule : ni site, ni secteur
			pageSite, pageSlug, _ := strings.Cut(slug, "/")
			if st.Slug != pageSite {
				continue
			}
			for pi := range st.Pages {
				if st.Pages[pi].Slug == pageSlug {
					one := *st
					one.Pages = st.Pages[pi : pi+1]
					if d.Pages, err = sitePages(&one, prep); err != nil {
						return nil, err
					}
				}
			}
			continue
		}
		if kind == "" || booklet {
			var cs []ChoiceSheet
			for _, s := range st.Sectors {
				key, imgPrefix := s.Slug, s.Slug
				if multi {
					key = st.Slug + "-" + s.Slug
					imgPrefix = key
				}
				sh, err := choiceSheets(rc, st, s, key, imgPrefix, photo)
				if err != nil {
					return nil, err
				}
				cs = append(cs, sh...)
			}
			sortChoices(cs)
			d.Choices = append(d.Choices, cs...)
		}
		if booklet {
			continue
		}
		var ds0 *Site
		if multi {
			if ds0, err = d.siteData(st, kind, front, prep); err != nil {
				return nil, err
			}
			d.Sites = append(d.Sites, *ds0)
		}
		for _, s := range st.Sectors {
			if err := d.sectorData(rc, st, s, kind, chosen, photo, prep); err != nil {
				return nil, err
			}
		}
	}
	// l'index est alphabétique ; avec plusieurs sites, site par site
	sort.SliceStable(d.Index, func(i, j int) bool {
		a, b := d.Index[i], d.Index[j]
		if si, sj := siteRank[a.Site], siteRank[b.Site]; si != sj {
			return si < sj
		}
		return model.Slugify(a.Name) < model.Slugify(b.Name)
	})
	for i := range d.Sites {
		for _, ds := range d.Sectors {
			if ds.Site == d.Sites[i].Slug {
				d.Sites[i].Sectors = append(d.Sites[i].Sectors, ds.Key)
			}
		}
	}
	if kind == ScopePage && len(d.Pages) == 0 {
		return nil, errors.New("page vide ou introuvable : rien à montrer")
	}
	if booklet && len(d.Choices) == 0 {
		return nil, errors.New("aucune voie choisie : pas de fascicule")
	}
	if len(d.Choices) > 0 {
		maps.Copy(d.Labels, choiceLabels(t.Lang))
	}
	if front {
		d.Legend = legendItems(render.TopoLegend(rc))
	}
	return d, nil
}

// sectorData : un secteur dans la forme de data.json, ajouté à d.Sectors (et ses voies à d.Index) : présentation,
// avertissements, histogramme ; photos, illustrations et voies sauf pour la table des secteurs seule (front) ou un
// autre secteur que celui choisi (chosen). photo prépare l'image d'une photo, prep celle d'une illustration. Les polices de ses annotations s'ajoutent à d.annotFonts.
func (d *Data) sectorData(rc *render.Context, st *model.Site, s *model.Sector, kind string, chosen *model.Sector, photo photoFunc, prep func(src, name string) (string, int, int, error)) error {
	t := rc.Topo
	multi := t.MultiSite()
	if !model.ValidSlug(s.Slug) {
		return fmt.Errorf("identifiant de secteur invalide %q", s.Slug)
	}
	layout := s.PDFLayout
	if layout == "" {
		layout = "auto"
	}
	ds := Sector{
		Name: s.Name, Slug: s.Slug, Layout: layout, PhotoLayout: cmp.Or(s.PDFPhotos, "auto"), PageBreaks: append([]string{}, s.PageBreaks...), Description: mdtypst.Blocks(s.Description),
		Approach: mdtypst.Inline(s.Approach), Orientation: s.Orientation, NumRoutes: len(s.Routes),
		Histogram: []HistBar{}, Photos: []Photo{}, Illustrations: []Illustration{}, Routes: []Route{},
	}
	ds.Warnings = warnItems(render.SectorWarnings(st, s), t.Lang)
	ds.Warn = render.SectorHasWarning(st, s)
	imgPrefix := s.Slug // nom des images : unique dans le document
	if multi {
		ds.Site, ds.Key = st.Slug, st.Slug+"-"+s.Slug
		imgPrefix = ds.Key
	}
	for _, h := range t.Histogram(s) {
		ds.Histogram = append(ds.Histogram, HistBar{h.Band, rc.Theme.BandColor(h.Band), rc.Theme.BandText(h.Band), h.Count})
	}
	if kind == ScopeFront {
		d.Sectors = append(d.Sectors, ds) // la table des secteurs seule : ni photos ni voies
		return nil
	}
	if chosen != nil && s != chosen {
		return nil
	}
	for i := range s.Photos {
		p := &s.Photos[i]
		if !model.ValidID(p.ID) {
			return fmt.Errorf("%s : identifiant de photo invalide %q", s.Slug, p.ID)
		}
		name := fmt.Sprintf("%s-%s", imgPrefix, p.ID)
		f, w, h, err := photo(p, name)
		if err != nil {
			return err
		}
		dp := pdfPhoto(rc, s, p, f, w, h)
		if p.Part == "" {
			for _, z := range s.PartZones(p.ID) {
				dp.Zones = append(dp.Zones, PhotoZone{z.Part, z.Rect})
			}
		}
		d.annotFonts = append(d.annotFonts, render.AnnotFonts(render.PhotoAnnots(rc, s, p))...)
		ds.Photos = append(ds.Photos, dp)
	}
	for i, il := range s.Illustrations {
		place := il.EffPlace()
		if place == "none" {
			continue // absente du PDF
		}
		f, w, h, err := prep(il.Abs, fmt.Sprintf("%s-illus%d", imgPrefix, i))
		if err != nil {
			return err
		}
		ds.Illustrations = append(ds.Illustrations, Illustration{f, w, h, mdtypst.Inline(il.Caption), il.Credit, place, il.Route, il.EffWidth() / 100, il.EffSide()})
	}
	for _, r := range s.Routes {
		dr := pdfRoute(rc, st, s, r)
		ds.Routes = append(ds.Routes, dr)
		d.Index = append(d.Index, IndexEntry{dr.Name, dr.Num, dr.Grade, dr.Color, dr.Text, ds.Name, s.Slug, ds.Site, ds.Key, render.RouteConcerned(st, s, r), dr.GradeTo})
	}
	ds.Overview, ds.Parts = pdfParts(st, s, t.Lang)
	d.Sectors = append(d.Sectors, ds)
	return nil
}

// siteData : un site d'un topo à plusieurs sites dans la forme de data.json : présentation, avertissements,
// position, accès ; panorama si la présentation est rendue (front) ; pages libres et couverture dans le document
// complet seulement (kind vide). Les polices de ses annotations s'ajoutent à d.annotFonts.
func (d *Data) siteData(st *model.Site, kind string, front bool, prep func(src, name string) (string, int, int, error)) (*Site, error) {
	var err error
	if !model.ValidSlug(st.Slug) {
		return nil, fmt.Errorf("identifiant de site invalide %q", st.Slug)
	}
	ds0 := &Site{
		Name: st.Name, Slug: st.Slug, Description: mdtypst.Blocks(st.Description), Approach: mdtypst.Inline(st.Approach),
		NumRoutes: st.NumRoutes(), Sectors: []string{},
	}
	ds0.Warnings = warnItems(render.SiteWarnings(st), d.Lang)
	ds0.Warn = render.SiteHasWarning(st)
	if loc := st.Location; loc != nil {
		ds0.Position = fmt.Sprintf("%.5f, %.5f", loc.Lat, loc.Lon)
		ds0.MapURL = fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.5f&mlon=%.5f#map=14/%.5f/%.5f", loc.Lat, loc.Lon, loc.Lat, loc.Lon)
	}
	if ds0.Access, err = buildAccess(st, d.Lang); err != nil {
		return nil, err
	}
	if st.Panorama != nil && front {
		f, w, h, err := prep(st.Panorama.Abs, st.Slug+"-panorama")
		if err != nil {
			return nil, err
		}
		ds0.Panorama = &Panorama{File: f, Width: w, Height: h, Caption: mdtypst.Inline(st.Panorama.Caption)}
		ds0.Panorama.Annots = annots(st.Panorama.Annotations, float64(w)/float64(h))
		d.annotFonts = append(d.annotFonts, render.AnnotFonts(st.Panorama.Annotations)...)
	}
	if kind == "" { // document complet seulement (pas les aperçus partiels)
		if ds0.Pages, err = sitePages(st, prep); err != nil {
			return nil, err
		}
		if ds0.Cover, err = coverData(st.CoverAbs, st.CoverDesign, st.Slug+"-cover", prep); err != nil {
			return nil, err
		}
	}
	return ds0, nil
}

// photoFunc prépare l'image d'une photo de secteur, sous le nom donné : fichier relatif au PDF et dimensions.
type photoFunc = func(p *model.Photo, name string) (string, int, int, error)

// pdfPhoto : une photo de secteur dans la forme de data.json : image préparée (f, w × h), annotations et leur
// légende, tailles de texte, tracés des voies, légende des relais.
func pdfPhoto(rc *render.Context, s *model.Sector, p *model.Photo, f string, w, h int) Photo {
	t := rc.Topo
	dp := Photo{pixels: p.Width, label: cmp.Or(p.Part, p.Caption, p.ID), ID: p.ID, File: f, Width: w, Height: h, Caption: mdtypst.Inline(p.Caption), Credit: p.Credit, NoTitle: p.NoTitle, Overlay: s.EffOverlay(p), Side: p.PDFSide, Lines: []Line{}}
	dp.Annots = annots(render.PhotoAnnots(rc, s, p), p.Aspect())
	sc := render.PhotoScales(rc.Theme, p)
	dp.TextScale = TextScale{Grade: sc.Grade, Name: sc.Name, Badge: sc.Badge}
	lvs := render.Lines(rc, s, p)
	if dp.Overlay == model.OverlayLines {
		if len(s.PartZones(p.ID)) == 0 || !render.NumsCrowded(lvs, p.Aspect(), sc.Badge) {
			render.PlaceNums(lvs, p.Aspect(), sc.Badge)
		}
		dp.NumSize = render.NumSize * render.One(sc.Badge)
	}

	if rc.Theme.RouteLayout() == "legend" && dp.Overlay != model.OverlayNone {
		dp.Profile = render.Profile(lvs)
	}
	var nb []string
	for _, lv := range lvs {
		dp.Lines = append(dp.Lines, pdfLine(lv))
		if br := lv.Border; br != nil && dp.Overlay != model.OverlayNone {
			nb = append(nb, mdtypst.Escape(render.BorderText(lv.Route.Num, br)))
		}
	}
	// voies des secteurs voisins tracées sur la photo : rappelées dans la légende, avec leur secteur
	if len(nb) > 0 {
		if dp.Caption != "" {
			dp.Caption += " · "
		}
		dp.Caption += mdtypst.Escape(labels(t.Lang)["neighbors"]+" : ") + strings.Join(nb, " ; ")
	}
	return dp
}

// pdfRoute : une voie dans la forme de data.json : cotation, couleur de son niveau, ouvreurs, photos où elle est
// tracée, avertissement, longueurs.
func pdfRoute(rc *render.Context, st *model.Site, s *model.Sector, r *model.Route) Route {
	t := rc.Topo
	color := rc.Theme.BandColor(r.Parsed.Band)
	g := r.EffGrade()
	if g == "" {
		g = "?"
	}
	op := strings.Join(r.Openers, ", ") // sans ouvreur : rien, comme sur le site et la fiche
	dr := Route{
		Num: r.Num, Name: r.Name, Grade: g,
		Band: r.Parsed.Band, Color: color, Text: rc.Theme.BandText(r.Parsed.Band),
		Desc: mdtypst.Inline(r.Description), Openers: op, Meta: meta(r), Status: r.Status, Photos: []string{}, GradeTo: gradeTo(rc, r.Parsed),
	}
	for _, l := range r.AllLines() {
		if len(l.Points) >= 2 && !slices.Contains(dr.Photos, l.Photo) && slices.ContainsFunc(s.Photos, func(p model.Photo) bool { return p.ID == l.Photo }) {
			dr.Photos = append(dr.Photos, l.Photo)
		}
	}
	dr.Warn = render.RouteWarned(r)
	if w := render.WarningText(r.Warning); w != "" {
		dr.WarnText = mdtypst.Inline(w)
	}
	if r.MultiPitch() {
		for i, p := range r.Pitches {
			pg, _ := t.System.Parse(p.Grade)
			dr.Pitches = append(dr.Pitches, PitchRow{
				N: fmt.Sprintf("L%d", i+1), Grade: p.Grade, Color: rc.Theme.BandColor(pg.Band), Text: rc.Theme.BandText(pg.Band),
				Length: p.Length, Bolts: p.Bolts, Name: p.Name, Desc: mdtypst.Inline(p.Description), GradeTo: gradeTo(rc, pg),
			})
		}
	}
	return dr
}

// pdfLine : un tracé calculé (render.LineView) dans la forme de data.json : segments de Bézier, relais,
// morceaux et étiquettes des longueurs, nom le long du tracé.
func pdfLine(lv render.LineView) Line {
	l := Line{Num: lv.Route.Num, Color: lv.Color, Text: lv.TextColor, Dotted: lv.Dotted, Width: lv.Width, Dash: lv.Dash, Halo: lv.Halo,
		Label: [2]float64{lv.Label.X, lv.Label.Y}, Segs: [][6]float64{}, Relays: []Relay{},
		Grade: lv.Grade, GradePos: [2]float64{lv.GradePos.X, lv.GradePos.Y}}
	l.Start = [2]float64{lv.Segs[0].P0.X, lv.Segs[0].P0.Y}
	if lv.NumPos != (geom.Point{}) {
		l.NumPos = &[2]float64{lv.NumPos.X, lv.NumPos.Y}
	}
	if lv.Leader {
		l.LeaderFrom = &[2]float64{lv.Foot.X, lv.Foot.Y}
	}
	for _, c := range lv.Recalls {
		l.Recalls = append(l.Recalls, [2]float64{c.X, c.Y})
	}
	l.Border = lv.Border != nil
	for _, sg := range lv.Segs {
		l.Segs = append(l.Segs, [6]float64{sg.C1.X, sg.C1.Y, sg.C2.X, sg.C2.Y, sg.P1.X, sg.P1.Y})
	}
	for _, r := range lv.Relays {
		l.Relays = append(l.Relays, Relay{X: r.Pos.X, Y: r.Pos.Y, Type: r.Type})
	}
	for _, st := range lv.Starts {
		p := Piece{Color: render.StartColor(lv), Start: [2]float64{st[0].P0.X, st[0].P0.Y}}
		for _, b := range st {
			p.Segs = append(p.Segs, [6]float64{b.C1.X, b.C1.Y, b.C2.X, b.C2.Y, b.P1.X, b.P1.Y})
		}
		l.Starts = append(l.Starts, p)
	}
	l.Warn, l.WarnSide, l.WarnOwn = lv.Warned, lv.WarnSide, lv.WarnOwn
	l.Closed = lv.Closed
	l.Fade = (*Fade)(lv.Fade)
	l.BadgeEasy, l.BadgeHard = lv.BadgeEasy, lv.BadgeHard
	for _, pc := range lv.PitchPieces {
		sg := lv.Segs[pc.Seg0:pc.Seg1]
		p := Piece{Color: pc.Color, Fade: (*Fade)(pc.Fade), Start: [2]float64{sg[0].P0.X, sg[0].P0.Y}}
		for _, b := range sg {
			p.Segs = append(p.Segs, [6]float64{b.C1.X, b.C1.Y, b.C2.X, b.C2.Y, b.P1.X, b.P1.Y})
		}
		l.Pieces = append(l.Pieces, p)
	}
	if c := lv.Common; c.Mixed(lv.Color) {
		for _, run := range render.Runs(c.Segs) {
			p := Piece{Color: lv.Color, Start: [2]float64{run[0].P0.X, run[0].P0.Y}}
			for _, b := range run {
				p.Segs = append(p.Segs, [6]float64{b.C1.X, b.C1.Y, b.C2.X, b.C2.Y, b.P1.X, b.P1.Y})
			}
			l.Shared = append(l.Shared, p)
		}
	}
	for _, pl := range lv.PitchLabels {
		l.PitchLabels = append(l.PitchLabels, PitchLabel{Text: pl.Text, Grade: pl.Grade, Color: pl.Color, ColorTo: pl.ColorTo, X: pl.Pos.X, Y: pl.Pos.Y})
	}
	if lv.NameText != "" && len(lv.NamePath) >= 2 {
		l.NameText, l.NameFactor = lv.NameText, lv.NameFactor
		l.NameSize = render.NameFontSize * lv.NameScale / lv.NameFactor
		for _, q := range lv.NamePath {
			l.NamePath = append(l.NamePath, [2]float64{q.X, q.Y})
		}
	}
	return l
}

// anyWarning indique qu'un site, un secteur ou une voie du topo porte un avertissement.
func anyWarning(t *model.Topo) bool {
	for _, st := range t.Sites {
		if render.SiteHasWarning(st) {
			return true
		}
	}
	return false
}

func meta(r *model.Route) string {
	var parts []string
	if n := r.EffLength(); n > 0 {
		parts = append(parts, fmt.Sprintf("%d m", n))
	}
	return strings.Join(parts, " · ")
}

// formatDate : « Janvier 2026 » d'une date AAAA-MM ; telle quelle si illisible.
func formatDate(s, lang string) string { return i18n.MonthYear(lang, s, true) }

// multiLabels : libellés des pages d'ouverture de site et de l'index par site.
func multiLabels(lang string) map[string]string {
	return render.Labels(map[string]string{"sites": i18n.K("Sites"), "access": i18n.K("Accès"), "position": i18n.K("Position"), "sector_table": i18n.K("Secteurs du site")}, lang)
}

// pdfLabels : libellés du PDF (data.json, clé labels ; lus par topo.typ).
var pdfLabels = map[string]string{
	"approach":  i18n.K("Approche"),
	"bolts":     i18n.K("dég."),
	"closed":    i18n.K("Fermée"),
	"continued": i18n.K("(suite)"),
	"credits":   i18n.K("Crédits"),
	"draft":     i18n.K("En construction"),
	"index":     i18n.K("Index des voies"),
	"license":   i18n.K("Document sous licence"),
	"made_with": i18n.K("Réalisé avec"),
	"openers":   i18n.K("Les voies ont été ouvertes par"),
	"page":      i18n.K("p."),
	"parts":     i18n.K("Sous-secteurs"),
	"photo":     i18n.K("Photo"),
	"neighbors": i18n.K("Voies voisines"),
	"profile":   i18n.K("Profil de la paroi : chaque voie à son pied, plus haute quand elle est plus dure."),
	"legend":    i18n.K("Légende"),
	"preview":   i18n.K("aperçu"),
	"published": i18n.K("Parution"),
	"routes":    i18n.K("voies"),
	"sectors":   i18n.K("Secteurs"),
	"topo_of":   i18n.K("Topo de"),
}

func labels(lang string) map[string]string {
	l := render.Labels(pdfLabels, lang)
	// noms accordés avec leur nombre (counted, dans topo.typ)
	maps.Copy(l, render.Labels(map[string]string{
		"route_one": i18n.K("voie"), "sector_one": i18n.K("secteur"), "sectors_word": i18n.K("secteurs"),
		"site_one": i18n.K("site"), "sites_word": i18n.K("sites"),
	}, lang))
	l["colon"] = i18n.Colon(lang)
	return l
}

// coverArt choisit les images de la couverture générée : une mosaïque de photos prises
// dans des secteurs différents (la première photo de chacun, quatre au plus, trois au
// moins), sinon un panorama (celui du document, sinon celui du premier site qui en a un),
// sinon les photos disponibles ; rien : aplat de couleur.
func coverArt(t *model.Topo, pano *model.Panorama, prep func(src, name string) (string, int, int, error)) ([]Panorama, error) {
	if pano == nil {
		for _, st := range t.Sites {
			if st.Panorama != nil {
				pano = st.Panorama
				break
			}
		}
	}
	var srcs []string
	for _, st := range t.Sites {
		for _, sec := range st.Sectors {
			if len(sec.Photos) > 0 && len(srcs) < 4 {
				srcs = append(srcs, sec.Photos[0].Abs)
			}
		}
	}
	if len(srcs) < 3 && pano != nil {
		srcs = []string{pano.Abs}
	}
	var out []Panorama
	for i, src := range srcs {
		f, w, h, err := prep(src, "cover-art-"+strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		out = append(out, Panorama{File: f, Width: w, Height: h})
	}
	return out, nil
}

// sitePages prépare les pages libres d'un site : texte Markdown converti en balisage
// Typst, figures redimensionnées comme les autres images du PDF.
func sitePages(st *model.Site, prep func(src, name string) (string, int, int, error)) ([]Page, error) {
	var out []Page
	for pi := range st.Pages {
		pg := &st.Pages[pi]
		if pg.Text == "" {
			continue
		}
		p := Page{Title: pg.Title, Blocks: []PageBlock{}}
		for bi, bl := range pg.Blocks() {
			if bl.Image == "" {
				p.Blocks = append(p.Blocks, PageBlock{Text: mdtypst.Blocks(bl.Text), Parts: mdtypst.Units(bl.Text)})
				continue
			}
			f, w, h, err := prep(bl.Image, fmt.Sprintf("%s-page-%s-%d", st.Slug, pg.Slug, bi))
			if err != nil {
				return nil, err
			}
			p.Blocks = append(p.Blocks, PageBlock{File: f, W: w, H: h, Caption: mdtypst.Inline(bl.Caption), Size: bl.Size, Pos: bl.Pos})
		}
		out = append(out, p)
	}
	return out, nil
}

// CoverPath : miniature de couverture produite à côté du PDF (Renderer.Cover).
func CoverPath(outDir, slug string) string { return filepath.Join(outDir, slug+"-cover.png") }

// pdfParts : vue d'ensemble et sous-secteurs du secteur (nil, nil sans sous-secteur). Chaque
// sous-secteur ne garde que les avertissements de ses voies, restreints à leurs numéros.
func pdfParts(st *model.Site, s *model.Sector, lang string) ([]string, []SectorPart) {
	overview, parts := s.Parts()
	if parts == nil {
		return nil, nil
	}
	pos := map[*model.Route]int{}
	for i, r := range s.Routes {
		pos[r] = i
	}
	ws := render.SectorWarnings(st, s)
	ids := []string{}
	for _, p := range overview {
		ids = append(ids, p.ID)
	}
	out := make([]SectorPart, 0, len(parts))
	for _, pt := range parts {
		sp := SectorPart{Name: pt.Name, Photos: []string{}, Routes: []int{}, Warnings: []WarnItem{}}
		for _, p := range pt.Photos {
			sp.Photos = append(sp.Photos, p.ID)
		}
		nums := map[string]bool{}
		for _, r := range pt.Routes {
			sp.Routes = append(sp.Routes, pos[r])
			nums[r.Num] = true
		}
		var mine []render.WarningItem
		for _, w := range ws {
			if w.Scope != render.ScopeRoute {
				continue
			}
			var keep []string
			for _, n := range w.Nums {
				if nums[n] {
					keep = append(keep, n)
				}
			}
			if len(keep) > 0 {
				w.Nums = keep
				mine = append(mine, w)
			}
		}
		sp.Warnings = append(sp.Warnings, warnItems(mine, lang)...)
		out = append(out, sp)
	}
	return ids, out
}
