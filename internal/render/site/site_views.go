// Vues passées aux gabarits du site.

package site

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"html/template"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Page est le contexte commun à tous les gabarits.
type Page struct {
	Topo            *model.Topo
	Lang            string
	Title           string // <title>
	Root            string // préfixe relatif vers la racine du site ("" ou "../")
	ThemeCSS        template.CSS
	Labels          map[string]string
	Sectors         []*SectorView
	Bands           []BandView
	GradeSteps      []GradeStep // index des voies : fourchette de cotation
	Cover           *Image
	CoverTitle      bool
	Panorama        *Image
	PanoramaCaption template.HTML
	// Legend, LegendSprite : légende unique du site (render.TopoLegend, page legende.html,
	// vide : pas de page) et les symboles qu'elle utilise.
	Legend       []render.AnnotLegendItem
	LegendSprite template.HTML
	// PanoramaAnnots, PanoramaSprite : annotations du panorama (nil / vide sans).
	PanoramaAnnots *AnnotSet
	PanoramaSprite template.HTML
	Intro          template.HTML
	Openers        []string
	Authors        []model.Credit
	LicenseURL     string
	MadeWith       string // outil et version (« croquis v1.2.3 ») pour le pied de page
	MadeWithURL    string // adresse de la mention (render.MadeWithURL)
	MapURL         string
	Date           string
	Sector         *SectorView // page de secteur
	SitePage       *PageView   // page libre d'un site
	Pages          []*PageView // topo à un seul site : ses pages libres (accueil)
	Prev, Next     *SectorView
	// Multi : plusieurs sites (accueil en cartes de sites, <site>/index.html,
	// <site>/<secteur>.html). Avec un seul site, rien de tout cela n'existe : le
	// site généré est celui d'avant les sites (secteurs/<secteur>.html).
	Multi bool
	Sites []*SiteView
	// Drafts : noms des sites en construction (Topo.DraftSites) : cartes et menu grisés, sans lien ni page.
	Drafts []string
	Site   *SiteView    // page de site, et site du secteur d'une page de secteur
	Routes []*RouteView // page voies.html
	Body   string       // classe du <body>
	// Dir : dossier de la langue de la page ("" : langue principale, à la racine ; "en/" : une autre langue).
	// Root reste relatif à ce dossier : les images et les fichiers communs remontent d'un dossier de plus.
	Dir string
	// Alternates : la même page dans chaque langue du site, la langue principale d'abord (sélecteur de langue,
	// liens hreflang) ; nil pour un site dans une seule langue.
	Alternates []LangLink
	// ReportHref : lien « Signaler une erreur » du pied de page (model.Topo.Report) ; vide sans destination.
	ReportHref string
	// Weather : météo du jour (model.Topo.Weather) ; nil sans.
	Weather *WeatherView
	// Share : aperçu de la page quand on partage son lien (balises Open Graph).
	Share ShareView
	// langs : les langues du site (model.Topo.PublishedLangs), nil pour une seule.
	langs []string
	// Offline : le site publie manifeste et service worker (lecture hors ligne) ;
	// ThemeColor : couleur de la barre du navigateur (manifeste).
	Offline    bool
	ThemeColor string
	// RouteLayout : disposition de la liste des voies (theme.RouteLayouts) ; Badge : forme des pastilles
	// sur la photo (theme.BadgeShapes). Posés sur <body> (data-layout, data-badge) pour la feuille de style.
	RouteLayout, Badge string
	// Stats : chiffres clés de l'accueil ; HeroArt : images de l'en-tête sans
	// image de couverture (panorama, sinon jusqu'à 4 vignettes de sites ou secteurs).
	Stats   HomeStats
	HeroArt []*Image
	// Banner : bannière choisie (topo.yaml : banner), prioritaire pour l'en-tête.
	Banner *Image
	// PDFHref, PDFSize : PDF joint au site (lien de l'accueil) et sa taille lisible.
	PDFHref, PDFSize string
	// Downloads : PDF au choix (topo complet et chaque site seul) ; fenêtre de l'accueil
	// quand il y en a plusieurs.
	Downloads []*DownloadView
	// Access : parking, pied de la falaise et position du site d'un topo à un seul
	// site (avec plusieurs sites, chaque site a le sien) ; nil sans parking ni pied.
	Access *AccessView
	// HomeBanner : avertissement du site d'un topo à un seul site, en haut de
	// l'accueil (avec plusieurs sites il est sur la page du site). Nil sans avertissement.
	HomeBanner *BannerView
}

// BannerView : bandeau d'interdiction (div role="note") d'une page ; nil sans avertissement.
type BannerView struct {
	Label string // mot affiché avec le symbole, nom accessible du bandeau
	Colon string // deux-points de la langue (i18n.Colon)
	Items []WarnView
}

// WarnView : une ligne du bandeau. Prefix (« Voies 11, 12 », texte brut) est vide
// pour un site ou un secteur ; Text est du HTML issu du Markdown en ligne (échappé).
type WarnView struct {
	Scope, Prefix string
	Text          template.HTML
}

// banner construit le bandeau de ces avertissements (nil si vide).
func banner(items []render.WarningItem, lang string, labels map[string]string) *BannerView {
	if len(items) == 0 {
		return nil
	}
	b := &BannerView{Label: labels["warning"], Colon: i18n.Colon(lang)}
	for _, w := range items {
		b.Items = append(b.Items, WarnView{Scope: w.Scope, Prefix: w.Prefix(lang), Text: mdInline(w.Text)})
	}
	return b
}

// AccessView : points d'accès d'un site (section « Accès » de la page).
type AccessView struct {
	Labels map[string]string
	Points []PointView
	// Trail : longueur du sentier (« 850 m »), vide sans sentier ; GPX : fichier d'accès, relatif à la page.
	Trail, GPX string
	// Folded : section repliée au départ (page d'un secteur : la photo passe avant).
	Folded bool
}

// PointView : un point (parking, pied de la falaise, position du site) et ses liens.
type PointView struct {
	Kind, Title, RouteLabel, Coords string
	// Geo : URI geo: (template.URL : html/template refuse ce schéma sinon).
	Geo                template.URL
	Place, OSM, Google string
}

// BandView décrit une bande de cotation (filtres, légende).
type BandView struct{ Key, Color, Text string }

// Image est une image responsive.
type Image struct {
	Src    string // image par défaut
	Srcset string
	W, H   int // dimensions de l'image par défaut
	Alt    string
}

// SiteView est un site d'escalade prêt à afficher (topos à plusieurs sites).
type SiteView struct {
	Slug, Name, Approach string
	Description          template.HTML
	MapURL               string
	Panorama             *Image
	PanoramaCaption      template.HTML
	PanoramaAnnots       *AnnotSet
	PanoramaSprite       template.HTML
	Sectors              []*SectorView
	// Banner : avertissement du site (page du site) ; Warn : un avertissement touche
	// le site (le sien, un secteur ou une voie : sens interdit sur sa carte).
	Banner *BannerView
	Warn   bool
	// Draft : site en construction montré quand même (aperçu de l'éditeur) : mention sur sa carte.
	Draft      bool
	Access     *AccessView
	NumSectors int
	NumRoutes  int
	Histogram  []HistView
	Thumb      *Image
	// GradeRange : cotations extrêmes du site (« 4 – 8 »), vide sans voie cotée.
	GradeRange string
	URL        string // <site>/index.html, relatif à la racine du site
	// Pages : pages libres du site (lien depuis sa page ; topo à un site : depuis l'accueil).
	Pages []*PageView
	// PDFHref, PDFSize : PDF du site seul (lien de sa page), relatif à la racine du site.
	PDFHref, PDFSize string
	// BookletHref, BookletSize : fascicule des voies choisies du site (bouton de sa page), relatif à la
	// racine du site ; vides sans fascicule.
	BookletHref, BookletSize string
	// PosterHref, PosterSize : affiche du site (bouton de sa page), relative à la racine ; vides sans affiche.
	PosterHref, PosterSize string
	// Hero : photo de l'en-tête de la page du site : sa vignette, sinon sa couverture,
	// la première photo de ses secteurs ou son panorama ; nil : aplat.
	Hero *Image
	// Orientations : orientations de ses secteurs, dans l'ordre de première apparition ; Compass :
	// leur rose des vents (nil si aucune n'est reconnue : la liste seule).
	Orientations []OrientView
	Compass      *CompassView
}

// PageView : page libre d'un site (histoire, anecdotes…), voir model.SitePage.
type PageView struct {
	Slug, Title string
	URL         string        // relatif à la racine du site
	Body        template.HTML // texte et figures (chemins relatifs à la page)
}

// SectorView est un secteur prêt à afficher.
type SectorView struct {
	Site                              *SiteView
	Slug, Name, Approach, Orientation string
	// OrientIcon : petite rose de l'orientation (vide si elle n'est pas reconnue).
	OrientIcon template.HTML
	// Access : départ du secteur (nil sans `foot:`).
	Access        *AccessView
	Description   template.HTML
	NumRoutes     int
	Histogram     []HistView
	Photos        []*PhotoView
	Illustrations []*IllustrationView
	Routes        []*RouteView
	// Overview, Parts : sous-secteurs (model.Sector.Parts) ; Parts vide = secteur d'un seul tenant.
	// Overview : photos de la vue d'ensemble ; les photos de chaque sous-secteur sont dans Parts.
	Overview []*PhotoView
	Parts    []*PartView
	// Banner : avertissements du secteur (site, secteur, voies regroupées) ; Warn :
	// un avertissement touche le secteur (sens interdit sur sa carte).
	Banner *BannerView
	Warn   bool
	Thumb  *Image
	// GradeRange : cotations extrêmes du secteur (« 4 – 8 »), vide sans voie cotée.
	GradeRange string
	// BelaySprite : <symbol> des types de relais utilisés dans le secteur
	// (internal/belay), posés par <use href="#bel-…">.
	BelaySprite template.HTML
	// AnnotSprite : symboles des pictogrammes et motif des zones des photos.
	AnnotSprite template.HTML
	URL         string // relatif à la racine du site
}

// PartView : un sous-secteur de la page de secteur : nom, ancre, photos et voies. Range : premier
// et dernier numéro de ses voies (« 12–31 »).
type PartView struct {
	Name, Anchor, Range string
	Photos              []*PhotoView
	Routes              []PartRoute
}

// PartRoute : une voie d'un sous-secteur ; Dup : déjà listée dans un sous-secteur précédent
// (voie tracée dans deux zones), sa fiche n'y porte pas d'id.
type PartRoute struct {
	*RouteView
	Dup bool
}

// HistView : part d'une bande dans le secteur.
type HistView struct {
	Band, Color string
	Count       int
	Pct         float64
	// Rel : part de la bande la plus fournie (100 = la plus haute colonne), pour les
	// colonnes de la fiche des cotations de la page de site.
	Rel float64
}

// OrientView : orientation des secteurs d'un site (« Ouest », 2 secteurs).
type OrientView struct {
	Name    string
	Sectors int
}

// PhotoView : photo + tracés.
type PhotoView struct {
	// Fades : dégradés des tracés à cheval sur deux niveaux (LineView.Fade).
	Fades []FadeView
	ID    string
	Image Image
	// Neighbors : voies des secteurs voisins tracées sur la photo (lien vers leur fiche).
	Neighbors []NeighborView
	Caption   template.HTML
	Credit    string
	Aspect    float64
	VBW, VBH  int // viewBox du SVG
	// Overlay : full | lines | badges | none. Hors full, ce qui n'est pas montré (tracés,
	// relais, cotations, pastilles) est émis mais masqué par CSS, révélé au survol d'une voie.
	Overlay string
	// NumSize : overlay lines, corps des numéros écrits seuls, en % de la largeur de la photo (cqw).
	NumSize float64
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo) de la taille des
	// cotations et des pastilles, exposés en variables CSS sur .photo-wrap. Le
	// nom, lui, est dessiné dans le SVG : son corps tient déjà compte du facteur.
	GradeScale, BadgeScale float64
	// Profile : profil de la paroi sous la photo (disposition legend), voir render.Profile.
	Profile []render.ProfileBar
	Lines   []*LineView
	// HasLegend : la photo montre des symboles (tracés, annotations) : lien vers la page
	// Légende, la seule du site (Page.Legend).
	HasLegend bool
	// Annots : annotations libres de la photo (nil sans annotation).
	Annots *AnnotSet
	// Drawing : la même falaise dans le style « 1955 », proposée en plus (voir version1955.go) ; nil sans.
	Drawing *PhotoView
	Drawn   bool // vue dessinée proposée en plus de la photo (celle de Drawing)
	// Zones : sous-secteurs zoomés sur cette photo de la vue d'ensemble (nil ailleurs).
	Zones []ZoneView
}

// ZoneView : la place d'un sous-secteur sur la vue d'ensemble, lien vers sa section. X, Y, W, H :
// son cadre en % de la photo ; Range : ses premiers et derniers numéros de voie ; Edges : classes
// « e-t e-b e-l e-r » des côtés posés sur le bord de la photo (sans trait).
type ZoneView struct {
	Name, Anchor, Range, Edges string
	X, Y, W, H                 float64
}

// CX : le milieu du cadre, en % de la photo (place de l'étiquette).
func (z ZoneView) CX() float64 { return z.X + z.W/2 }

// RelayView : un relais (position en % de la photo) et son type.
type RelayView struct {
	X, Y float64
	Type string
}

// Scale écrit un facteur de taille pour une variable CSS (3 chiffres significatifs).
func (p *PhotoView) Scale(v float64) string { return strconv.FormatFloat(v, 'g', 3, 64) }

// OverlayClass est la classe CSS de .photo-wrap pour cet overlay (vide si full).
func (p *PhotoView) OverlayClass() string {
	switch p.Overlay {
	case model.OverlayLines, model.OverlayBadges, model.OverlayNone:
		return " overlay-" + p.Overlay
	}
	return ""
}

// HasReveal indique si le secteur a au moins un tracé à mettre en évidence.
func (s *SectorView) HasReveal() bool {
	for _, p := range s.Photos {
		if len(p.Lines) > 0 {
			return true
		}
	}
	return false
}

// IllustrationView : image décorative d'un secteur, avec légende et crédit.
type IllustrationView struct {
	Image Image
	// Dark : la même, détourée (fond transparent), servie en mode sombre ; nil pour une
	// photo ou un dessin sans fond blanc.
	Dark    *Image
	Caption template.HTML
	Credit  string
	// Place dans la grille des voies (habillage) : colonne (1 ou 2), première rangée et
	// nombre de rangées sur deux colonnes ; MRow : rangée sur une colonne (téléphone).
	Col, Row, Rows, MRow int
}

// NeighborView : une voie d'un secteur voisin tracée sur la photo : texte (« P12 L'arête, 6a — Pilier ») et lien.
type NeighborView struct{ Text, Href string }

// LineView : tracé SVG d'une voie.
type LineView struct {
	RouteID, Num, Label, Band, Color, TextColor string
	Path                                        string
	// StartPath : autres départs de la voie (un sous-chemin chacun, vide sans) ; StartColor : leur couleur.
	StartPath, StartColor string
	// Fade : couleur du trait d'une voie à cheval sur deux niveaux (« stroke:url(#…) », voir PhotoView.Fades) ; vide sinon.
	Fade   template.CSS
	Dotted bool
	// LineWidth, Dash, LineHalo : style du tracé (render.EffLineStyle).
	LineWidth float64
	Dash      string
	LineHalo  string
	Relays    []RelayView
	LabelPos  PctPoint
	// Recalls : étiquettes de rappel posées sur le tracé (même pastille que LabelPos).
	Recalls []PctPoint
	// Border : voie d'un secteur voisin (tirets) ; Href : sa fiche, sur la page de ce secteur.
	Border bool
	Href   string
	// BadgeEasy, BadgeHard : liseré de la pastille en dégradé (grande voie à plusieurs
	// tranches de couleur) ; vides sinon.
	BadgeEasy, BadgeHard string
	// Leader : trait de rappel (chemin SVG, unités du viewBox) du pied du tracé à la
	// pastille écartée ; vide si la pastille est sur son pied.
	Leader   string
	Grade    string
	GradePos PctPoint
	// Grade2 : cotation à cheval sur deux niveaux, chaque moitié à sa couleur (nil sinon).
	Grade2 *Grade2View
	// HasNum, NumPos : overlay lines, numéro écrit seul (liseré blanc) et son centre.
	HasNum bool
	NumPos PctPoint
	// Nom écrit le long du tracé : ligne de base (chemin SVG, unités du viewBox),
	// corps du texte (unités du viewBox). NamePath vide : pas de nom.
	NameText, NamePath string
	NameFont           float64
	// Warned : la voie porte son propre avertissement (celui du secteur
	// ou du site a son bandeau) ; WarnSide : côté de la pastille du sens interdit (r|l|t|b).
	Warned   bool
	WarnSide string
	// WarnOwn : la voie porte son propre avertissement (liseré rouge du tracé).
	WarnOwn bool
	// Closed : voie fermée : tracé gris en tirets, pastille barrée d'une croix.
	Closed bool
	// Pitches : morceaux d'une grande voie (étiquette « L1 » et tracé du morceau).
	Pitches []PitchSegView
	// Pieces : tracé d'une grande voie découpé aux relais, chaque morceau à la
	// couleur de sa cotation (vide : voie simple). Halo : la voie porte le halo.
	Pieces []PieceView
	Halo   bool
	// Common : partie commune d'une voie qui part du relais d'une autre (nil
	// sinon). Dessinée une seule fois, par la référence ; cette copie, invisible au
	// repos, ne sert qu'à la mettre en évidence quand on survole la voie.
	Common *CommonView
}

// CommonView : le chemin de la référence jusqu'au relais de départ (Path, ou
// Pieces colorés par longueur), et un surlignage par longueur commune (Pitches :
// N « L1 », liés à la voie dérivée par data-pr pour le survol de sa ligne du nom).
type CommonView struct {
	Path  string
	Color string
	Fade  template.CSS
	// Shared : couleur de la voie quand la partie commune est d'une autre couleur
	// (render.CommonPart.Mixed) : elle y est repassée en tirets alternés ; vide sinon.
	Shared  string
	Halo    bool
	Pieces  []PieceView
	Pitches []PitchSegView
}

// PieceView : un morceau coloré du tracé (chemin SVG, couleur de sa cotation).
type PieceView struct {
	Path, Color string
	Fade        template.CSS // voir LineView.Fade
}

// FadeView : dégradé d'un tracé à cheval sur deux niveaux (render.Fade), en unités du viewBox.
type FadeView struct {
	ID, From, To   string
	X1, Y1, X2, Y2 float64
}

// PitchSegView : un morceau de tracé entre deux relais et son étiquette « L1 6a ».
// N : « L1 » ; Path : son chemin SVG (unités du viewBox) ; Pos : centre de
// l'étiquette (% de la photo).
type PitchSegView struct {
	N    string
	Path string
	Pos  PctPoint
	// Grade : cotation de la longueur (vide : aucune) ; Color : sa couleur (celle
	// de la voie sans cotation).
	Grade, Color string
	Grade2       *Grade2View // voir LineView.Grade2
}

// Grade2View : « 8c+/ » (Head, couleur de la voie ou de la longueur) et « 9a » (Tail, à la couleur Color).
type Grade2View struct{ Head, Tail, Color string }

func grade2(g, color string) *Grade2View {
	if color == "" || !strings.Contains(g, "/") {
		return nil
	}
	head, tail := render.SplitGrade(g)
	return &Grade2View{head, tail, color}
}

// HalvesView : cotation à cheval sur deux niveaux : « 8c+/ » (Lo) et « 9a » (Hi), avec la couleur du second niveau, où
// finit le dégradé, et celle du texte de Hi ; nil pour une cotation d'une seule couleur.
type HalvesView struct{ Lo, Hi, Color, TextColor string }

func halves(th *theme.Theme, g grade.Grade) *HalvesView {
	if g.BandTo == "" {
		return nil
	}
	lo, hi := render.SplitGrade(g.Raw)
	return &HalvesView{lo, hi, th.BandColor(g.BandTo), th.BandText(g.BandTo)}
}

// PitchRowView : une ligne du tableau des longueurs d'une grande voie.
type PitchRowView struct {
	N, Grade, Color, TextColor, Name string
	Halves                           *HalvesView
	Length, Bolts                    int
	Desc                             template.HTML
}

// PctPoint : position en pourcentage de la photo.
type PctPoint struct{ X, Y float64 }

// RouteView : voie.
type RouteView struct {
	// UID : identifiant caché de la voie (model.Topo.RouteIDs), clé du carnet personnel
	UID                                          string
	ID, Num, Name, Grade, Band, Color, TextColor string
	Halves                                       *HalvesView
	Desc                                         template.HTML
	Openers, Meta, Status                        string
	Sector                                       *SectorView
	HasLine                                      bool
	Rank                                         int
	// Warn : la voie porte son propre avertissement (symbole dans la liste du secteur) ;
	// WarnText : ce texte (HTML du Markdown en ligne). Concerned : la voie est concernée
	// par un avertissement, le sien, celui du secteur ou du site (symbole de l'index des voies).
	Warn      bool
	WarnText  template.HTML
	Concerned bool
	// SectorKey et SectorLabel : le secteur dans l'index des voies ; avec
	// plusieurs sites, précédé du nom du site (recherche et tri par site).
	SectorKey, SectorLabel string
	Length                 int // longueur en mètres (0 : inconnue), filtre de l'index
	// Text : texte brut cherché par l'index des voies (description, avertissement, longueurs).
	Text string
	// Pitches : tableau des longueurs d'une grande voie (au moins deux), vide sinon.
	Pitches []PitchRowView
	// PitchDetails : une longueur au moins dit autre chose que sa cotation (mètres,
	// dégaines, nom, description) ; sinon pas de tableau, les cotations étant sur la ligne du nom.
	PitchDetails bool
	// Draws : voie choisie, 1 à 3 dégaines (0 sinon) ; DrawsLabel : nom de la note ; Choice : ses textes
	// (pourquoi, pas clé, conseils), vides s'il n'y en a pas.
	Draws      int
	DrawsLabel string
	Choice     []ChoiceTextView
	// ReportHref : lien « Signaler » de la voie, message déjà rempli ; vide sans destination.
	ReportHref string
}

// ChoiceTextView : un texte de la fiche d'une voie choisie (titre, HTML du Markdown).
type ChoiceTextView struct {
	Title string
	Text  template.HTML
}

// DrawSlots : les trois dégaines de la note (vrai : comptée), pour le gabarit.
func (r *RouteView) DrawSlots() []bool {
	out := make([]bool, model.MaxDraws)
	for i := range out {
		out[i] = i < r.Draws
	}
	return out
}

// StyleClass : classes du groupe du tracé pour son style (tirets, sans liseré).
func (l *LineView) StyleClass() string {
	c := ""
	if l.Dash == model.DashDashed {
		c += " dashed"
	}
	if l.LineHalo == model.HaloNone {
		c += " nohalo"
	}
	return c
}

// LineWidthFactor : facteur d'épaisseur à poser en variable CSS (--lwf), vide pour 1.
func (l *LineView) LineWidthFactor() string {
	if l.LineWidth == 0 || l.LineWidth == 1 {
		return ""
	}
	return strconv.FormatFloat(l.LineWidth, 'f', 2, 64)
}

// HaloColor : couleur imposée du liseré (#rrggbb), vide si automatique ou absent.
func (l *LineView) HaloColor() string {
	if strings.HasPrefix(l.LineHalo, "#") {
		return l.LineHalo
	}
	return ""
}

// LangLink : la page courante dans une langue du site.
type LangLink struct {
	Lang    string // code (« en »)
	Name    string // nom de la langue dans cette langue (« English »)
	Href    string // adresse relative à la page courante
	Current bool   // langue de la page courante
}

// alternates : la page name (relative au dossier de sa langue) dans chaque langue du site.
func alternates(p *Page, name string) []LangLink {
	if len(p.langs) < 2 {
		return nil
	}
	up := strings.Repeat("../", strings.Count(p.Dir+name, "/")) // jusqu'à la racine du site
	out := make([]LangLink, len(p.langs))
	for i, l := range p.langs {
		href := up + name
		if i > 0 {
			href = up + l + "/" + name
		}
		out[i] = LangLink{Lang: l, Name: langName(l), Href: href, Current: l == p.Lang}
	}
	return out
}

// langName : le nom d'une langue dans cette langue (« Français », « English ») ; son code en capitales si
// croquis n'a pas de catalogue pour elle.
func langName(l string) string {
	if !i18n.Supported(l) {
		return strings.ToUpper(l)
	}
	n := []rune(i18n.T(l, "français"))
	return strings.ToUpper(string(n[:1])) + string(n[1:])
}
