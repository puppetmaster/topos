package model

import (
	"errors"
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/imgproc"
)

var (
	idRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,127}$`)
)

// ValidID indique si id est un identifiant de photo acceptable : il sert à
// construire des noms de fichiers et ne doit jamais contenir de séparateur.
func ValidID(id string) bool { return idRe.MatchString(id) }

// ValidSlug indique si s est un identifiant de secteur acceptable (nom de fichier, URL).
func ValidSlug(s string) bool { return slugRe.MatchString(s) }

// ReservedSiteSlug indique qu'un identifiant de site serait confondu avec un
// dossier du site généré (assets, images, secteurs).
func ReservedSiteSlug(s string) bool {
	switch s {
	case "assets", "images", "secteurs":
		return true
	}
	return false
}

// SiteWhere préfixe d'un nom de fichier le site qui le contient, dans les
// messages de Check : seulement s'il y a plusieurs sites (« bouilland/site.yaml »),
// toujours pour un topo de bibliothèque.
func (t *Topo) SiteWhere(st *Site, file string) string {
	if len(t.Sites) > 1 || t.InLibrary() {
		return st.Slug + "/" + file
	}
	return file
}

// Codes stables des problèmes dont l'éditeur adapte le comportement.
const (
	IssueCodeLinePoints = "line.points" // tracé en cours d'édition (moins de 2 points)
	IssueCodeReference  = "reference"   // image de référence (utilisée seulement par l'éditeur)
)

// Issue est un problème détecté par Check. Code catégorise les problèmes que
// l'éditeur traite différemment ; il ne dépend pas du texte de Msg.
type Issue struct {
	Warning bool
	// Info : simple information (site qu'aucun topo n'utilise…) ; implique Warning,
	// donc ne bloque jamais.
	Info  bool
	Code  string
	Where string
	Msg   string // en français (Text : dans une autre langue)
	// Err : le message traduisible (i18n.Errorf) ; nil : Msg est une clé du catalogue.
	Err error

	scope issueScope
}

// issueScope classe les problèmes pour la vérification d'une bibliothèque : ce qui
// relève du topo (topo.yaml), des sites (partagés, vérifiés une seule fois) et des
// cotations (propres au système de chaque topo).
type issueScope uint8

const (
	scopeMeta  issueScope = 1 << iota // topo.yaml, aucun site, papier…
	scopeData                         // sites, secteurs, voies, images
	scopeGrade                        // cotations lues dans le système du topo
	scopeAll   = scopeMeta | scopeData | scopeGrade
)

func (i Issue) String() string { return i.Line(i18n.Default) }

// Text : le message dans lang.
func (i Issue) Text(lang string) string {
	if i.Err != nil {
		return i18n.Localize(i.Err, lang)
	}
	return i18n.T(lang, i.Msg)
}

// Line : la ligne affichée par croquis check, dans lang.
func (i Issue) Line(lang string) string {
	lvl := i18n.T(lang, "erreur")
	switch {
	case i.Info:
		lvl = i18n.T(lang, "information")
	case i.Warning:
		lvl = i18n.T(lang, "avertissement")
	}
	return fmt.Sprintf("%s: %s: %s", lvl, i.Place(lang), i.Text(lang))
}

// routeWhere : marque de l'emplacement d'une voie dans Issue.Where (« secteur.yaml voie "12" »).
const routeWhere = " voie \""

// Place : l'emplacement du problème dans lang (le mot « voie » traduit ; le reste est un nom de fichier).
func (i Issue) Place(lang string) string {
	if !strings.Contains(i.Where, routeWhere) {
		return i.Where
	}
	return strings.Replace(i.Where, routeWhere, " "+i18n.T(lang, "voie")+" \"", 1)
}

// newIssue : un problème au message traduisible.
func newIssue(warning bool, code, where, f string, a ...any) Issue {
	e := i18n.Errorf(f, a...)
	return Issue{Warning: warning, Code: code, Where: where, Msg: e.Error(), Err: e}
}

// Check valide le topo : numéros en double, images manquantes, cotations
// illisibles, points hors [0,1], photo inconnue…
func (t *Topo) Check() []Issue { return t.check(scopeAll) }

// CheckMeta : Check limité à topo.yaml (titre, date, langue, papier…), sans les sites ni
// les secteurs. Pour l'aperçu d'un texte du topo (introduction), que les erreurs des
// secteurs n'empêchent pas.
func (t *Topo) CheckMeta() []Issue { return t.check(scopeMeta) }

// check est Check limité aux problèmes de la catégorie want (voir issueScope).
// checker : les problèmes relevés par check, rangés par portée. sc : portée des messages en cours (métadonnées,
// données, cotations) ; seuls ceux de want sont gardés.
type checker struct {
	want, sc issueScope
	out      []Issue
}

func (c *checker) emit(is Issue) {
	is.scope = c.sc
	if c.sc&c.want != 0 {
		c.out = append(c.out, is)
	}
}

func (c *checker) errfC(code, where, f string, a ...any) {
	c.emit(newIssue(false, code, where, f, a...))
}

func (c *checker) errf(where, f string, a ...any) { c.errfC("", where, f, a...) }

func (c *checker) warnf(where, f string, a ...any) {
	c.emit(newIssue(true, "", where, f, a...))
}

// checkImage vérifie la présence puis le format et les plafonds (le rendu décode l'image : un fichier renommé
// .jpg doit être refusé ici, pas au build).
func (c *checker) checkImage(where, abs string) {
	if _, err := os.Stat(abs); err != nil {
		c.errf(where, "image introuvable : %s", abs)
		return
	}
	if _, _, err := imgproc.ProbeFile(abs); err != nil {
		c.errf(where, "image illisible : %s : %v", abs, err)
	}
}

func (t *Topo) check(want issueScope) []Issue {
	c := &checker{want: want, sc: scopeMeta}
	t.checkTopoMeta(c)
	c.sc = scopeData
	for _, st := range t.Sites {
		t.checkSiteMeta(c, st)
	}
	for _, st := range t.Sites {
		slugs := map[string]string{}
		names := map[string]string{}
		for _, s := range st.Sectors {
			t.checkSector(c, st, s, slugs)
			if k := SectorNameKey(s.Name); k != "" {
				where := t.SiteWhere(st, filepath.Base(s.Path))
				if prev, dup := names[k]; dup {
					c.warnf(where, "même nom de secteur « %s » que %s : les deux se confondent dans le site et dans le livret", s.Name, prev)
				} else {
					names[k] = where
				}
			}
		}
	}
	for _, st := range t.Sites {
		t.checkSiteTranslations(c, st)
	}
	c.sc = scopeMeta
	t.checkTranslations(c)
	t.checkLangs(c)
	return c.out
}

// checkTopoMeta : métadonnées du topo (topo.yaml) : titre, date, langue, publication, styles d'annotation,
// positions, couverture, bannière, panorama, PDF, présence de sites.
func (t *Topo) checkTopoMeta(c *checker) {
	errf, warnf, checkImage := c.errf, c.warnf, c.checkImage
	if t.Title == "" {
		errf("topo.yaml", "title est obligatoire")
	}
	if !ValidDate(t.Date) {
		errf("topo.yaml", "date %q invalide (AAAA-MM ou AAAA-MM-JJ)", t.Date)
	}
	if !ValidLang(t.Lang) {
		errf("topo.yaml", "langue %q inconnue (%s)", t.Lang, strings.Join(Langs, "|"))
	}
	if t.Publish != nil {
		if err := t.Publish.Validate(); err != nil {
			warnf("topo.yaml", "publish : %v (publication impossible)", err)
		}
	}
	if err := ValidateAnnotStyles(t.AnnotStyles); err != nil {
		warnf("topo.yaml", "annot_styles : %v", err)
	}
	for _, g := range []struct {
		key string
		loc *Location
	}{{"location", t.LegacyLocation}, {"parking", t.LegacyParking}, {"foot", t.LegacyFoot}} {
		if g.loc != nil {
			if err := CheckLocation(g.loc.Lat, g.loc.Lon); err != nil {
				errf("topo.yaml", "%s : %v", g.key, err)
			}
		}
	}
	if t.Cover != "" { // sans image : couverture générée, rien à signaler
		checkImage("topo.yaml", t.CoverAbs)
	}
	if err := t.CoverDesign.Validate(); err != nil {
		errf("topo.yaml", "%v", err)
	}
	// couverture composée (format 2) dans un fichier racine encore au format 1 : une version plus ancienne de topo
	// buterait sur la clé ; topo.yaml d'un topo autonome couvre aussi ses sites
	usesCover := !t.CoverDesign.Empty()
	if !t.InLibrary() {
		for _, st := range t.Sites {
			usesCover = usesCover || !st.CoverDesign.Empty()
		}
	}
	if t.URL != "" {
		if err := ValidSiteURL(t.URL); err != nil {
			errf("topo.yaml", "%v", err)
		} else if max(t.Format, 1) < FormatURL {
			warnf("topo.yaml", "url demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatURL)
		}
	}
	if t.Report != "" {
		if _, err := ParseReport(t.Report); err != nil {
			errf("topo.yaml", "%v", err)
		} else if max(t.Format, 1) < FormatReport {
			warnf("topo.yaml", "report demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatReport)
		}
	}
	if t.Weather {
		if max(t.Format, 1) < FormatWeather {
			warnf("topo.yaml", "weather demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatWeather)
		}
		if !slices.ContainsFunc(t.Sites, func(s *Site) bool { return s.WeatherPoint() != nil }) {
			warnf("topo.yaml", "weather : aucun site n'a de position, la météo ne s'affichera nulle part")
		}
	}
	if t.Version1955 {
		if max(t.Format, 1) < FormatVersion1955 {
			warnf("topo.yaml", "version_1955 demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatVersion1955)
		}
		if !t.HasDrawings() {
			warnf("topo.yaml", "version_1955 : aucune falaise n'est dessinée (dans un secteur : « + Ajouter › Dessin de la falaise »), il n'y a pas de version 1955 à proposer")
		}
	}
	if t.PDF.Booklet && max(t.Format, 1) < FormatChoice {
		warnf("topo.yaml", "pdf.booklet demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatChoice)
	}
	if usesCover && max(t.Format, 1) < FormatCoverDesign {
		warnf("topo.yaml", "cover_design demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatCoverDesign)
	}
	// étiquettes de rappel, voies voisines, abréviation (format 3) : même raison
	if !t.InLibrary() {
		need := 1
		for _, st := range t.Sites {
			for _, s := range st.Sectors {
				need = max(need, s.FormatNeeded())
			}
			need = max(need, st.FormatNeeded())
		}
		if t.Panorama != nil {
			need = max(need, AnnotFormat(t.Panorama.Annotations))
		}
		if need > max(t.Format, 1) {
			// une phrase entière par cas : chacune se traduit d'un bloc
			switch {
			case need >= FormatSchema:
				warnf("topo.yaml", "le schéma d'une photo (schema) demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			case need >= FormatAccess:
				warnf("topo.yaml", "le sentier d'approche (trail), le départ d'un secteur (foot) et l'identifiant d'une voie (id) demandent « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			case need >= FormatAnnot:
				warnf("topo.yaml", "les nouveaux traits et pictogrammes des annotations (linkup, trait, dessins du terrain…) demandent « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			case need >= FormatJoin:
				warnf("topo.yaml", "les arrivées communes (join) demandent « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			case need >= FormatChoice:
				warnf("topo.yaml", "les voies choisies (choice) demandent « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			case need >= FormatZoom:
				warnf("topo.yaml", "zoom demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			default:
				warnf("topo.yaml", "labels, borders, abbr et part demandent « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", need)
			}
		}
	}
	if t.Banner != "" {
		checkImage("topo.yaml", t.BannerAbs)
	}
	if t.Panorama != nil {
		checkImage("topo.yaml", t.Panorama.Abs)
		if err := ValidateAnnotations(t.Panorama.Annotations); err != nil {
			errf("topo.yaml", "panorama : %v", err)
		}
	}
	switch t.PDF.Paper {
	case "a4", "a5":
	default:
		errf("topo.yaml", "pdf.paper %q inconnu (a4|a5)", t.PDF.Paper)
	}
	switch t.PDF.Orientation {
	case "landscape", "portrait":
	default:
		errf("topo.yaml", "pdf.orientation %q inconnue (landscape|portrait)", t.PDF.Orientation)
	}
	if len(t.Sites) == 0 {
		errf("topo.yaml", "aucun site (créez sites/<nom>/site.yaml)")
	}
}

// checkSector : un secteur et ses voies (identifiant unique dans le site, photos, mise en page, illustrations,
// sauts de page, voies). slugs : identifiants des secteurs du site déjà vus.
func (t *Topo) checkSector(c *checker, st *Site, s *Sector, slugs map[string]string) {
	errf := c.errf
	where := t.SiteWhere(st, filepath.Base(s.Path))
	if s.Name == "" {
		errf(where, "name est obligatoire")
	}
	if !ValidSlug(s.Slug) {
		errf(where, "identifiant de secteur %q invalide (a-z, 0-9 et « - » ; donnez un name ou renommez le fichier)", s.Slug)
	}
	if prev, dup := slugs[s.Slug]; dup {
		errf(where, "identifiant de secteur %q déjà utilisé par %s", s.Slug, prev)
	}
	slugs[s.Slug] = where
	if err := ValidWarning(s.Warning); err != nil {
		errf(where, "warning : %v", err)
	}
	ids := map[string]bool{}
	aspects := map[string]float64{} // 0 : dimensions de la photo inconnues
	byID := map[string]*Photo{}
	for i := range s.Photos {
		byID[s.Photos[i].ID] = &s.Photos[i]
	}
	for _, p := range s.Photos {
		checkPhoto(c, where, &p, ids, aspects)
		checkZoom(c, where, &p, byID)
	}
	if s.PDFPhotos != "" && !slices.Contains(SectorPhotoLayouts, s.PDFPhotos) {
		errf(where, "pdf_photos %q inconnu (%s)", s.PDFPhotos, strings.Join(SectorPhotoLayouts, ", "))
	}
	if s.PDFLayout != "" && !slices.Contains(SectorLayouts, s.PDFLayout) {
		errf(where, "pdf_layout %q inconnu (%s)", s.PDFLayout, strings.Join(SectorLayouts, ", "))
	}
	checkIllustrations(c, where, s)
	checkPageBreaks(c, where, s)
	nums := map[string]bool{}
	for _, r := range s.Routes {
		rw := where + routeWhere[:len(routeWhere)-1] + strconv.Quote(r.Num) // traduit à l'affichage (Place)
		if r.Num == "" {
			errf(where, "voie %q sans num", r.Name)
		}
		if nums[r.Num] {
			errf(rw, "numéro en double")
		}
		nums[r.Num] = true
		if r.ID != "" && !ValidRouteID(r.ID) {
			c.warnf(rw, "id %q ignoré : une lettre, puis des lettres minuscules et des chiffres (l'éditeur l'écrit tout seul)", r.ID)
		}
		if err := ValidWarning(r.Warning); err != nil {
			errf(rw, "warning : %v", err)
		}
		if r.Name == "" {
			errf(rw, "name est obligatoire")
		}
		if l := foreignDefaultName(t.Lang, r.Name); l != "" {
			c.warnf(rw, "le nom « %s » est celui d'une voie neuve en %s, et le topo est en %s : renommez la voie", r.Name, l, t.Lang)
		}
		t.checkRouteGrades(c, rw, r)
		switch r.Status {
		case "", "project", "closed":
		default:
			errf(rw, "status %q inconnu (project|closed)", r.Status)
		}
		checkRouteLines(c, rw, s, r, ids, aspects)
		if err := r.Choice.Validate(); err != nil {
			errf(rw, "%v", err)
		} else if r.Choice != nil && r.Choice.Frame != nil && (r.Line == nil || len(r.Line.Points) < 2) {
			c.warnf(rw, "choice.frame ignoré : la voie n'a pas de tracé principal (line)")
		}
		if r.Chosen() && r.Line != nil && len(r.Line.Points) >= 2 {
			// une demi-page au zoom trop haut passe d'elle-même en pleine page ; seul un cadre de toute la hauteur reste mal rendu
			if _, frame, _ := ChoiceFrame(s.Routes, r); ChoiceTallFrame(frame) {
				c.warnf(rw, "choice : le cadre du zoom occupe presque toute la hauteur de la photo : le tracé frôlera le bord de la page ; élargissez le cadre")
			}
		}
	}
	checkBorders(c, where, st, s, ids)
}

// checkBorders : abréviation du secteur et voies voisines tracées ici (secteur et voie connus dans le même
// site, photo du secteur, au moins 2 points dans la photo, étiquettes de rappel).
func checkBorders(c *checker, where string, st *Site, s *Sector, ids map[string]bool) {
	if n := utf8.RuneCountInString(strings.TrimSpace(s.Abbr)); n > MaxAbbr {
		c.errf(where, "abbr %q trop longue (%d caractères au plus)", s.Abbr, MaxAbbr)
	}
	seen := map[string]bool{}
	for _, b := range s.Borders {
		bw := fmt.Sprintf("%s voie voisine %s/%s", where, b.Sector, b.Route)
		if b.Sector == s.Slug {
			c.errf(bw, "sector : c'est ce secteur-ci (une voie voisine vient d'un autre secteur)")
			continue
		}
		if ns, r := st.BorderRoute(b); ns == nil {
			c.errf(bw, "sector %q inconnu dans le site", b.Sector)
		} else if r == nil {
			c.errf(bw, "le secteur %q n'a pas de voie %q", ns.Name, b.Route)
		}
		if b.Line == nil {
			c.warnf(bw, "pas de tracé : rien n'est dessiné")
			continue
		}
		l := b.Line
		if key := b.Sector + "/" + b.Route + "@" + l.Photo; seen[key] {
			c.errf(bw, "tracée deux fois sur la même photo")
		} else {
			seen[key] = true
		}
		if l.Photo == "" || !ids[l.Photo] {
			c.errf(bw, "line.photo %q inconnue", l.Photo)
		}
		if len(l.Points) < 2 {
			c.errf(bw, "line.points doit contenir au moins 2 points")
		}
		for i, p := range l.Points {
			if !inPhoto(p) {
				c.errf(bw, "point %d hors [0,1] : %v", i, p)
			}
		}
		if l.From != nil || l.Join != nil || len(l.Belays) > 0 || len(l.PitchPos) > 0 || l.NameOnLine || len(l.Starts) > 0 {
			c.warnf(bw, "line : from, join, starts, belays, pitch_pos et name sont ignorés pour une voie voisine")
		}
		if len(l.Labels) > MaxLabels {
			c.errf(bw, "line.labels : %d étiquettes de rappel, %d au plus", len(l.Labels), MaxLabels)
		}
		for _, f := range l.Labels {
			if !(f > 0 && f < 1) {
				c.errf(bw, "line.labels : %v hors de ]0,1[", f)
			}
		}
	}
}

// checkRouteLines : chaque tracé d'une voie, dans la vue de sa photo (photo connue, points, relais, départ
// commun, nœuds, réglages de l'étiquette). ids : photos du secteur ; aspects : leurs proportions connues.
func checkRouteLines(c *checker, rw string, s *Sector, r *Route, ids map[string]bool, aspects map[string]float64) {
	errf := c.errf
	// chaque tracé, dans la vue de sa photo (départ commun : référence tracée sur la même photo)
	seenPhoto := map[string]bool{}
	for li, l := range r.AllLines() {
		key := "line"
		if li > 0 || r.Line == nil {
			key = "lines[" + l.Photo + "]"
		}
		if seenPhoto[l.Photo] {
			errf(rw, "%s : deux tracés sur la même photo", key)
			continue
		}
		seenPhoto[l.Photo] = true
		if key != "line" && l.Photo == "" {
			errf(rw, "lines : tracé sans photo")
			continue
		}
		checkRouteLine(c, rw, key, s, r, l, ids, aspects)
	}
}

// checkRouteLine : un tracé d'une voie (key : line ou lines[photo]) dans la vue de sa photo : photo connue,
// points, relais, départ commun, longueurs, nœuds, étiquette.
func checkRouteLine(c *checker, rw, key string, s *Sector, r *Route, l *Line, ids map[string]bool, aspects map[string]float64) {
	errfC, errf, warnf := c.errfC, c.errf, c.warnf
	view := RoutesOnPhoto(s.Routes, l.Photo)
	rv := view[slices.Index(s.Routes, r)]
	if l.Photo == "" || !ids[l.Photo] {
		errf(rw, "%s.photo %q inconnue", key, l.Photo)
	}
	if len(l.Points) < 2 {
		errfC(IssueCodeLinePoints, rw, "%s.points doit contenir au moins 2 points", key)
	}
	for i, p := range l.Points {
		if !inPhoto(p) {
			errf(rw, "point %d hors [0,1] : %v", i, p)
		}
	}
	checkBelays(c, rw, l)
	if len(l.Starts) > MaxStarts {
		errf(rw, "%s.starts : %d autres départs, %d au plus", key, len(l.Starts), MaxStarts)
	}
	for i, st := range l.Starts {
		if st.At < 1 || st.At >= len(l.Points) {
			errf(rw, "%s.starts : départ %d, jonction au point %d hors du tracé (1 à %d)", key, i+1, st.At, len(l.Points)-1)
		}
		if len(st.Points) == 0 {
			errf(rw, "%s.starts : départ %d sans point", key, i+1)
		}
		for j, p := range st.Points {
			if !inPhoto(p) {
				errf(rw, "%s.starts : départ %d, point %d hors [0,1] : %v", key, i+1, j, p)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(l.PitchPos)) {
		if p := l.PitchPos[k]; k < 1 || k > len(r.Pitches) {
			warnf(rw, "%s.pitch_pos : la voie n'a pas de longueur L%d (position ignorée)", key, k)
		} else if !inPhoto(p) {
			errf(rw, "%s.pitch_pos : position de L%d hors [0,1] : %v", key, k, p)
		}
	}
	n := len(l.PitchEnds())
	joinErr := false
	if l.Join != nil {
		eff, err := EffectiveLine(view, rv)
		// le départ commun est vérifié avant l'arrivée : sans lui, toute erreur vient de l'arrivée
		joinErr = err != nil && (l.From == nil || errors.Is(err, ErrJoin))
		if ref := s.RouteByNum(l.Join.Route); joinErr && ref != nil && ref != r && ref.LineOn(l.Photo) == nil && len(ref.AllLines()) > 0 {
			errf(rw, "%s.join : la voie %q est sur une autre photo (tracez-la aussi sur celle-ci)", key, ref.Num)
		} else if joinErr {
			msg := strings.TrimPrefix(strings.TrimPrefix(err.Error(), ErrJoin.Error()+" : "), ErrFrom.Error()+" : ")
			errf(rw, "%s.join : %s", key, msg)
		}
		if err == nil && l.From == nil {
			n = len(eff.PitchEnds())
		}
	}
	if l.From != nil && !joinErr {
		eff, err := EffectiveLine(view, rv)
		if ref := s.RouteByNum(l.From.Route); err != nil && ref != nil && ref != r && ref.LineOn(l.Photo) == nil && len(ref.AllLines()) > 0 {
			errf(rw, "%s.from : la voie %q est sur une autre photo (tracez-la aussi sur celle-ci)", key, ref.Num)
		} else if err != nil {
			errf(rw, "%s.from : %s", key, strings.TrimPrefix(err.Error(), ErrFrom.Error()+" : "))
		} else {
			n = len(eff.PitchEnds())
			ref, common, _ := FromRef(view, rv)
			ref = s.RouteByNum(ref.Num)
			for j := 0; j < common && j < len(r.Pitches) && j < len(ref.Pitches); j++ {
				if r.Pitches[j].Grade != ref.Pitches[j].Grade {
					warnf(rw, "longueur L%d commune avec la voie %s : cotée %q ici, %q sur la voie %s", j+1, ref.Num, r.Pitches[j].Grade, ref.Pitches[j].Grade, ref.Num)
				}
			}
		}
	}
	if len(r.Pitches) > 0 && len(r.Pitches) != n {
		warnf(rw, "%d longueur(s) pour %d relais sur le tracé (sommet compris) : une longueur par relais", len(r.Pitches), n)
	}
	for _, ni := range CheckNodes(l.Nodes, len(l.Points), aspects[l.Photo]) {
		if ni.Warning {
			warnf(rw, "%s", ni.Msg)
		} else {
			errf(rw, "%s", ni.Msg)
		}
	}
	if l.Top != "" && !belay.Valid(l.Top) {
		errf(rw, "%s.top %q inconnu (%s)", key, l.Top, strings.Join(belay.IDs(), "|"))
	}
	if l.Label != nil && !inPhoto(*l.Label) {
		errf(rw, "%s.label hors [0,1]", key)
	}
	// grade_pos hors de la photo est ramené dedans au rendu ; une valeur non finie casse les sorties (JSON)
	if g := l.GradePos; g != nil && (!finite(g[0]) || !finite(g[1])) {
		errf(rw, "%s.grade_pos %v : nombre attendu", key, *g)
	}
	if len(l.Labels) > MaxLabels {
		errf(rw, "%s.labels : %d étiquettes de rappel, %d au plus", key, len(l.Labels), MaxLabels)
	}
	for _, f := range l.Labels {
		if !(f > 0 && f < 1) {
			errf(rw, "%s.labels : %v hors de ]0,1[ (fraction de la longueur du tracé)", key, f)
		}
	}
	if l.NameAt != nil && !(*l.NameAt > 0 && *l.NameAt < 1) {
		errf(rw, "%s.name_at %v hors de ]0,1[", key, *l.NameAt)
	}
	if l.NameSize != nil && !ValidTextScale(*l.NameSize) {
		errf(rw, "%s.name_size %v hors de [%v, %v]", key, *l.NameSize, MinTextScale, MaxTextScale)
	}
	if l.Style != nil {
		if err := l.Style.Validate(); err != nil {
			errf(rw, "%s.style : %v", key, err)
		}
	}
	if !ValidNameSide(l.NameSide) {
		errf(rw, "%s.name_side %q inconnu (left|right|on)", key, l.NameSide)
	}
}

// inRange01 indique si v est dans [0,1] ; NaN est refusé (toute comparaison avec NaN est fausse :
// « v < 0 || v > 1 » le laisserait passer).
func inRange01(v float64) bool { return v >= 0 && v <= 1 }

// inPhoto indique si le point p (coordonnées normalisées) est dans la photo, NaN refusé.
func inPhoto(p [2]float64) bool { return inRange01(p[0]) && inRange01(p[1]) }

// checkBelays : relais d'un tracé (sur un point du tracé, sans doublon, type connu).
func checkBelays(c *checker, rw string, l *Line) {
	errf := c.errf
	seenBelay := map[int]bool{}
	for _, b := range l.Belays {
		if b.At < 0 || b.At >= len(l.Points) {
			errf(rw, "relais %d hors des points", b.At)
		}
		if seenBelay[b.At] {
			errf(rw, "relais %d en double", b.At)
		}
		seenBelay[b.At] = true
		if b.Type != "" && !belay.Valid(b.Type) {
			errf(rw, "relais %d : type %q inconnu (%s)", b.At, b.Type, strings.Join(belay.IDs(), "|"))
		}
	}
}

// checkRouteGrades : cotations d'une voie et de ses longueurs, lisibles dans le système du topo (portée
// « cotations » : un site partagé est relu par chaque topo).
func (t *Topo) checkRouteGrades(c *checker, rw string, r *Route) {
	errf := c.errf
	if t.System != nil {
		c.sc = scopeGrade
		if _, ok := t.System.Parse(r.Grade); !ok {
			if t.InLibrary() { // le site est partagé : dire quel topo ne sait pas le lire
				errf(rw, "cotation illisible %q (système %s du topo %q)", r.Grade, t.System.Name(), t.Slug)
			} else {
				errf(rw, "cotation illisible %q (système %s)", r.Grade, t.System.Name())
			}
		}
		for _, p := range r.Pitches {
			if p.Bolts < 0 {
				errf(rw, "dégaines négatives (%d)", p.Bolts)
			}
			if _, ok := t.System.Parse(p.Grade); !ok {
				if t.InLibrary() {
					errf(rw, "cotation de longueur illisible %q (système %s du topo %q)", p.Grade, t.System.Name(), t.Slug)
				} else {
					errf(rw, "cotation de longueur illisible %q", p.Grade)
				}
			}
		}
		c.sc = scopeData
	}
}

// checkPhoto : une photo d'un secteur (id unique, image, réglages, annotations, références). ids : ids déjà vus ;
// aspects : proportions des photos aux dimensions connues, pour les voies.
func checkPhoto(c *checker, where string, p *Photo, ids map[string]bool, aspects map[string]float64) {
	errf, checkImage := c.errf, c.checkImage
	if p.Width > 0 && p.Height > 0 {
		aspects[p.ID] = p.Aspect()
	}
	if p.ID == "" {
		errf(where, "photo %s sans id", p.File)
	} else if !ValidID(p.ID) {
		errf(where, "photo id %q invalide (attendu : a-z, 0-9, « _ » et « - », 64 caractères au plus, commençant par une lettre ou un chiffre)", p.ID)
	}
	if ids[p.ID] {
		errf(where, "photo id %q en double", p.ID)
	}
	ids[p.ID] = true
	checkImage(where, p.Abs)
	if p.PDFSide != "" && !slices.Contains(PhotoSides, p.PDFSide) {
		errf(where, "photo %q : pdf_side %q inconnu (left|right)", p.ID, p.PDFSide)
	}
	if err := ValidPart(p.Part); err != nil {
		errf(where, "photo %q : part : %v", p.ID, err)
	}
	if !ValidOverlay(p.Overlay) {
		errf(where, "photo %q : overlay %q inconnu (full|lines|badges|none)", p.ID, p.Overlay)
	}
	if err := ValidateAnnotations(p.Annotations); err != nil {
		errf(where, "photo %q : %v", p.ID, err)
	}
	if err := ValidateSchema(p.Schema); err != nil {
		errf(where, "photo %q : %v", p.ID, err)
	}
	if ts := p.TextScale; ts != nil {
		for _, f := range []struct {
			k string
			v float64
		}{{"grade", ts.Grade}, {"name", ts.Name}, {"badge", ts.Badge}} {
			if !ValidTextScale(f.v) {
				errf(where, "photo %q : text_scale.%s %v hors de [%v, %v]", p.ID, f.k, f.v, MinTextScale, MaxTextScale)
			}
		}
	}
	if p.LineStyle != nil {
		if err := p.LineStyle.Validate(); err != nil {
			errf(where, "photo %q : line_style : %v", p.ID, err)
		}
	}
	checkPhotoRefs(c, where, p)
}

// checkPhotoRefs : images de référence d'une photo (fichier lisible, opacité, transformation).
func checkPhotoRefs(c *checker, where string, p *Photo) {
	errfC := c.errfC
	for j, ref := range p.References {
		rwh := fmt.Sprintf("%s photo %q référence %d", where, p.ID, j+1)
		if ref.File == "" {
			errfC(IssueCodeReference, rwh, "référence sans file")
		} else if _, err := os.Stat(ref.Abs); err != nil {
			errfC(IssueCodeReference, rwh, "image de référence introuvable : %s", ref.Abs)
		} else if _, _, err := imgproc.ProbeFile(ref.Abs); err != nil {
			errfC(IssueCodeReference, rwh, "image de référence illisible : %s : %v", ref.Abs, err)
		}
		if o := ref.EffOpacity(); !(o >= 0 && o <= 1) {
			errfC(IssueCodeReference, rwh, "référence : opacity %v hors [0,1]", o)
		}
		if ref.Transform != nil {
			if len(ref.Transform) != 4 {
				errfC(IssueCodeReference, rwh, "référence : transform doit contenir 4 nombres [dx, dy, échelle, rotation]")
			} else if sc := ref.Transform[2]; !(sc > 0) {
				errfC(IssueCodeReference, rwh, "référence : échelle de transform %v doit être > 0", sc)
			}
		}
	}
}

// checkPageBreaks : sauts de page d'un secteur (voies existantes, sans doublon).
func checkPageBreaks(c *checker, where string, s *Sector) {
	warnf := c.warnf
	seenBreak := map[string]bool{}
	for _, n := range s.PageBreaks {
		if seenBreak[n] {
			warnf(where, "page_breaks : voie %q en double", n)
		}
		seenBreak[n] = true
		if !slices.ContainsFunc(s.Routes, func(r *Route) bool { return r.Num == n }) {
			warnf(where, "page_breaks : voie %q : aucune voie de ce numéro (saut ignoré)", n)
		}
	}
}

// checkIllustrations : illustrations d'un secteur (image, place, taille, voie de rattachement, clés anciennes).
func checkIllustrations(c *checker, where string, s *Sector) {
	errf, warnf, checkImage := c.errf, c.warnf, c.checkImage
	for i, il := range s.Illustrations {
		checkImage(where, il.Abs)
		if il.Place != "" && !slices.Contains(IllustrationPlaces, il.Place) && !slices.Contains(illustrationLegacyPlaces, il.Place) {
			errf(where, "illustration %d : place %q inconnu (%s)", i+1, il.Place, strings.Join(IllustrationPlaces, ", "))
		}
		if il.Size != "" && il.Size != "s" && il.Size != "m" && il.Size != "l" {
			errf(where, "illustration %d : size %q inconnu (s, m ou l)", i+1, il.Size)
		}
		if il.Route != "" && !slices.ContainsFunc(s.Routes, func(r *Route) bool { return r.Num == il.Route }) {
			warnf(where, "illustration %d : route %q : aucune voie de ce numéro (placée à la suite de la liste)", i+1, il.Route)
		}
		if il.Side != "" && !slices.Contains(IllustrationSides, il.Side) {
			errf(where, "illustration %d : side %q inconnu (%s)", i+1, il.Side, strings.Join(IllustrationSides, ", "))
		}
		if il.WidthPct != 0 && !(il.WidthPct >= IllustrationWidthMin && il.WidthPct <= IllustrationWidthMax) {
			errf(where, "illustration %d : width %v hors de %v à %v", i+1, il.WidthPct, IllustrationWidthMin, IllustrationWidthMax)
		}
		if il.Legacy() {
			w := fmt.Sprint(il.EffWidth())
			if il.EffWidth() == IllustrationWidthColumn {
				w = "absent (largeur d'une colonne)"
			}
			warnf(where, "illustration %d : clés anciennes (size, scale, offset ou place %s) : lues comme width %s et place %s ; l'éditeur les convertit à l'enregistrement",
				i+1, strings.Join(illustrationLegacyPlaces, " | "), w, il.EffPlace())
		}
	}
}

// checkSiteMeta : métadonnées d'un site (site.yaml) : nom, identifiant, avertissement, positions, images, pages
// libres, présence de secteurs.
func (t *Topo) checkSiteMeta(c *checker, st *Site) {
	errf, checkImage := c.errf, c.checkImage
	if st.Implicit {
		// métadonnées déjà contrôlées sous topo.yaml (location, panorama)
		if len(st.Sectors) == 0 {
			errf("topo.yaml", "aucun secteur")
		}
		return
	}
	sw := t.SiteWhere(st, SiteFile)
	if st.Name == "" {
		errf(sw, "name est obligatoire")
	}
	if !ValidSlug(st.Slug) {
		errf(sw, "identifiant de site %q invalide (nom de dossier : a-z, 0-9 et « - »)", st.Slug)
	} else if ReservedSiteSlug(st.Slug) {
		errf(sw, "identifiant de site %q réservé (il serait confondu avec un dossier du site généré)", st.Slug)
	}
	if err := ValidWarning(st.Warning); err != nil {
		errf(sw, "warning : %v", err)
	}
	for _, g := range []struct {
		key string
		loc *Location
	}{{"location", st.Location}, {"parking", st.Parking}, {"foot", st.Foot}} {
		if g.loc == nil {
			continue
		}
		if err := CheckLocation(g.loc.Lat, g.loc.Lon); err != nil {
			errf(sw, "%s : %v", g.key, err)
		}
	}
	if err := st.Trail.Validate(); err != nil {
		errf(sw, "%v", err)
	}
	if st.Panorama != nil {
		if st.Panorama.Image == "" {
			errf(sw, "panorama sans image")
		} else {
			checkImage(sw, st.Panorama.Abs)
		}
		if err := ValidateAnnotations(st.Panorama.Annotations); err != nil && !st.Implicit {
			errf(sw, "panorama : %v", err)
		}
	}
	if p := st.Poster; p != nil {
		if err := p.Validate(); err != nil {
			errf(sw, "%v", err)
		}
		if p.Abs != "" {
			checkImage(sw, p.Abs)
		}
	}
	if st.Thumb != "" {
		checkImage(sw, st.ThumbAbs)
	}
	if st.Cover != "" {
		checkImage(sw, st.CoverAbs)
	}
	if err := st.CoverDesign.Validate(); err != nil {
		errf(sw, "%v", err)
	}
	for _, pg := range st.Pages {
		if _, err := os.Stat(pg.Abs); err != nil {
			errf(sw, "page %q : fichier introuvable : %s", pg.Title, pg.File)
			continue
		}
		for _, ref := range pageImageRefs(pg.Text) { // ordre du texte : messages stables
			abs := pg.Images[ref]
			if _, err := os.Stat(abs); err != nil {
				errf(sw, "page %q : image introuvable : %s", pg.Title, ref)
				continue
			}
			checkImage(sw, abs)
		}
	}
	if len(st.Sectors) == 0 {
		errf(sw, "aucun secteur")
	}
}

// foreignDefaultName : la langue (autre que lang) dont name est le nom d'une voie neuve, ou "".
func foreignDefaultName(lang, name string) string {
	if name == i18n.T(lang, "Nouvelle voie") {
		return ""
	}
	for _, l := range append([]string{i18n.Default}, Langs...) {
		if l != lang && name == i18n.T(l, "Nouvelle voie") {
			return l
		}
	}
	return ""
}
