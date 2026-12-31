// Package model définit les types d'un topo, leur chargement depuis le disque
// (YAML + Markdown + images) et leur validation.
//
// Les structures portent des tags yaml.v3 : un éditeur peut charger un secteur
// (LoadSector), modifier Route.Line puis le réécrire.
package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"iter"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/grade"
)

// Topo est le topo complet : topo.yaml, ses sites et leurs secteurs. Un topo
// contient un ou plusieurs sites d'escalade (Sites, jamais vide pour un topo
// valide) ; un site contient des secteurs, un secteur des voies.
type Topo struct {
	// Format : version du format des fichiers (voir FormatVersion) ; 0 (absent) = 1.
	Format   int    `yaml:"format,omitempty"`
	Title    string `yaml:"title"`
	Subtitle string `yaml:"subtitle,omitempty"`
	Date     string `yaml:"date,omitempty"`
	Lang     string `yaml:"lang,omitempty"`
	// Langs : langues dans lesquelles le topo est publié en plus de Lang (format 5, voir translate.go).
	Langs []string `yaml:"langs,omitempty"`
	// mainLang : langue principale d'une copie traduite (voir Localized), vide sinon.
	mainLang string
	Grading  string `yaml:"grading,omitempty"`
	Theme    string `yaml:"theme,omitempty"`
	Cover    string `yaml:"cover,omitempty"`
	// CoverTitle : superposer titre et auteurs sur la couverture (défaut : oui).
	// À désactiver si l\'image de couverture contient déjà son titre.
	CoverTitle *bool `yaml:"cover_title,omitempty"`
	// CoverDesign : couverture composée dans l'éditeur (cadrage, fond, textes) ; voir cover.go.
	CoverDesign *CoverDesign `yaml:"cover_design,omitempty"`
	// Banner : image de l'en-tête de l'accueil du site web (relative au topo) ; vide =
	// image de couverture, sinon panorama, sinon mosaïque des sites. BannerAbs : chemin résolu.
	Banner    string `yaml:"banner,omitempty"`
	BannerAbs string `yaml:"-"`
	// Panorama : vue générale du topo (permise dans les deux formats). Dans un
	// topo hérité, c'est aussi celle de l'unique site implicite.
	Panorama  *Panorama  `yaml:"panorama,omitempty"`
	Authors   []Credit   `yaml:"authors,omitempty"`
	License   string     `yaml:"license,omitempty"`
	IntroFile string     `yaml:"intro,omitempty"`
	PDF       PDFOptions `yaml:"pdf,omitempty"`
	// URL : adresse du site publié (format 6, voir SiteURL) : liens complets des aperçus de partage et sitemap.
	URL string `yaml:"url,omitempty"`
	// Report : où signaler une erreur depuis le site (format 9, voir ParseReport).
	Report string `yaml:"report,omitempty"`
	// Weather : météo du jour et note des conditions sur le site (format 11, voir weather.go).
	Weather bool `yaml:"weather,omitempty"`
	// Version1955 : proposer aussi le topo dans le style « 1955 » : un second PDF, et sur le site un bouton photo / dessin
	// (format 13, voir version1955.go).
	Version1955 bool `yaml:"version_1955,omitempty"`
	// Publish : publication du site sur GitHub Pages depuis l'éditeur (voir publish.go).
	Publish *Publish `yaml:"publish,omitempty"`
	// AnnotStyles : styles d'annotation enregistrés, partagés par tout le topo (voir annot_styles.go).
	AnnotStyles []AnnotStyle `yaml:"annot_styles,omitempty"`
	// SiteOrder : `sites:` (slugs, dans l'ordre) ; vide = dossiers de sites/ par ordre alphabétique.
	SiteOrder []string `yaml:"sites,omitempty"`
	// LegacyLocation et LegacyOrder (`location:` et `sectors:`) n'existent que
	// dans le format hérité, où ils décrivent le site implicite ; le format à
	// sites les refuse (ils sont dans site.yaml). Après chargement, lisez-les
	// dans Sites[i].Location et Sites[i].Order.
	// LegacyParking et LegacyFoot (`parking:` et `foot:`) suivent la même règle.
	LegacyLocation *Location `yaml:"location,omitempty"`
	LegacyParking  *Location `yaml:"parking,omitempty"`
	LegacyFoot     *Location `yaml:"foot,omitempty"`
	LegacyOrder    []string  `yaml:"sectors,omitempty"`

	// Champs résolus au chargement.
	Dir string `yaml:"-"`
	// LibDir : racine de la bibliothèque (library.yaml) quand ce topo en est un
	// (<biblio>/topos/<slug>) ; vide pour un topo autonome. Voir InLibrary.
	LibDir string `yaml:"-"`
	// Slug : identifiant du topo. Topo autonome : identifiant du titre (nom du
	// PDF) ; topo de bibliothèque : nom de son dossier.
	Slug  string `yaml:"-"`
	Intro string `yaml:"-"` // Markdown de intro.md
	// Tr : traductions des textes de topo.yaml, par langue (i18n/<langue>.yaml) ; IntroTr : introduction
	// traduite, par langue (intro.<langue>.md). Voir translate.go.
	Tr      map[string]*Translations  `yaml:"-"`
	IntroTr map[string]TranslatedFile `yaml:"-"`
	// MTime : date de modification (ns) de topo.yaml TEL QU'IL A ÉTÉ LU, relevée
	// avant la lecture (0 : topo en mémoire). IntroMTime : idem pour l'introduction
	// (IntroAbs). Les éditeurs renvoient ces dates, jamais une date relue après :
	// elles désignent le contenu chargé, y compris quand il vient d'un cache.
	MTime      int64  `yaml:"-"`
	IntroMTime int64  `yaml:"-"`
	IntroAbs   string `yaml:"-"`
	// CoverAbs : chemin absolu (confiné au topo) de la couverture, vide sans cover.
	CoverAbs string       `yaml:"-"`
	System   grade.System `yaml:"-"`
	// Sites : au moins un. Dans un topo hérité, un seul site implicite (voir Site.Implicit).
	Sites []*Site `yaml:"-"`
	// DraftSites : sites en construction retirés de Sites pour une publication (voir WithoutDrafts) :
	// les sorties les nomment, grisés, sans rien en montrer. Vide dans un topo chargé.
	DraftSites []*Site `yaml:"-"`
}

// Site est un site d'escalade (sites/<slug>/site.yaml) : un ensemble de
// secteurs avec sa description, son accès, sa position et son panorama. Un
// topo hérité (sectors/ à la racine) est lu comme un site implicite : nom = titre
// du topo, métadonnées = topo.yaml.
type Site struct {
	Name string `yaml:"name"`
	// Draft : site en construction. Le site web et les PDF publiés le nomment, grisé et sans lien,
	// sans aucune de ses pages ; l'aperçu de l'éditeur le montre en entier (voir Topo.WithoutDrafts).
	Draft bool `yaml:"draft,omitempty"`
	// Warning : interdiction ou avertissement de sécurité qui vaut pour tout le
	// site (voir ValidWarning). Seul site.yaml le porte : un site implicite n'en a pas.
	Warning     string    `yaml:"warning,omitempty"`
	Description string    `yaml:"description,omitempty"`
	Approach    string    `yaml:"approach,omitempty"`
	Location    *Location `yaml:"location,omitempty"`
	// Parking : parking de départ de l'approche ; Foot : point d'accès au pied de
	// la falaise (départ des secteurs). Tous deux facultatifs, en WGS 84.
	Parking *Location `yaml:"parking,omitempty"`
	Foot    *Location `yaml:"foot,omitempty"`
	// Trail : sentier d'approche (format 9, voir trail.go).
	Trail    Trail     `yaml:"trail,omitempty"`
	Panorama *Panorama `yaml:"panorama,omitempty"`
	// Thumb : vignette du site (cartes de l'accueil, en-tête), relative au dossier du
	// site ; vide = la première photo de ses secteurs. ThumbAbs : chemin résolu.
	Thumb    string `yaml:"thumb,omitempty"`
	ThumbAbs string `yaml:"-"`
	// Cover : couverture du PDF du site seul (voir Topo.ForSite), relative au dossier du
	// site ; vide = la vignette (Thumb), sinon une mosaïque de ses photos. CoverAbs : chemin résolu.
	Cover    string `yaml:"cover,omitempty"`
	CoverAbs string `yaml:"-"`
	// CoverDesign : couverture composée (textes, cadrage, fond). Une couverture de site (image ou
	// textes) ouvre aussi le site dans le PDF du topo complet.
	CoverDesign *CoverDesign `yaml:"cover_design,omitempty"`
	// Poster : affiche du site (format 14, voir poster.go) ; nil : aucune.
	Poster *Poster `yaml:"poster,omitempty"`
	// Pages : pages libres du site (histoire, anecdotes…), voir pages.go.
	Pages []SitePage `yaml:"pages,omitempty"`
	// Order : `sectors:` (fichiers, dans l'ordre) ; vide = ordre alphabétique des fichiers de sectors/.
	Order []string `yaml:"sectors,omitempty"`

	// Champs résolus.
	MTime int64  `yaml:"-"` // date (ns) de site.yaml telle que lue ; site implicite : celle de topo.yaml
	Slug  string `yaml:"-"` // nom du dossier ; pour un site implicite, identifiant du titre du topo
	Dir   string `yaml:"-"` // dossier du site (celui du topo pour un site implicite)
	Path  string `yaml:"-"` // fichier de métadonnées : site.yaml, ou topo.yaml si implicite
	// Root : dossier hors duquel aucun fichier du site (secteurs, images, panorama)
	// ne peut être lu ni écrit : celui du topo pour un topo autonome, le dossier du
	// site lui-même pour un site de bibliothèque (un site ne dépend ni d'un topo ni
	// d'un autre site).
	Root string `yaml:"-"`
	// Implicit : site du format hérité (aucun site.yaml ; métadonnées dans topo.yaml).
	Implicit bool      `yaml:"-"`
	Sectors  []*Sector `yaml:"-"`
	// Tr : traductions des textes du site, de ses secteurs et de leurs voies, par langue (i18n/<langue>.yaml du
	// dossier du site). Voir translate.go.
	Tr map[string]*Translations `yaml:"-"`
}

// SectorRef désigne un secteur avec son site.
type SectorRef struct {
	Site   *Site
	Sector *Sector
}

// AllSectors parcourt tous les secteurs du topo, site par site, dans l'ordre.
func (t *Topo) AllSectors() iter.Seq2[*Site, *Sector] {
	return func(yield func(*Site, *Sector) bool) {
		for _, st := range t.Sites {
			for _, s := range st.Sectors {
				if !yield(st, s) {
					return
				}
			}
		}
	}
}

// SectorRefs renvoie tous les secteurs avec leur site, dans l'ordre.
func (t *Topo) SectorRefs() []SectorRef {
	var out []SectorRef
	for st, s := range t.AllSectors() {
		out = append(out, SectorRef{st, s})
	}
	return out
}

// NumSectors renvoie le nombre de secteurs de tous les sites.
func (t *Topo) NumSectors() int {
	n := 0
	for _, st := range t.Sites {
		n += len(st.Sectors)
	}
	return n
}

// InLibrary indique que le topo vit dans une bibliothèque de sites partagés.
func (t *Topo) InLibrary() bool { return t.LibDir != "" }

// MultiSite indique que le topo a plusieurs sites (accueil en cartes de sites,
// URL <site>/<secteur>.html, messages de Check préfixés du site).
func (t *Topo) MultiSite() bool { return len(t.Sites)+len(t.DraftSites) > 1 }

// WithoutDrafts renvoie le topo à publier : une copie sans ses sites en construction (Site.Draft), rangés
// dans DraftSites pour être seulement nommés ; t lui-même s'il n'en a aucun. Erreur si tous le sont.
func (t *Topo) WithoutDrafts() (*Topo, error) {
	var keep, drafts []*Site
	for _, st := range t.Sites {
		if st.Draft && !st.Implicit {
			drafts = append(drafts, st)
		} else {
			keep = append(keep, st)
		}
	}
	if len(drafts) == 0 {
		return t, nil
	}
	if len(keep) == 0 {
		return nil, i18n.Errorf("tous les sites de « %s » sont en construction : rien à publier (retirez « draft » d'au moins un site)", t.Title)
	}
	c := *t
	c.Sites, c.DraftSites = keep, append(append([]*Site(nil), t.DraftSites...), drafts...)
	return &c, nil
}

// Site renvoie le site de ce slug.
func (t *Topo) Site(slug string) *Site {
	for _, st := range t.Sites {
		if st.Slug == slug {
			return st
		}
	}
	return nil
}

// FindSectors renvoie les secteurs dont le slug ou le nom est key (un par site au plus).
func (t *Topo) FindSectors(key string) []SectorRef {
	var out []SectorRef
	for _, st := range t.Sites {
		if s := st.Sector(key); s != nil {
			out = append(out, SectorRef{st, s})
		}
	}
	return out
}

// SiteOf renvoie le site qui contient le secteur s (nil sinon).
func (t *Topo) SiteOf(s *Sector) *Site {
	for st, x := range t.AllSectors() {
		if x == s {
			return st
		}
	}
	return nil
}

// Sector renvoie le secteur de ce nom ou de ce slug dans le site.
func (st *Site) Sector(key string) *Sector {
	for _, s := range st.Sectors {
		if s.Slug == key || s.Name == key {
			return s
		}
	}
	return nil
}

// NumRoutes renvoie le nombre de voies du site.
func (st *Site) NumRoutes() int {
	n := 0
	for _, s := range st.Sectors {
		n += len(s.Routes)
	}
	return n
}

// Panorama est l'image d'ensemble.
type Panorama struct {
	Image   string `yaml:"image"`
	Caption string `yaml:"caption,omitempty"`
	// Annotations : tracés libres, textes, pictogrammes et zones dessinés sur le
	// panorama. Dans une édition (SiteEdit, TopoEdit) : nil = ne pas toucher.
	Annotations []Annotation `yaml:"annotations,omitempty"`

	Abs string `yaml:"-"` // chemin absolu, confiné au topo
}

// Location : coordonnées WGS 84 (position du site, parking, pied de falaise).
type Location struct {
	Lat float64 `yaml:"lat"`
	Lon float64 `yaml:"lon"`
}

// Credit : un rôle et ses auteurs.
type Credit struct {
	Role  string   `yaml:"role"`
	Names []string `yaml:"names"`
}

// PDFOptions : format du PDF.
type PDFOptions struct {
	Paper       string `yaml:"paper,omitempty"`       // a4 | a5
	Orientation string `yaml:"orientation,omitempty"` // landscape | portrait
	// Booklet : fascicule des voies choisies, un PDF à part par site (format 6, voir choice.go).
	Booklet bool `yaml:"booklet,omitempty"`
}

// Sector est un secteur (sectors/<slug>.yaml).
type Sector struct {
	Name string `yaml:"name"`
	// Warning : interdiction ou avertissement valant pour tout le secteur (voir ValidWarning).
	Warning     string `yaml:"warning,omitempty"`
	Description string `yaml:"description,omitempty"`
	Approach    string `yaml:"approach,omitempty"`
	Orientation string `yaml:"orientation,omitempty"`
	// Foot : départ du secteur, au pied de ses voies (WGS 84, format 9).
	Foot *Location `yaml:"foot,omitempty"`
	// PDFLayout : disposition du secteur dans le PDF (voir SectorLayouts) ; vide = auto.
	PDFLayout string `yaml:"pdf_layout,omitempty"`
	// PDFPhotos : mise en page des photos d'un secteur qui en a plusieurs (voir SectorPhotoLayouts) ; vide = auto.
	PDFPhotos string `yaml:"pdf_photos,omitempty"`
	// PageBreaks : numéros des voies avant lesquelles la liste du PDF change de page.
	// Ils s'accrochent aux voies, jamais à un numéro de page.
	PageBreaks    []string       `yaml:"page_breaks,omitempty"`
	Photos        []Photo        `yaml:"photos,omitempty"`
	Illustrations []Illustration `yaml:"illustrations,omitempty"`
	Routes        []*Route       `yaml:"routes"`
	// Borders : voies de secteurs voisins tracées ici à titre indicatif (voir Border).
	Borders []*Border `yaml:"borders,omitempty"`
	// Abbr : abréviation du secteur (« A », « Pil »), écrite devant le numéro de ses voies
	// tracées dans un secteur voisin ; vide : initiale de son nom (voir Short).
	Abbr string `yaml:"abbr,omitempty"`

	// Champs résolus.
	Slug string `yaml:"-"`
	Path string `yaml:"-"` // chemin absolu du fichier YAML
	// MTime : date (ns) du fichier telle que lue (relevée avant la lecture ; 0 : brouillon en mémoire).
	MTime int64 `yaml:"-"`
}

// Photo d'un secteur sur laquelle on trace les voies.
type Photo struct {
	ID      string `yaml:"id"`
	File    string `yaml:"file"` // relatif au fichier du secteur
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`
	NoTitle bool   `yaml:"no_title,omitempty"` // la photo contient déjà son titre
	// Part : nom du sous-secteur dont cette photo est la vue (voir Sector.Parts) ; vide = vue
	// d'ensemble du secteur. Deux photos du même nom forment un seul sous-secteur.
	Part string `yaml:"part,omitempty"`
	// Zoom : place de cette photo dans une autre (vue zoomée découpée dans une vue d'ensemble, voir
	// Zoom et Sector.RoutesOn) ; nil pour une photo indépendante.
	Zoom *Zoom `yaml:"zoom,omitempty"`
	// Overlay : ce que le PDF et le site dessinent sur la photo (full | lines | badges
	// | none ; vide = automatique, voir Sector.EffOverlay). badges et none : pour les photos
	// qui portent déjà des tracés peints ; lines : tracés seuls (vue d'ensemble).
	Overlay string `yaml:"overlay,omitempty"`
	// PDFSide : côté de la photo quand le PDF la pose à côté de sa liste de voies (left | right) ;
	// vide = au choix de la mise en page (à gauche, et dessus quand c'est mieux).
	PDFSide string `yaml:"pdf_side,omitempty"`
	// TextScale : facteurs de taille du texte écrit sur les tracés de cette
	// photo (cotations, noms, pastilles), multipliés par ceux du thème. Nil = 1.
	TextScale *TextScale `yaml:"text_scale,omitempty"`
	// LineStyle : style des tracés de cette photo (nil : celui du thème), ajustable par voie.
	LineStyle *LineStyle `yaml:"line_style,omitempty"`
	// References : images de calque (tracés d'un autre ouvreur…), réservées à
	// l'éditeur. Jamais utilisées par le PDF ni par le site.
	References []Reference `yaml:"references,omitempty"`
	// Annotations : tracés libres (sentiers…), textes, pictogrammes et zones,
	// dessinés sur la photo par le PDF et le site, quel que soit l'overlay.
	Annotations []Annotation `yaml:"annotations,omitempty"`
	// Schema : dessin au trait de la falaise, montré à la place de la photo par le style « 1955 » (schema.go).
	Schema []SchemaItem `yaml:"schema,omitempty"`

	// SchemaFrom : photo sans schéma dont un autre secteur dessine la même image (nil sinon ; voir EffSchema).
	SchemaFrom *SchemaRef `yaml:"-"`

	Abs    string `yaml:"-"` // chemin absolu
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// Valeurs de Photo.Overlay.
const (
	OverlayFull   = "full"
	OverlayLines  = "lines" // tracés seuls : ni cotation, ni nom, ni relais, ni pastille
	OverlayBadges = "badges"
	OverlayNone   = "none"
)

// ValidOverlay indique si o est une valeur d'overlay acceptable (vide = automatique).
func ValidOverlay(o string) bool {
	switch o {
	case "", OverlayFull, OverlayLines, OverlayBadges, OverlayNone:
		return true
	}
	return false
}

// EffOverlay renvoie l'overlay effectif de la photo p du secteur : celui choisi, sinon
// tracés seuls pour une vue d'ensemble qui porte les cadres de sous-secteurs (leurs vues
// zoomées donnent numéros, cotations et relais ; en petit, tout se chevaucherait), sinon full.
func (s *Sector) EffOverlay(p *Photo) string {
	switch {
	case p.Overlay != "":
		return p.Overlay
	case p.Part == "" && len(s.PartZones(p.ID)) > 0:
		return OverlayLines
	}
	return OverlayFull
}

// Valeurs par défaut d'une référence.
const DefaultReferenceOpacity = 0.5

// Reference est une image de calque superposée à une photo dans l'éditeur.
//
// Transform = [dx, dy, échelle, rotation°] : dx et dy en fraction de la largeur
// et de la hauteur de la photo (coin haut-gauche de la référence), échelle
// relative à « la référence ajustée à la largeur de la photo », rotation en
// degrés (sens horaire) autour du centre de la référence. Absent = identité.
type Reference struct {
	File      string    `yaml:"file"` // relatif au fichier du secteur
	Label     string    `yaml:"label,omitempty"`
	Opacity   *float64  `yaml:"opacity,omitempty"` // 0..1, défaut 0,5
	Transform []float64 `yaml:"transform,omitempty"`

	Abs    string `yaml:"-"`
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// IdentityTransform est le calage par défaut d'une référence.
var IdentityTransform = [4]float64{0, 0, 1, 0}

// EffOpacity renvoie l'opacité effective (défaut 0,5).
func (r Reference) EffOpacity() float64 {
	if r.Opacity == nil {
		return DefaultReferenceOpacity
	}
	return *r.Opacity
}

// EffTransform renvoie le calage effectif (identité si absent ou mal formé).
func (r Reference) EffTransform() [4]float64 {
	if len(r.Transform) != 4 {
		return IdentityTransform
	}
	return [4]float64{r.Transform[0], r.Transform[1], r.Transform[2], r.Transform[3]}
}

// Aspect renvoie largeur/hauteur (1 si inconnu).
func (p Photo) Aspect() float64 {
	if p.Width == 0 || p.Height == 0 {
		return 1
	}
	return float64(p.Width) / float64(p.Height)
}

// Illustration décorative.
type Illustration struct {
	File    string `yaml:"file"`
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`
	// Place : auto (vide : dans le fil de la liste, voir le gabarit), page (page d'illustrations
	// après le secteur) ou none (absente du PDF) ; anciennes valeurs acceptées, voir EffPlace.
	// Route : numéro de la voie après laquelle l'illustration s'insère dans la liste du PDF.
	// WidthPct : largeur voulue dans le fil de la liste, en % de la largeur utile de la page
	// (IllustrationWidthMin à Max) ; 0 (absent) = largeur d'une colonne de la liste (ou déduite
	// des anciennes clés, voir EffWidth).
	// Side : côté de l'illustration quand le texte de la liste l'habille (left | right ; vide : right).
	Place    string  `yaml:"place,omitempty"`
	Route    string  `yaml:"route,omitempty"`
	WidthPct float64 `yaml:"width,omitempty"`
	Side     string  `yaml:"side,omitempty"`
	// Anciennes clés, lues seulement (EffWidth, EffPlace) et retirées à l'enregistrement par
	// l'éditeur : size (s | m | l), scale (facteur), offset (décalage fin, ignoré).
	Size   string  `yaml:"size,omitempty"`
	Scale  float64 `yaml:"scale,omitempty"`
	Offset any     `yaml:"offset,omitempty"`

	Abs    string `yaml:"-"`
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// EffPlace : emplacement effectif, auto | page | none. Anciennes valeurs : list, after et photo
// deviennent auto, full devient page.
func (il Illustration) EffPlace() string {
	switch il.Place {
	case "page", "full":
		return "page"
	case "none":
		return "none"
	}
	return "auto"
}

// EffWidth : largeur effective en % de la largeur utile ; IllustrationWidthColumn (0) : la largeur
// d'une colonne de la liste, le défaut sans width. Sans width, les anciennes clés la donnent :
// size (l 40, m 32, s 24) × scale ; place full donne 100.
func (il Illustration) EffWidth() float64 {
	w := il.WidthPct
	if w == 0 {
		if il.Place == "full" {
			return IllustrationWidthMax
		}
		if il.Size == "" && il.Scale == 0 {
			return IllustrationWidthColumn
		}
		w = 40
		switch il.Size {
		case "m":
			w = 32
		case "s":
			w = 24
		}
		if il.Scale != 0 {
			w *= il.Scale
		}
	}
	return math.Round(min(max(w, IllustrationWidthMin), IllustrationWidthMax))
}

// EffSide : côté effectif, left | right (right par défaut).
func (il Illustration) EffSide() string {
	if il.Side == "left" {
		return "left"
	}
	return "right"
}

// Legacy : anciennes clés présentes (size, scale, offset, ou place list | after | photo | full).
func (il Illustration) Legacy() bool {
	return il.Size != "" || il.Scale != 0 || il.Offset != nil || slices.Contains([]string{"list", "after", "photo", "full"}, il.Place)
}

// Route est une voie.
type Route struct {
	// ID : identifiant caché, écrit par l'éditeur (format 9) ; vide dans un fichier plus ancien. Voir Topo.RouteIDs.
	ID    string `yaml:"id,omitempty"`
	Num   string `yaml:"num"`
	Name  string `yaml:"name"`
	Grade string `yaml:"grade,omitempty"`
	// Warning : interdiction ou avertissement propre à cette voie (voir ValidWarning).
	Warning     string   `yaml:"warning,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Openers     []string `yaml:"openers,omitempty"`
	Status      string   `yaml:"status,omitempty"` // project | closed
	Length      int      `yaml:"length,omitempty"`
	Pitches     []Pitch  `yaml:"pitches,omitempty"`
	Line        *Line    `yaml:"line,omitempty"`
	// Lines : tracés de la voie sur d'autres photos du secteur (un au plus par photo, jamais
	// celle de Line), pour une voie visible sur plusieurs photos. Voir AllLines et RoutesOnPhoto.
	Lines []*Line `yaml:"lines,omitempty"`
	// Choice : voie choisie (fiche détaillée, voir choice.go) ; nil sinon.
	Choice *Choice `yaml:"choice,omitempty"`

	Parsed grade.Grade `yaml:"-"`
	// GradeAuto, LengthAuto : valeurs calculées à partir des longueurs (cotation
	// maximale, somme des mètres), jamais écrites ; voir EffGrade et EffLength.
	GradeAuto  string `yaml:"-"`
	LengthAuto int    `yaml:"-"`
}

// Pitch : une longueur d'une grande voie. La longueur i s'étend du relais i-1
// (ou du pied du tracé) au relais i ; le dernier relais est le sommet (voir
// Line.PitchRanges). Le lien avec le tracé est implicite, par l'ordre.
type Pitch struct {
	Grade  string `yaml:"grade"`
	Length int    `yaml:"length,omitempty"`
	// Bolts : nombre de dégaines (points) à prévoir ; 0 = non renseigné.
	Bolts int `yaml:"bolts,omitempty"`
	// Name : nom propre de la longueur (facultatif).
	Name string `yaml:"name,omitempty"`
	// Description : Markdown en ligne, court.
	Description string `yaml:"description,omitempty"`
}

// Line est le tracé d'une voie sur une photo, en coordonnées normalisées
// (origine en haut à gauche), du pied au sommet.
// Start : un autre départ d'une voie. Points va de son pied vers le tracé, sans le
// point de jonction : il rejoint le tracé principal en son point At (indice dans
// Line.Points, 1 au moins : le pied principal n'est pas une jonction).
type Start struct {
	At     int          `yaml:"at" json:"at"`
	Points [][2]float64 `yaml:"points" json:"points"`
}

// MaxStarts : nombre maximal d'autres départs d'une voie.
const MaxStarts = 3

// Path renvoie le tracé complet de l'autre départ s de l, de son pied à la jonction
// comprise ; nil si la jonction n'existe pas.
func (s Start) Path(l *Line) [][2]float64 {
	if l == nil || s.At < 1 || s.At >= len(l.Points) || len(s.Points) == 0 {
		return nil
	}
	return append(slices.Clone(s.Points), l.Points[s.At])
}

type Line struct {
	Photo string `yaml:"photo,omitempty"`
	// From : départ commun avec une autre voie (voir From). Les Points sont alors
	// le tracé propre, à partir du relais de la référence.
	From   *From        `yaml:"from,omitempty"`
	Points [][2]float64 `yaml:"points"`
	// Join : arrivée commune avec une autre voie (voir From) : un départ variant, qui
	// commence à côté de la voie et la rejoint. Le dernier point coïncide avec cet
	// endroit de la référence ; la voie continue ensuite par le tracé de la référence,
	// qui la dessine (pas de relais au point de jonction).
	Join *From `yaml:"join,omitempty"`
	// Starts : autres départs de la même voie (même numéro, même cotation), chacun
	// de son propre pied jusqu'à un point du tracé (voir Start).
	Starts []Start `yaml:"starts,omitempty"`
	// Belays : relais intermédiaires (indices de points). Le dernier point est
	// toujours un relais, dont Top donne le type.
	Belays []Belay `yaml:"belays,omitempty"`
	// Nodes : poignées imposées de certains points (voir Node). Un point sans
	// entrée est un nœud auto : tangente calculée sur les positions voisines.
	Nodes []Node      `yaml:"nodes,omitempty"`
	Top   string      `yaml:"top,omitempty"`
	Label *[2]float64 `yaml:"label,omitempty"`
	// Labels : étiquettes de rappel, des pastilles de plus posées sur le tracé (propre) de
	// la voie, chacune en fraction de sa longueur dans ]0,1[ : là où la voie croise ou longe
	// d'autres voies. Au plus MaxLabels.
	Labels []float64 `yaml:"labels,omitempty"`
	// GradePos place la cotation écrite sur le tracé ; par défaut au milieu du tracé.
	GradePos *[2]float64 `yaml:"grade_pos,omitempty"`
	// PitchPos place à la main les étiquettes des longueurs d'une grande voie (clé :
	// numéro de la longueur, 1 = L1) ; les autres restent placées automatiquement.
	PitchPos map[int][2]float64 `yaml:"pitch_pos,omitempty"`
	// NameOnLine écrit le nom de la voie le long du tracé (du pied vers le haut).
	NameOnLine bool `yaml:"name,omitempty"`
	// NameAt : centre du texte, en fraction de la longueur du tracé (défaut 0,62).
	NameAt *float64 `yaml:"name_at,omitempty"`
	// NameSide : left (défaut) | right | on — à gauche / à droite du trait, ou dessus.
	NameSide string `yaml:"name_side,omitempty"`
	// NameSize : facteur de taille du nom de cette voie (nil = 1), multiplié par
	// ceux du thème et de la photo.
	NameSize *float64 `yaml:"name_size,omitempty"`
	// Style : épaisseur, trait et liseré de ce tracé (nil : ceux de la photo et du thème).
	Style *LineStyle `yaml:"style,omitempty"`
}

// Belay : un relais intermédiaire, au point At du tracé. Type vide : type par
// défaut du thème (belay.default). Dans le YAML : un entier (type par défaut)
// ou { at: 6, type: rappel }.
type Belay struct {
	At   int    `json:"at"`
	Type string `json:"type"`
}

// UnmarshalYAML accepte un entier ou un dictionnaire { at, type }.
func (b *Belay) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var at int
		if err := n.Decode(&at); err != nil {
			return i18n.Errorf("ligne %d : relais attendu (entier ou { at, type }) : %w", n.Line, err)
		}
		*b = Belay{At: at}
		return nil
	}
	var full struct {
		At   *int   `yaml:"at"`
		Type string `yaml:"type"`
	}
	// strict comme Node : une clé mal orthographiée (« typo: rappel ») n'est pas ignorée en silence
	if err := strictDecode(n, &full); err != nil {
		return i18n.Errorf("ligne %d : relais : %w", n.Line, err)
	}
	if full.At == nil {
		return i18n.Errorf("ligne %d : relais sans « at »", n.Line)
	}
	*b = Belay{At: *full.At, Type: full.Type}
	return nil
}

// MarshalYAML écrit un entier quand le type est vide, sinon { at, type } en
// style flux.
func (b Belay) MarshalYAML() (any, error) {
	if b.Type == "" {
		return b.At, nil
	}
	return beNode(b), nil
}

func beNode(b Belay) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "at"}, {Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(b.At)},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "type"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: b.Type},
	}}
}

// Types de nœud (Node.Type). Un nœud auto n'a pas d'entrée : « auto » n'est pas
// une valeur écrite.
const (
	NodeSmooth    = "smooth"    // poignées alignées, longueurs libres
	NodeSymmetric = "symmetric" // alignées et de même longueur
	NodeCorner    = "corner"    // poignées indépendantes
)

// NodeTypes liste les types de nœud valides.
func NodeTypes() []string { return []string{NodeSmooth, NodeSymmetric, NodeCorner} }

// ValidNodeType indique si t est un type de nœud valide.
func ValidNodeType(t string) bool { return t == NodeSmooth || t == NodeSymmetric || t == NodeCorner }

// Node : nœud à poignées au point At (indice dans Points) du tracé. In et Out
// sont des décalages RELATIFS au point, en coordonnées normalisées (x fraction
// de la largeur, y fraction de la hauteur) ; In côté point précédent, Out côté
// point suivant. Nil = poignée absente. Pour smooth/symmetric, les poignées
// d'un nœud intérieur sont obligatoires ; au premier point seul Out sert, au
// dernier seul In (l'autre est toléré, ignoré au rendu, mais conservé). Pour
// corner elles sont facultatives : absente = point de contrôle confondu avec le
// nœud. YAML : { at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10] }.
type Node struct {
	At   int         `json:"at"`
	Type string      `json:"type"`
	In   *[2]float64 `json:"in"`
	Out  *[2]float64 `json:"out"`
}

// UnmarshalYAML lit { at, type, in, out } de façon stricte : « at » est
// obligatoire, toute autre clé est refusée.
func (nd *Node) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return i18n.Errorf("ligne %d : nœud attendu ({ at, type, in, out })", n.Line)
	}
	var full struct {
		At   *int        `yaml:"at"`
		Type string      `yaml:"type"`
		In   *[2]float64 `yaml:"in"`
		Out  *[2]float64 `yaml:"out"`
	}
	if err := strictDecode(n, &full); err != nil {
		return i18n.Errorf("ligne %d : nœud : %w", n.Line, err)
	}
	if full.At == nil {
		return i18n.Errorf("ligne %d : nœud sans « at »", n.Line)
	}
	*nd = Node{At: *full.At, Type: full.Type, In: full.In, Out: full.Out}
	return nil
}

// strictDecode décode n dans v (pointeur vers une structure aux champs étiquetés yaml) en refusant les clés
// inconnues. Les clés sont vérifiées sur le nœud même : le réécrire en YAML pour le relire avec KnownFields coûtait plus
// d'un tiers du chargement d'un topo (un appel par nœud et par relais de chaque tracé).
func strictDecode(n *yaml.Node, v any) error {
	if n.Kind == yaml.MappingNode {
		known := yamlKeys(reflect.TypeOf(v).Elem())
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; !known[k.Value] {
				return i18n.Errorf("ligne %d : clé « %s » inconnue", k.Line, k.Value)
			}
		}
	}
	return n.Decode(v)
}

var yamlKeysCache sync.Map // reflect.Type -> map[string]bool

// yamlKeys : les clés yaml des champs de la structure t.
func yamlKeys(t reflect.Type) map[string]bool {
	if m, ok := yamlKeysCache.Load(t); ok {
		return m.(map[string]bool)
	}
	m := map[string]bool{}
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if name != "" && name != "-" {
			m[name] = true
		}
	}
	yamlKeysCache.Store(t, m)
	return m
}

// MarshalYAML écrit le nœud en style flux, poignées à 4 décimales.
func (nd Node) MarshalYAML() (any, error) { return nodeNode(nd), nil }

func nodeNode(nd Node) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "at"}, {Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(nd.At)},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "type"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: nd.Type},
	}}
	for _, h := range []struct {
		k string
		v *[2]float64
	}{{"in", nd.In}, {"out", nd.Out}} {
		if h.v != nil {
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: h.k}, pairNode(*h.v))
		}
	}
	return m
}

// EffNameSize renvoie le facteur de taille du nom (1 si absent).
func (l *Line) EffNameSize() float64 {
	if l.NameSize == nil {
		return 1
	}
	return *l.NameSize
}

// Valeurs par défaut de l'écriture du nom le long du tracé.
const (
	DefaultNameAt = 0.62
	// MaxLabels : nombre maximal d'étiquettes de rappel d'un tracé (Line.Labels).
	MaxLabels       = 6
	DefaultNameSide = "left"
)

// ValidNameSide indique si s est un côté de nom valide (vide = défaut).
func ValidNameSide(s string) bool {
	switch s {
	case "", "left", "right", "on":
		return true
	}
	return false
}

// EffNameAt renvoie la position du nom (défaut DefaultNameAt).
func (l *Line) EffNameAt() float64 {
	if l.NameAt == nil {
		return DefaultNameAt
	}
	return *l.NameAt
}

// EffNameSide renvoie le côté du nom (défaut DefaultNameSide).
func (l *Line) EffNameSide() string {
	if l.NameSide == "" {
		return DefaultNameSide
	}
	return l.NameSide
}

// ShowCoverTitle indique si le titre doit être superposé à la couverture.
func (t *Topo) ShowCoverTitle() bool { return t.CoverTitle == nil || *t.CoverTitle }

// IsProject indique une voie en projet.
func (r *Route) IsProject() bool { return r.Status == "project" }

// Photo renvoie la photo d'identifiant id.
func (s *Sector) Photo(id string) *Photo {
	for i := range s.Photos {
		if s.Photos[i].ID == id {
			return &s.Photos[i]
		}
	}
	return nil
}

// NumRoutes renvoie le nombre de voies.
func (s *Sector) NumRoutes() int { return len(s.Routes) }

// Histogram compte les voies par bande, dans l'ordre des bandes du système puis "?".
func (t *Topo) Histogram(s *Sector) []BandCount {
	counts := map[string]int{}
	for _, r := range s.Routes {
		counts[r.Parsed.Band]++
	}
	var out []BandCount
	for _, b := range append(t.System.Bands(), grade.Unknown) {
		out = append(out, BandCount{Band: b, Count: counts[b]})
	}
	return out
}

// BandCount : nombre de voies d'une bande.
type BandCount struct {
	Band  string
	Count int
}

// Openers liste tous les ouvreurs, triés par nombre de voies décroissant puis nom.
func (t *Topo) Openers() []string {
	counts := map[string]int{}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	var names []string
	for n := range counts {
		names = append(names, n)
	}
	sortStrings(names, func(a, b string) bool {
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a < b
	})
	return names
}

// MaxWarningLen : longueur maximale (en caractères) d'un `warning` ; c'est une
// phrase, pas un paragraphe.
const MaxWarningLen = 200

// ValidWarning vérifie le texte d'un `warning` : au plus MaxWarningLen
// caractères, UTF-8 valide, une seule ligne et aucun caractère de contrôle. Le
// texte vide est valide (aucun avertissement). Du Markdown en ligne est permis.
func ValidWarning(s string) error {
	if !utf8.ValidString(s) {
		return i18n.New("texte invalide (UTF-8 attendu)")
	}
	if utf8.RuneCountInString(s) > MaxWarningLen {
		return i18n.Errorf("%d caractères au plus", MaxWarningLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return i18n.New("une seule ligne, sans caractère de contrôle")
		}
	}
	return nil
}

// IllustrationPlaces : emplacements d'une illustration dans le PDF (les photos du secteur ne sont
// jamais réduites ni déplacées pour une illustration) :
//   - auto : dans le fil de la liste, à sa largeur voulue : dans les colonnes (après sa voie, ou en
//     tête de la deuxième colonne), sinon habillée par la liste (en haut, du côté Side), sinon à côté
//     de la liste, sinon dessous ; en page d'illustrations
//     si rien ne tient sur la page de la liste
//   - page : page d'illustrations après le secteur (jusqu'à 3 par page)
//   - none : absente du PDF (reste sur le site web)
//
// Anciennes valeurs acceptées (voir EffPlace) : list, after, photo, full.
var IllustrationPlaces = []string{"auto", "page", "none"}

// IllustrationSides : côtés d'une illustration habillée par la liste des voies (vide : right).
var IllustrationSides = []string{"left", "right"}

// illustrationLegacyPlaces : anciennes valeurs de place, encore lues.
var illustrationLegacyPlaces = []string{"list", "after", "photo", "full"}

// SectorLayouts : disposition d'un secteur dans le PDF.
//   - auto : photo et liste sur la même page quand elles y tiennent sans trop réduire la photo
//   - compact : photo et liste sur la même page dès que possible (photo réduite jusqu'à la moitié)
//   - split : une page pour la photo, une page pour la liste et ses illustrations
//   - above : la photo au-dessus de la liste, sur la même page (jamais côte à côte), tant que la photo
//     y garde la moitié de sa largeur sur une page seule ; sinon comme split
//
// Le côté d'une photo posée à côté de sa liste se règle sur la photo (Photo.PDFSide).
var SectorLayouts = []string{"auto", "compact", "split", "above"}

// SectorPhotoLayouts : mise en page des photos d'un secteur qui en a plusieurs.
//   - auto : la première photo avec toute la liste, les autres seules sur leur page
//   - together : toutes les photos côte à côte (même hauteur), puis toute la liste ; la rangée prend
//     le côté (pdf_side) de la première photo
//   - each : une partie par photo, avec les voies tracées sur elle (une voie tracée sur deux
//     photos est dans les deux listes ; une voie sans tracé suit la voie qui la précède)
var SectorPhotoLayouts = []string{"auto", "together", "each"}

// PhotoSides : côté d'une photo posée à côté de sa liste (vide : au choix de la mise en page).
var PhotoSides = []string{"left", "right"}

// Largeur d'une illustration dans le fil de la liste, en % de la largeur utile de la page.
// IllustrationWidthColumn (0, width absent) : la largeur d'une colonne de la liste, le défaut ;
// le gabarit aimante aussi à la colonne une largeur qui en est proche (de 85 à 112 % d'une colonne).
const (
	IllustrationWidthMin    = 10.0
	IllustrationWidthMax    = 100.0
	IllustrationWidthColumn = 0.0
)
