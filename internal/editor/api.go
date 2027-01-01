package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"errors"
	"fmt"
	_ "image/jpeg" // décodeurs pour la validation des envois
	_ "image/png"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/theme"
)

// ---- handlers ----

func (s *scope) handleTopo(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	type bandJSON struct {
		Key   string `json:"key"`
		Color string `json:"color"`
		Text  string `json:"text"`
	}
	var bands []bandJSON
	for _, b := range append(t.System.Bands(), "?") {
		bands = append(bands, bandJSON{b, th.BandColor(b), th.BandText(b)})
	}
	type sec struct {
		Site   string `json:"site"`
		Slug   string `json:"slug"`
		File   string `json:"file"`
		Name   string `json:"name"`
		Routes int    `json:"routes"`
		Drawn  int    `json:"drawn"`
		Photos int    `json:"photos"`
		Cover  string `json:"cover"`
		// FirstUntraced : numéro de la première voie sans tracé complet ("" si tout est tracé) ; sert au bouton « Tracer ».
		FirstUntraced string `json:"first_untraced,omitempty"`
		// Warn : un avertissement touche le secteur (site, secteur ou voie).
		Warn bool `json:"warn"`
	}
	type siteEntry struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Implicit bool   `json:"implicit"`
		MTime    string `json:"mtime"` // date de site.yaml (ns) ; "0" pour un site implicite
		Routes   int    `json:"routes"`
		Drawn    int    `json:"drawn"`
		Photos   int    `json:"photos"`
		Sectors  []sec  `json:"sectors"`
		Warn     bool   `json:"warn"`   // un avertissement touche le site
		Draft    bool   `json:"draft"`  // site en construction (publié seulement nommé, grisé)
		Access   bool   `json:"access"` // position, parking ou pied de la falaise renseignés
		// Booklet : le site a un fascicule des voies choisies (pdf.booklet et au moins une voie choisie)
		Booklet bool `json:"booklet,omitempty"`
		// Poster : le site demande une affiche
		Poster bool `json:"poster,omitempty"`
	}
	secs := []sec{}
	sites := []siteEntry{}
	for _, st := range t.Sites {
		se := siteEntry{Slug: st.Slug, Name: st.Name, Implicit: st.Implicit, MTime: siteMTime(st), Sectors: []sec{}, Warn: render.SiteHasWarning(st), Draft: st.Draft,
			Access:  st.Location != nil || st.Parking != nil || st.Foot != nil,
			Booklet: pdf.BookletTopo(t, st.Slug) != nil, Poster: st.Poster != nil}
		for _, x := range st.Sectors {
			e := sec{Site: st.Slug, Slug: x.Slug, File: filepath.Base(x.Path), Name: x.Name, Routes: len(x.Routes), Warn: render.SectorHasWarning(st, x)}
			for _, ph := range x.Photos {
				if ph.Width > 0 { // fichier présent et lisible (une photo d'exemple absente ne compte pas)
					e.Photos++
				}
			}
			for _, rt := range x.Routes {
				if rt.Drawn() {
					e.Drawn++
				} else if e.FirstUntraced == "" {
					e.FirstUntraced = rt.Num
				}
			}
			if len(x.Photos) > 0 {
				e.Cover = s.mediaURL(x.Photos[0].Abs)
			}
			secs = append(secs, e)
			se.Sectors = append(se.Sectors, e)
			se.Routes += e.Routes
			se.Drawn += e.Drawn
			se.Photos += e.Photos
		}
		sites = append(sites, se)
	}
	s.v.mu.RLock()
	berr := s.v.buildErr
	hasPDF := s.v.pdfPath != ""
	s.v.mu.RUnlock()
	topoMTime := t.MTime // date du contenu chargé (jamais relevée après coup)
	writeJSON(w, 200, map[string]any{
		"key": s.v.key, "slug": t.Slug, "standalone": s.standalone, "inLibrary": s.lib, "provisional": s.v.provisional != "",
		"legacy":    len(t.Sites) == 1 && t.Sites[0].Implicit,
		"topoMTime": strconv.FormatInt(topoMTime, 10), "manualOrder": manualOrder(t), "trashDir": model.TrashDir,
		"title": t.Title, "subtitle": t.Subtitle, "grading": t.System.Name(),
		// langues publiées : la principale d'abord (aperçu, imprimerie et page Traductions dans chaque langue)
		"lang": t.Lang, "langs": t.PublishedLangs(),
		// nom d'une voie neuve : dans la langue du topo (c'est une donnée), non dans celle de l'interface
		"newRouteName": i18n.T(t.Lang, "Nouvelle voie"),
		// premiers pas : auteurs encore ceux du squelette, publication réglée
		"authorsDefault": authorsDefault(t), "publishSet": t.Publish != nil && t.Publish.Git != "",
		"fonts": th.Fonts, "text": th.Text, "lines": th.Lines, "bands": bands, "sectors": secs, "sites": sites, "multi": t.MultiSite(), "buildError": scrubPaths(berr),
		// version « 1955 » proposée en plus du style du topo (render.Version1955)
		"version1955": t.Version1955 && !th.Look.Schema && t.HasDrawings(),
		"pdf":         s.opts.PDF, "pdfReady": hasPDF, "typst": !s.opts.Remote && typstAvailable(), "gs": !s.opts.Remote && ghostscriptAvailable(),
		"remote": s.opts.Remote, "siteURL": t.Publish.PagesURL(), "previewPort": s.previewPort, "previewOrigin": s.previewOrigin(),
	})
}

// errAmbiguous : plusieurs sites ont un secteur de ce slug.
type errAmbiguous struct{ slug string }

func (e *errAmbiguous) Error() string {
	return fmt.Sprintf("plusieurs sites ont un secteur « %s » : utilisez /api/site/<site>/sector/%s", e.slug, e.slug)
}

// sectorPath retrouve le site et le fichier du secteur ; il doit rester dans le
// topo. site vide : le secteur de ce slug, s'il est unique dans le topo
// (errAmbiguous sinon).
func (s *scope) sectorPath(t *model.Topo, site, slug string) (*model.Site, *model.Sector, error) {
	var st *model.Site
	var sec *model.Sector
	if site != "" {
		if st = t.Site(site); st == nil {
			return nil, nil, errNotFound
		}
		sec = st.Sector(slug)
	} else {
		switch refs := t.FindSectors(slug); len(refs) {
		case 0:
		case 1:
			st, sec = refs[0].Site, refs[0].Sector
		default:
			return nil, nil, &errAmbiguous{slug}
		}
	}
	if sec == nil {
		return nil, nil, errNotFound
	}
	base := s.siteBase(st)
	rel, err := filepath.Rel(base, sec.Path)
	if err != nil {
		return nil, nil, ErrEscape
	}
	if _, err := SafeJoin(base, filepath.ToSlash(rel)); err != nil {
		return nil, nil, err
	}
	if ext := strings.ToLower(filepath.Ext(sec.Path)); ext != ".yaml" && ext != ".yml" {
		return nil, nil, i18n.Errorf("%s n'est pas un fichier YAML", sec.Path)
	}
	return st, sec, nil
}

// sectorFail écrit la réponse d'un secteur introuvable (404) ou ambigu (409).
func sectorFail(w http.ResponseWriter, err error) {
	var amb *errAmbiguous
	if errors.As(err, &amb) {
		apiError(w, 409, "%v", err)
		return
	}
	apiError(w, 404, "secteur introuvable")
}

// manualOrder indique que l'ordre des secteurs est écrit dans le fichier du site
// (un seul site : `sectors:` ; plusieurs sites : l'un d'eux au moins ou `sites:`).
func manualOrder(t *model.Topo) bool {
	if len(t.SiteOrder) > 0 {
		return true
	}
	for _, st := range t.Sites {
		if len(st.Order) > 0 {
			return true
		}
	}
	return false
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *scope) sectorView(t *model.Topo, th *theme.Theme, site *model.Site, sec *model.Sector) sectorJSON {
	v := sectorJSON{Site: site.Slug, Slug: sec.Slug, File: filepath.Base(sec.Path), Path: s.mustRelRoot(sec.Path), Name: sec.Name, Description: sec.Description,
		Approach: sec.Approach, Orientation: sec.Orientation, PDFLayout: sec.PDFLayout, PDFPhotos: sec.PDFPhotos, PageBreaks: append([]string{}, sec.PageBreaks...), Warning: sec.Warning, SiteWarning: site.Warning,
		Photos: []photoJSON{}, Illustrations: []illJSON{}, Routes: []routeJSON{}, Issues: []string{}, BelayDefault: th.BelayDefault(), BelayTypes: belayChoices()}
	v.Foot, v.SiteParking, v.SiteFoot = locView(sec.Foot), locView(site.Parking), locView(site.Foot)
	v.PitchPieces = th.PitchLabels()
	v.PDFPage = pdfPageJSON{Paper: t.PDF.Paper, Orientation: t.PDF.Orientation}
	for _, f := range fontFamilies(th, s.v.key) {
		if f.Family == th.Fonts.Title {
			v.TitleFont = &f
		}
	}
	if v.PitchPieces && th.Pitches.Halo.Visible() {
		h := th.Pitches.Halo
		v.PitchHalo = &h
	}
	// date du contenu chargé (relevée avant sa lecture, cache compris), jamais un os.Stat
	// fait maintenant : une écriture entre-temps associerait l'ancien contenu à une date neuve.
	v.MTime = sec.MTime
	for _, p := range sec.Photos {
		pj := photoJSON{ID: p.ID, File: p.File, Caption: p.Caption, Credit: p.Credit, NoTitle: p.NoTitle, Part: p.Part, Zoom: p.Zoom, URL: s.mediaURL(p.Abs), W: p.Width, H: p.Height, Overlay: p.Overlay, PDFSide: p.PDFSide, TextScale: p.TextScale.Eff(), LineStyle: lineStyleOf(p.LineStyle), References: []refJSON{}, Annotations: p.Annotations}
		if pj.Annotations == nil {
			pj.Annotations = []model.Annotation{}
		}
		if pj.Schema = p.EffSchema(); pj.Schema == nil {
			pj.Schema = []model.SchemaItem{}
		}
		if f := p.SchemaFrom; f != nil {
			pj.SchemaFrom = &schemaFromJSON{Site: f.Site, Sector: f.Sector, Name: f.Name}
		}
		for _, ref := range p.References {
			pj.References = append(pj.References, refJSON{
				File: ref.File, Label: ref.Label, URL: s.mediaURL(ref.Abs), W: ref.Width, H: ref.Height,
				Opacity: ref.EffOpacity(), Transform: ref.EffTransform(),
			})
		}
		v.Photos = append(v.Photos, pj)
	}
	for _, il := range sec.Illustrations {
		v.Illustrations = append(v.Illustrations, illJSON{File: il.File, Caption: il.Caption, Credit: il.Credit, Place: il.EffPlace(), Route: il.Route, Width: il.EffWidth(), Side: il.EffSide(), URL: s.mediaURL(il.Abs), W: il.Width, H: il.Height})
	}
	uids := t.RouteIDs()
	for i, r := range sec.Routes {
		g := gradeInfo(t, th, r.EffGrade()) // grande voie sans cotation : celle de ses longueurs (couleur, liste)
		warning := r.Warning
		rj := routeJSON{
			Warning: &warning, Warned: render.RouteWarned(r),
			Orig: i, UID: uids[r], Num: r.Num, Name: r.Name, Grade: r.Grade, Description: r.Description,
			Openers: append([]string{}, r.Openers...), Status: r.Status, Length: r.Length, Pitches: []pitchJSON{},
			fadeJSON: g.fadeJSON, Band: g.Band, Color: g.Color, Text: g.Text,
		}
		for j, p := range r.Pitches {
			pg := gradeInfo(t, th, p.Grade)
			rj.Pitches = append(rj.Pitches, pitchJSON{Orig: j, Grade: p.Grade, Length: p.Length, Bolts: p.Bolts, Name: p.Name, Description: p.Description,
				fadeJSON: pg.fadeJSON, Band: pg.Band, Color: pg.Color, Text: pg.Text, Rank: pg.Rank})
		}
		if l := r.Line; l != nil {
			rj.Line = lineToJSON(l)
		}
		lines := []lineJSON{}
		for _, l := range r.Lines {
			if l != nil {
				lines = append(lines, *lineToJSON(l))
			}
		}
		rj.Lines = &lines
		rj.Choice = r.Choice
		if pts := r.FramePoints(sec.Routes); len(pts) >= 2 {
			f := model.AutoFrame(pts)
			rj.AutoFrame = &f
		}
		v.Routes = append(v.Routes, rj)
	}
	v.ChoiceZone = &struct {
		Half    [2]float64 `json:"half"`
		Full    [2]float64 `json:"full"`
		HalfBox [5]float64 `json:"half_box"`
		FullBox [5]float64 `json:"full_box"`
	}{}
	v.ChoiceZone.Half[0], v.ChoiceZone.Half[1], _ = t.ChoiceZone(false)
	v.ChoiceZone.Full[0], v.ChoiceZone.Full[1], _ = t.ChoiceZone(true)
	v.ChoiceZone.HalfBox[0], v.ChoiceZone.HalfBox[1], v.ChoiceZone.HalfBox[2], v.ChoiceZone.HalfBox[3], v.ChoiceZone.HalfBox[4] = t.ChoiceBox(false)
	v.ChoiceZone.FullBox[0], v.ChoiceZone.FullBox[1], v.ChoiceZone.FullBox[2], v.ChoiceZone.FullBox[3], v.ChoiceZone.FullBox[4] = t.ChoiceBox(true)
	v.Abbr, v.Short, v.Borders, v.Neighbors = sec.Abbr, sec.Short(), []borderJSON{}, []neighborJSON{}
	for _, b := range sec.Borders {
		bj := borderJSON{Sector: b.Sector, Route: b.Route}
		if b.Line != nil {
			bj.Line = lineToJSON(b.Line)
		}
		if ns, r := site.BorderRoute(b); r != nil {
			g := gradeInfo(t, th, r.EffGrade())
			bj.Num, bj.Name, bj.Grade, bj.Band, bj.Color, bj.Text, bj.SectorName = ns.Short()+r.Num, r.Name, r.EffGrade(), g.Band, g.Color, g.Text, ns.Name
			bj.fadeJSON = g.fadeJSON
		}
		v.Borders = append(v.Borders, bj)
	}
	for _, ns := range site.Sectors {
		if ns == sec {
			continue
		}
		nj := neighborJSON{Slug: ns.Slug, Name: ns.Name, Short: ns.Short(), Routes: []neighborRouteJSON{}}
		for _, r := range ns.Routes {
			g := gradeInfo(t, th, r.EffGrade())
			nj.Routes = append(nj.Routes, neighborRouteJSON{Num: r.Num, Name: r.Name, Grade: r.EffGrade(), Color: g.Color, Text: g.Text})
		}
		v.Neighbors = append(v.Neighbors, nj)
	}
	base := t.SiteWhere(site, filepath.Base(sec.Path))
	for _, is := range s.v.check(t) {
		if !is.Warning && strings.HasPrefix(is.Where, base) {
			v.Issues = append(v.Issues, is.Place(s.lang)+i18n.Colon(s.lang)+" "+is.Text(s.lang))
		}
	}
	return v
}

func (s *scope) handleSectorGet(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	// ?since=<mtime> : la page vérifie seulement que le secteur n'a pas changé (sondage toutes les 4 s) ;
	// inchangé, rien à construire ni à envoyer (204)
	if since := r.URL.Query().Get("since"); since != "" && since == strconv.FormatInt(sec.MTime, 10) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, 200, s.sectorView(t, th, st, sec))
}

func (s *scope) handleGrade(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	writeJSON(w, 200, gradeInfo(t, th, r.URL.Query().Get("g")))
}

// authorsDefault : auteurs absents, ou encore « Votre nom » (squelette d'un nouveau topo).
func authorsDefault(t *model.Topo) bool { return len(t.CreditedAuthors()) == 0 }

// lineStyleOf : style de photo, vide si absent.
func lineStyleOf(s *model.LineStyle) model.LineStyle {
	if s == nil {
		return model.LineStyle{}
	}
	return *s
}
