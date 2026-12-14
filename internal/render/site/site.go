// Package site génère le site web statique (HTML/CSS/JS sans framework).
package site

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// CSP est la politique de sécurité du site généré (meta http-equiv). Aucun
// script en ligne ; manifest-src et worker-src nomment, plutôt que de les laisser
// retomber sur default-src, le manifeste et le service worker du mode hors ligne. style-src garde 'unsafe-inline' : les gabarits positionnent
// pastilles, relais et cotations par des attributs style="left:…;--c:…" (des
// dizaines par page) ; les convertir en classes générées alourdirait fortement
// le CSS et casserait les thèmes existants. Le risque est faible : une feuille
// de style en ligne ne peut pas exécuter de script (script-src 'self'), les
// couleurs sont validées au chargement du thème (#rrggbb) et le reste est
// numérique ou échappé par html/template.
const CSP = "default-src 'self'; img-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'"

var headRe = regexp.MustCompile(`(?i)<head[^>]*>`)

// withSecurityMeta insère la CSP et la politique de Referer au début du <head>.
func withSecurityMeta(html []byte) []byte {
	loc := headRe.FindIndex(html)
	if loc == nil {
		return html
	}
	meta := `<meta http-equiv="Content-Security-Policy" content="` + CSP + `">` + "\n" +
		`<meta name="referrer" content="no-referrer">`
	out := make([]byte, 0, len(html)+len(meta)+1)
	out = append(out, html[:loc[1]]...)
	out = append(out, '\n')
	out = append(out, meta...)
	return append(out, html[loc[1]:]...)
}

// extensions de fichiers que le thème peut publier dans assets/.
var assetExts = map[string]bool{
	".css": true, ".js": true, ".woff2": true, ".woff": true, ".ttf": true, ".otf": true,
	".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".ico": true,
}

// fontLicense : licence d'une police (web/assets/fonts/OFL*.txt, LICENSE*.txt),
// seul texte publié avec les polices, comme l'exigent l'OFL et la licence Apache.
var fontLicense = regexp.MustCompile(`^web/assets/fonts/(OFL|LICENSE)[A-Za-z0-9._-]*\.txt$`)

// multiOnlyAssets : feuilles du thème que seuls les topos à plusieurs sites utilisent ;
// leur contenu est ajouté à assets/theme.css.
var multiOnlyAssets = map[string]bool{"sites.css": true}

// Largeurs du srcset et qualité JPEG du site.
var (
	webWidths = []int{800, 1600, 2400}
	// cutoutWidths : illustrations détourées (PNG, plus lourd que le JPEG) : affichées sur
	// 22 à 28rem, deux largeurs suffisent (écrans standard et haute densité).
	cutoutWidths = []int{700, 1100}
	webQuality   = 80
)

// Largeur de l'image par défaut (src), de celle que le service worker précharge
// (les autres sont mises en cache à la volée) et des vignettes de cartes.
const (
	defaultWidth  = 1600
	precacheWidth = 800
	thumbWidth    = 480
)

// Renderer est le rendu du site statique.
type Renderer struct {
	// NoOffline : ne publie ni service worker ni manifeste (aperçu de l'éditeur :
	// un cache hors ligne y montrerait des pages périmées).
	NoOffline bool
	// PDF : chemin d'un PDF déjà généré à joindre au site (<slug>.pdf à la racine,
	// lien de téléchargement sur l'accueil) ; vide : aucun. Jamais préchargé hors ligne.
	PDF string
	// SitePDFs : PDF de chaque site seul (slug -> chemin, voir model.Topo.ForSite), joints
	// dans le dossier du site avec un lien sur sa page ; topos à plusieurs sites seulement.
	SitePDFs map[string]string
	// Covers : miniatures de couverture des PDF (clé "" : le topo complet, sinon le slug
	// du site), proposées dans la fenêtre de choix des PDF de l'accueil.
	Covers map[string]string
}

// Name implémente render.Renderer.
func (Renderer) Name() string { return "site" }

// ---- vues passées aux gabarits ----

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
	Cover           *Image
	CoverTitle      bool
	Panorama        *Image
	PanoramaCaption template.HTML
	// PanoramaAnnots, PanoramaSprite : annotations du panorama (nil / vide sans).
	PanoramaAnnots *AnnotSet
	PanoramaSprite template.HTML
	Intro          template.HTML
	Openers        []string
	Authors        []model.Credit
	LicenseURL     string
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
	// Offline : le site publie manifeste et service worker (lecture hors ligne) ;
	// ThemeColor : couleur de la barre du navigateur (manifeste).
	Offline    bool
	ThemeColor string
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
	b := &BannerView{Label: labels["warning"]}
	for _, w := range items {
		b.Items = append(b.Items, WarnView{Scope: w.Scope, Prefix: w.Prefix(lang), Text: mdInline(w.Text)})
	}
	return b
}

// AccessView : points d'accès d'un site (section « Accès » de la page).
type AccessView struct {
	Labels map[string]string
	Points []PointView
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
	OrientIcon    template.HTML
	Description   template.HTML
	NumRoutes     int
	Histogram     []HistView
	Photos        []*PhotoView
	Illustrations []*IllustrationView
	Routes        []*RouteView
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
	ID       string
	Image    Image
	Caption  template.HTML
	Credit   string
	Aspect   float64
	VBW, VBH int // viewBox du SVG
	// Overlay : full | badges | none. Avec badges ou none, les tracés (et relais,
	// cotations) sont émis mais masqués par CSS, révélés au survol d'une voie.
	Overlay string
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo) de la taille des
	// cotations et des pastilles, exposés en variables CSS sur .photo-wrap. Le
	// nom, lui, est dessiné dans le SVG : son corps tient déjà compte du facteur.
	GradeScale, BadgeScale float64
	Lines                  []*LineView
	// Legend : types de relais utilisés sur la photo (hors overlay full : vide,
	// les symboles n'étant pas affichés au repos).
	Legend []LegendItem
	// Annots : annotations libres de la photo (nil sans annotation).
	Annots *AnnotSet
}

// LegendItem : un type de relais de la légende.
type LegendItem struct{ Type, Label string }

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
	case model.OverlayBadges, model.OverlayNone:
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

// LineView : tracé SVG d'une voie.
type LineView struct {
	RouteID, Num, Label, Band, Color, TextColor string
	Path                                        string
	Dotted                                      bool
	Relays                                      []RelayView
	LabelPos                                    PctPoint
	// Leader : trait de rappel (chemin SVG, unités du viewBox) du pied du tracé à la
	// pastille écartée ; vide si la pastille est sur son pied.
	Leader   string
	Grade    string
	GradePos PctPoint
	// Nom écrit le long du tracé : ligne de base (chemin SVG, unités du viewBox),
	// corps du texte (unités du viewBox). NamePath vide : pas de nom.
	NameText, NamePath string
	NameFont           float64
	// Warned : la voie est concernée par un avertissement (le sien, celui du
	// secteur ou du site) ; WarnSide : côté de la pastille du sens interdit (r|l|t|b).
	Warned   bool
	WarnSide string
	// WarnOwn : la voie porte son propre avertissement (liseré rouge du tracé).
	WarnOwn bool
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
	Path    string
	Color   string
	Halo    bool
	Pieces  []PieceView
	Pitches []PitchSegView
}

// PieceView : un morceau coloré du tracé (chemin SVG, couleur de sa cotation).
type PieceView struct{ Path, Color string }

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
}

// PitchRowView : une ligne du tableau des longueurs d'une grande voie.
type PitchRowView struct {
	N, Grade, Color, TextColor, Name string
	Length, Bolts                    int
	Desc                             template.HTML
}

// PctPoint : position en pourcentage de la photo.
type PctPoint struct{ X, Y float64 }

// RouteView : voie.
type RouteView struct {
	ID, Num, Name, Grade, Band, Color, TextColor string
	Desc                                         template.HTML
	Openers, Meta, Status                        string
	Sector                                       *SectorView
	HasLine                                      bool
	Rank                                         int
	// Warn : voie concernée par un avertissement (symbole) ; WarnText : son
	// avertissement propre (HTML du Markdown en ligne).
	Warn     bool
	WarnText template.HTML
	// SectorKey et SectorLabel : le secteur dans l'index des voies ; avec
	// plusieurs sites, précédé du nom du site (recherche et tri par site).
	SectorKey, SectorLabel string
	Length                 int // longueur en mètres (0 : inconnue), filtre de l'index
	// Pitches : tableau des longueurs d'une grande voie (au moins deux), vide sinon.
	Pitches []PitchRowView
	// PitchDetails : une longueur au moins dit autre chose que sa cotation (mètres,
	// dégaines, nom, description) ; sinon pas de tableau, les cotations étant sur la ligne du nom.
	PitchDetails bool
}

// ---- rendu ----

// Render implémente render.Renderer.
func (r Renderer) Render(ctx context.Context, rc *render.Context) error {
	t := rc.Topo
	out := rc.OutDir
	// images calculées en parallèle d'abord ; le rendu les retrouve dans le cache
	if err := render.WarmImages(ctx, rc, webWidths, webQuality); err != nil {
		return err
	}
	if err := render.WarmImages(ctx, rc, []int{thumbWidth}, webQuality); err != nil { // vignettes des cartes
		return err
	}
	// le site est recréé à chaque génération (aucun lien symbolique n'est suivi),
	// sauf images/ : les images inchangées ne sont pas recopiées, les autres sont
	// supprimées une fois le site construit.
	root, err := safefs.ResetDirKeep(out, "images")
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	render.CheckWarningTemplates(rc, "web/sector.html.tmpl")
	if !t.MultiSite() {
		if err := safefs.MkdirAll(root, "secteurs", 0o755); err != nil {
			return err
		}
	}
	b := &builder{rc: rc, root: root, written: map[string]bool{}}
	page, err := b.build()
	if err != nil {
		return err
	}
	if err := safefs.Prune(root, "images", b.written); err != nil {
		return err
	}
	page.Offline = !r.NoOffline
	if r.PDF != "" {
		if page.PDFHref, page.PDFSize, err = publishPDF(root, r.PDF, t.Slug+".pdf"); err != nil {
			return err
		}
	}
	for _, sv := range page.Sites {
		if src := r.SitePDFs[sv.Slug]; src != "" && page.Multi {
			if sv.PDFHref, sv.PDFSize, err = publishPDF(root, src, sv.Slug+"/"+t.Slug+"-"+sv.Slug+".pdf"); err != nil {
				return err
			}
		}
	}
	// fenêtre de choix de l'accueil : le topo complet puis chaque site seul, avec leur couverture
	if page.PDFHref != "" {
		d := &DownloadView{Title: t.Title, Href: page.PDFHref, Size: page.PDFSize, Caption: page.Labels["pdf_full"]}
		if page.Multi {
			d.Caption = fmt.Sprintf("%s · %d %s · %d %s", page.Labels["pdf_full"], len(page.Sites), page.Labels["sites_lc"], page.Stats.Routes, page.Labels["routes"])
		}
		if d.Cover, err = publishCover(root, r.Covers[""], "pdf-couverture"); err != nil {
			return err
		}
		page.Downloads = append(page.Downloads, d)
		for _, sv := range page.Sites {
			if sv.PDFHref == "" {
				continue
			}
			sd := &DownloadView{Title: sv.Name, Href: sv.PDFHref, Size: sv.PDFSize,
				Caption: fmt.Sprintf("%s · %d %s · %d %s", page.Labels["pdf_site"], sv.NumSectors, page.Labels["sectors_lc"], sv.NumRoutes, page.Labels["routes"])}
			if sd.Cover, err = publishCover(root, r.Covers[sv.Slug], "pdf-couverture-"+sv.Slug); err != nil {
				return err
			}
			page.Downloads = append(page.Downloads, sd)
		}
	}
	if err := b.copyAssets(string(page.ThemeCSS), page.Multi); err != nil {
		return err
	}
	tpl, err := loadTemplates(rc.Theme)
	if err != nil {
		return err
	}
	if page.Multi && tpl.Lookup("site") == nil {
		return fmt.Errorf("le thème ne fournit pas le gabarit web/site.html.tmpl, nécessaire pour un topo à plusieurs sites")
	}
	write := func(name string, tplName string, p *Page) error {
		var buf bytes.Buffer
		if err := tpl.ExecuteTemplate(&buf, tplName, p); err != nil {
			return fmt.Errorf("gabarit %s : %w", tplName, err)
		}
		return safefs.WriteFile(root, name, withSecurityMeta(buf.Bytes()), 0o644)
	}
	page.Body = "home"
	if err := write("index.html", "index", page); err != nil {
		return err
	}
	vp := *page
	vp.Body = "routes"
	vp.Title = page.Labels["route_index"] + " — " + t.Title
	if err := write("voies.html", "voies", &vp); err != nil {
		return err
	}
	for _, sv := range page.Sites {
		if page.Multi {
			stp := *page
			stp.Root = "../"
			stp.Body = "site"
			stp.Site = sv
			stp.Title = sv.Name + " — " + t.Title
			if err := write(sv.URL, "site", &stp); err != nil {
				return err
			}
		}
		for _, pv := range sv.Pages {
			if tpl.Lookup("sitepage") == nil {
				rc.Logf("site : le thème ne fournit pas le gabarit « sitepage » (web/site.html.tmpl) : pages du site non publiées")
				break
			}
			pp := *page
			pp.Root = "../"
			pp.Body = "sitepage"
			pp.Site = sv
			pp.SitePage = pv
			pp.Title = pv.Title + " — " + sv.Name + " — " + t.Title
			if !page.Multi {
				pp.Title = pv.Title + " — " + t.Title
			}
			if err := write(pv.URL, "sitepage", &pp); err != nil {
				return err
			}
		}
		for i, s := range sv.Sectors {
			sp := *page
			sp.Root = "../"
			sp.Body = "sector"
			sp.Sector = s
			sp.Site = sv
			sp.Title = s.Name + " — " + t.Title
			if page.Multi {
				sp.Title = s.Name + " — " + sv.Name + " — " + t.Title
			}
			if i > 0 {
				sp.Prev = sv.Sectors[i-1]
			}
			if i < len(sv.Sectors)-1 {
				sp.Next = sv.Sectors[i+1]
			}
			if err := write(s.URL, "sector", &sp); err != nil {
				return err
			}
		}
	}
	if page.Offline {
		if err := b.writeOffline(page); err != nil {
			return err
		}
	}
	if page.Multi {
		rc.Logf("site : %s (%d sites, %d secteurs)", filepath.Join(out, "index.html"), len(page.Sites), len(page.Sectors))
	} else {
		rc.Logf("site : %s (%d secteurs)", filepath.Join(out, "index.html"), len(page.Sectors))
	}
	return nil
}

type builder struct {
	rc   *render.Context
	root *os.Root
	// cached : images (variante précachée, 800 px) que le service worker précharge.
	cached []string
	// published : variante du cache d'images -> fichier déjà publié (dédoublonnage).
	published map[string]string
	// written : fichiers d'images/ de cette génération (les autres sont élagués).
	written map[string]bool
}

func routeID(num string) string {
	n := strings.ReplaceAll(num, "'", "p")
	n = strings.ReplaceAll(n, "’", "p")
	return "voie-" + model.Slugify(n)
}

var md = goldmark.New(goldmark.WithExtensions(extension.Linkify, AlignExtension), linkPolicy())

func mdBlock(s string) template.HTML {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var buf bytes.Buffer
	if err := md.Convert([]byte(s), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(s))
	}
	return template.HTML(buf.String())
}

// mdInline convertit du Markdown en HTML sans le <p> englobant.
func mdInline(s string) template.HTML {
	h := strings.TrimSpace(string(mdBlock(s)))
	h = strings.TrimPrefix(h, "<p>")
	h = strings.TrimSuffix(h, "</p>")
	return template.HTML(h)
}

// publish copie la variante v dans images/ sous <name>-<largeur>.jpg et renvoie
// ce chemin. Une variante déjà publiée (même contenu : deux photos qui partagent
// une source, comme les côtés gauche et droit d'une dalle) n'est copiée qu'une
// fois : les images suivantes pointent vers la première copie.
func (b *builder) publish(name string, v imgproc.Variant) (string, error) {
	key := filepath.Base(v.Path) // nom dans le cache : empreinte de la source, largeur et qualité
	if p, ok := b.published[key]; ok {
		return p, nil
	}
	rel := fmt.Sprintf("images/%s-%d%s", name, v.Width, filepath.Ext(key)) // .jpg, ou .png détouré
	if err := b.rc.Cache.CopyTo(b.root, rel, v); err != nil {
		return "", err
	}
	if b.published == nil {
		b.published = map[string]string{}
	}
	b.published[key] = rel
	b.written[rel] = true
	return rel, nil
}

func (b *builder) images(src, name string) (*Image, error) {
	vs, err := b.rc.Cache.Variants(src, webWidths, webQuality)
	if err != nil {
		return nil, err
	}
	var parts []string
	var def imgproc.Variant
	var defPath, prePath string
	for i, v := range vs {
		rel, err := b.publish(name, v)
		if err != nil {
			return nil, err
		}
		parts = append(parts, fmt.Sprintf("%s %dw", rel, v.Width))
		// image par défaut : la variante 1600 (ou la plus proche) ; précache hors
		// ligne : la variante 800 (ou la plus petite)
		if i == 0 || v.Width <= defaultWidth {
			def, defPath = v, rel
		}
		if i == 0 || v.Width <= precacheWidth {
			prePath = rel
		}
	}
	b.cached = append(b.cached, prePath)
	return &Image{Src: defPath, Srcset: strings.Join(parts, ", "), W: def.Width, H: def.Height}, nil
}

// cutout : variantes détourées (PNG transparent) d'une illustration dessinée sur fond
// blanc, pour le mode sombre ; nil si l'image ne se détoure pas (photo, dessin pleine page).
func (b *builder) cutout(src, name string) (*Image, error) {
	vs, ok, err := b.rc.Cache.Cutout(src, cutoutWidths)
	if err != nil || !ok {
		return nil, err
	}
	var parts []string
	var img Image
	for i, v := range vs {
		rel, err := b.publish(name+"-dark", v)
		if err != nil {
			return nil, err
		}
		parts = append(parts, fmt.Sprintf("%s %dw", rel, v.Width))
		if i == 0 {
			img = Image{Src: rel, W: v.Width, H: v.Height}
			b.cached = append(b.cached, rel) // hors ligne : la plus petite (mode sombre)
		}
	}
	img.Srcset = strings.Join(parts, ", ")
	return &img, nil
}

// sitePage prépare une page libre : texte Markdown et figures (images publiées comme
// les autres, en variantes). Adresse : <site>/page-<nom>.html (topo à un seul site :
// pages/<nom>.html) ; nil pour une page dont le fichier manque (signalé par Check).
func (b *builder) sitePage(st *model.Site, pg *model.SitePage, multi bool) (*PageView, error) {
	if pg.Text == "" && pg.MTime == 0 {
		return nil, nil
	}
	pv := &PageView{Slug: pg.Slug, Title: pg.Title, URL: "pages/" + pg.Slug + ".html"}
	prefix := "page-" + pg.Slug
	if multi {
		pv.URL = st.Slug + "/page-" + pg.Slug + ".html"
		prefix = st.Slug + "-page-" + pg.Slug
	}
	var body strings.Builder
	for i, bl := range pg.Blocks() {
		if bl.Image == "" {
			body.WriteString(string(mdBlock(bl.Text)))
			continue
		}
		img, err := b.images(bl.Image, fmt.Sprintf("%s-%d", prefix, i))
		if err != nil {
			return nil, err
		}
		var parts []string
		for _, s := range strings.Split(img.Srcset, ", ") {
			parts = append(parts, "../"+s) // la page est dans un sous-dossier
		}
		esc := template.HTMLEscapeString
		// taille et position ({moyenne droite}) : classes fig-<taille> fig-<position> (voir style.css) ; une image
		// petite ou moyenne à gauche ou à droite flotte, le texte qui suit l'entoure
		cls, sizes := "page-figure", "(min-width: 900px) 46rem, 100vw"
		if bl.Size != "" {
			cls += " fig-" + bl.Size
			sizes = map[string]string{"small": "(min-width: 900px) 16rem, 33vw", "medium": "(min-width: 900px) 23rem, 50vw", "large": sizes}[bl.Size]
		}
		if bl.Pos != "" {
			cls += " fig-" + bl.Pos
		}
		fmt.Fprintf(&body, `<figure class="%s"><img src="%s" srcset="%s" sizes="%s" width="%d" height="%d" alt="%s" loading="lazy">`,
			cls, esc("../"+img.Src), esc(strings.Join(parts, ", ")), sizes, img.W, img.H, esc(bl.Caption))
		if bl.Caption != "" {
			fmt.Fprintf(&body, "<figcaption>%s</figcaption>", mdInline(bl.Caption))
		}
		body.WriteString("</figure>\n")
	}
	pv.Body = template.HTML(body.String()) //nolint:gosec // HTML produit ici : Markdown filtré (mdBlock) et attributs échappés
	return pv, nil
}

// thumb ajoute au srcset d'une image la variante des vignettes de cartes
// (thumbWidth, sizes ≈ 360 px) ; les largeurs existantes restent toutes.
func (b *builder) thumb(src, name string, img *Image) (*Image, error) {
	vs, err := b.rc.Cache.Variants(src, []int{thumbWidth}, webQuality)
	if err != nil {
		return nil, err
	}
	th := *img
	if len(vs) == 1 && vs[0].Width == thumbWidth { // source plus étroite : sa seule variante est déjà dans le srcset
		rel, err := b.publish(name, vs[0])
		if err != nil {
			return nil, err
		}
		th.Srcset = fmt.Sprintf("%s %dw, %s", rel, vs[0].Width, img.Srcset)
	}
	return &th, nil
}

func (b *builder) build() (*Page, error) {
	rc := b.rc
	t := rc.Topo
	p := &Page{
		Topo: t, Lang: t.Lang, Title: t.Title, Date: t.Date, Authors: t.Authors,
		Labels: labels(t.Lang), CoverTitle: t.ShowCoverTitle(),
		Intro: mdBlock(t.Intro), LicenseURL: licenseURL(t.License),
		Openers: t.OpenerCredits(), ThemeColor: rc.Theme.Colors.Accent,
	}
	if t.Title != "" && t.Subtitle != "" {
		p.Title = t.Title + " — " + t.Subtitle
	}
	// variables CSS du thème
	var css strings.Builder
	css.WriteString(rc.Theme.FontFaceCSS()) // polices ajoutées par le thème du topo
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
			"panorama": "Vue d'ensemble", "sites": "Sites", "sectors_lc": "secteurs", "site": "Site", "breadcrumb": "Fil d'Ariane", "sectors_of": "Secteurs", "site_index": "Retour au site", "access": "Accès", "belay_legend": "Légende", "illustrations": "Illustrations", "offline_wait": "Mise en cache pour l'usage hors ligne…", "sites_lc": "sites", "grades_from": "du", "grades_to": "au", "explore_sites": "Explorer les sites", "explore_sectors": "Explorer les secteurs", "key_figures": "En chiffres", "offline_ready": "Disponible hors ligne",
			"parking": "Parking", "foot": "Pied de la falaise", "site_point": "Position du site",
			"route_parking": "Itinéraire vers le parking", "route_foot": "Itinéraire vers le pied de la falaise", "route_site": "Itinéraire vers le site",
			"google_maps": "Google Maps", "maps_app": "Application de cartes", "copy": "Copier les coordonnées", "copy_short": "Copier", "copied": "Copié", "route_short": "Itinéraire", "more_links": "Autres liens",
			"bolts": "dég.", "pitches": "Longueurs", "filters": "Filtres", "length": "Longueur (m)", "min": "mini", "max": "maxi", "all_sites": "Tous les sites", "all_sectors": "Tous les secteurs",
			"reset": "Effacer les filtres", "search_label": "Rechercher par nom ou numéro",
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
		"panorama": "Overview", "sites": "Sites", "sectors_lc": "sectors", "site": "Site", "breadcrumb": "Breadcrumb", "sectors_of": "Sectors", "site_index": "Back to the site", "access": "Access", "belay_legend": "Legend", "illustrations": "Illustrations", "offline_wait": "Caching for offline use…", "sites_lc": "sites", "grades_from": "from", "grades_to": "to", "explore_sites": "Explore the crags", "explore_sectors": "Explore the sectors", "key_figures": "Key figures", "offline_ready": "Available offline",
		"parking": "Parking", "foot": "Foot of the cliff", "site_point": "Site position",
		"route_parking": "Directions to the parking", "route_foot": "Directions to the foot of the cliff", "route_site": "Directions to the site",
		"google_maps": "Google Maps", "maps_app": "Maps app", "copy": "Copy coordinates", "copy_short": "Copy", "copied": "Copied", "route_short": "Directions", "more_links": "More links",
		"bolts": "bolts", "pitches": "Pitches", "filters": "Filters", "length": "Length (m)", "min": "min", "max": "max", "all_sites": "All sites", "all_sectors": "All sectors",
		"reset": "Clear filters", "search_label": "Search by name or number",
		"tap_hint": "Tap a route to see its info, long-press to find it in the list.", "see_in_list": "See in list",
	}
}

func licenseURL(l string) string { return model.LicenseURL(l) }

// copyAssets publie les ressources du thème (web/assets, fonts) dont
// l'extension est autorisée, plus theme.css (variables du thème).
func (b *builder) copyAssets(css string, multi bool) error {
	th := b.rc.Theme
	// theme.css : variables du thème + feuille des topos à plusieurs sites, en un seul
	// fichier (une requête bloquante de moins). Un gabarit de thème utilisateur qui
	// référence encore assets/sites.css continue de la recevoir à part.
	legacySites := false
	if base, err := th.ReadFile("web/base.html.tmpl"); err == nil {
		legacySites = bytes.Contains(base, []byte("assets/sites.css"))
	}
	if multi {
		for name := range multiOnlyAssets {
			if data, err := th.ReadFile("web/assets/" + name); err == nil && strings.HasSuffix(name, ".css") {
				css += "\n" + string(data)
			}
		}
	}
	if err := safefs.WriteFile(b.root, "assets/theme.css", []byte(minifyCSS(css)), 0o644); err != nil {
		return err
	}
	copyOne := func(f, dst string) error {
		ext := strings.ToLower(path.Ext(f))
		if !assetExts[ext] && !fontLicense.MatchString(f) {
			return nil // extension non autorisée : jamais publiée
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return err
		}
		if ext == ".css" {
			data = []byte(minifyCSS(string(data)))
		}
		return safefs.WriteFile(b.root, dst, data, 0o644)
	}
	for _, f := range th.Files("web/assets") {
		if multiOnlyAssets[path.Base(f)] && (!multi || !legacySites) {
			continue // fusionnée dans theme.css (topos à plusieurs sites seulement)
		}
		if err := copyOne(f, path.Join("assets", strings.TrimPrefix(f, "web/assets/"))); err != nil {
			return err
		}
	}
	// Les polices du thème embarqué (déclarées par style.css) sont publiées en WOFF2
	// sous-ensemble (web/assets/fonts/) : leurs TTF complets restent pour Typst et
	// l'éditeur, jamais dans le site. Les polices ajoutées par un thème utilisateur
	// sont publiées telles quelles (FontFaceCSS les déclare).
	builtin := map[string]bool{}
	for _, ff := range th.FontFaces() {
		if ff.Builtin {
			builtin[ff.File] = true
		}
	}
	for _, f := range th.Files("fonts") {
		if ext := strings.ToLower(path.Ext(f)); ext != ".ttf" && ext != ".woff2" && ext != ".woff" && ext != ".otf" {
			continue
		}
		if builtin[f] {
			continue
		}
		if err := copyOne(f, path.Join("assets", f)); err != nil {
			return err
		}
	}
	return nil
}

// readMoreView : liste des pages libres d'un site (gabarit « readmore »).
type readMoreView struct {
	Root  string
	Pages []*PageView
	Label string
}

func loadTemplates(th *theme.Theme) (*template.Template, error) {
	root := template.New("").Funcs(template.FuncMap{
		"pct":  func(f float64) string { return fmt.Sprintf("%.3f", f) },
		"halo": theme.HaloOn,
		"pano": func(root string, img *Image, caption template.HTML, annots *AnnotSet, sprite template.HTML) panoView {
			return panoView{Root: root, Img: img, Caption: caption, Annots: annots, Sprite: sprite}
		},
		"readmore": func(root string, pages []*PageView, label string) readMoreView {
			return readMoreView{Root: root, Pages: pages, Label: label}
		},
		"join": strings.Join,
		"rel":  func(root, p string) string { return root + p },
		"relset": func(root, set string) string {
			parts := strings.Split(set, ", ")
			for i := range parts {
				parts[i] = root + parts[i]
			}
			return strings.Join(parts, ", ")
		},
	})
	n := 0
	for _, f := range th.Files("web") {
		if !strings.HasSuffix(f, ".tmpl") {
			continue
		}
		data, err := th.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if _, err := root.New(filepath.Base(f)).Parse(string(data)); err != nil {
			return nil, fmt.Errorf("%s : %w", f, err)
		}
		n++
	}
	if n == 0 {
		return nil, fmt.Errorf("aucun gabarit web/*.tmpl dans le thème")
	}
	return root, nil
}

// accessView prépare la section « Accès » d'un site : nil sans parking ni pied de falaise.
func accessView(st *model.Site, labels map[string]string) *AccessView {
	if !render.HasAccess(st) {
		return nil
	}
	av := &AccessView{Labels: labels}
	for _, ap := range render.AccessPoints(st) {
		l := ap.Loc
		av.Points = append(av.Points, PointView{
			Kind: ap.Kind, Title: labels[pointTitleKey(ap.Kind)], RouteLabel: labels["route_"+ap.Kind],
			Coords: render.Coords(l), Geo: template.URL(render.GeoURI(l)),
			Place: render.OSMPlace(l), OSM: render.OSMRoute(l), Google: render.GoogleRoute(l),
		})
	}
	return av
}

func pointTitleKey(kind string) string {
	if kind == "site" {
		return "site_point"
	}
	return kind
}
