// Données passées au gabarit Typst.

package pdf

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"strings"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/qr"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

// Data est le contenu de data.json.
type Data struct {
	written map[string]bool // fichiers img/ de cette génération (non sérialisé)
	// annotFonts : polices nommées par les textes des annotations (non sérialisé ; copyCoverFonts)
	annotFonts []string
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Date       string `json:"date"`
	Scope      string `json:"scope,omitempty"` // aperçu partiel : front | sector | sample ; cover : couverture imprimée (absent : complet)
	// Print : PDF pour une imprimerie (absent : à l'écran).
	Print      *PrintData `json:"print,omitempty"`
	Lang       string     `json:"lang"`
	License    string     `json:"license"`
	LicenseURL string     `json:"license_url"`
	// MadeWith : outil et version pour la mention sous les crédits (« croquis v1.2.3 »).
	MadeWith    string            `json:"made_with"`
	MadeWithURL string            `json:"made_with_url"`
	Paper       string            `json:"paper"`
	Orientation string            `json:"orientation"`
	Labels      map[string]string `json:"labels"`
	Fonts       theme.Fonts       `json:"fonts"`
	// Style : allure du PDF (échelle, marges, coins des photos, titres, pied de page, pages portrait).
	Style theme.PDFStyle `json:"style"`
	// RouteLayout : disposition de la liste des voies (theme.RouteLayouts) ; Look : pastilles, motif de
	// fond (theme.Look ; les photos en deux tons sont déjà préparées).
	RouteLayout string     `json:"route_layout"`
	ListFont    string     `json:"list_font,omitempty"` // police de la liste des voies (theme.Routes.Font)
	Look        theme.Look `json:"look"`
	// PitchHalo : halo des grandes voies (absent : aucun).
	PitchHalo  *theme.Halo       `json:"pitch_halo,omitempty"`
	Colors     map[string]string `json:"colors"`
	Bands      []Band            `json:"bands"`
	Cover      string            `json:"cover"`
	CoverTitle bool              `json:"cover_title"`
	// CoverArt : images de la couverture générée (sans image de couverture) : le panorama
	// du topo ou d'un site, sinon jusqu'à quatre photos de secteurs différents ; vide : aplat.
	CoverArt []Panorama `json:"cover_art"`
	// CoverDesign : couverture faite d'une image (sans rien écrit dessus) et des textes composés dans
	// l'éditeur ; absente : couverture générée (CoverArt, titre sur un cartouche).
	CoverDesign *CoverData `json:"cover_design,omitempty"`
	Panorama    *Panorama  `json:"panorama"`
	Intro       string     `json:"intro"`
	Authors     []Credit   `json:"authors"`
	Openers     []string   `json:"openers"`
	// OpenerStats : leurs chiffres, projets non comptés (fiches de la page de présentation).
	OpenerStats []OpenerStat `json:"opener_stats"`
	Sectors     []Sector     `json:"sectors"`
	Index       []IndexEntry `json:"index"`
	// Sites : présent seulement pour un topo à plusieurs sites (absent avec un
	// seul : data.json est alors celui d'avant les sites). Chaque secteur et
	// chaque entrée d'index porte le slug de son site ("site").
	Sites []Site `json:"sites,omitempty"`
	// DraftSites : noms des sites en construction (Topo.DraftSites), nommés grisés dans la table des sites.
	DraftSites []string `json:"draft_sites,omitempty"`
	// Pages : topo à un seul site (et PDF d'un site seul) : ses pages libres, après la présentation.
	Pages []Page `json:"pages,omitempty"`
	// Warnings : avertissement du site pour un topo à un seul site (page de
	// présentation) ; absent sans avertissement, comme les autres champs d'avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Access   *Access    `json:"access,omitempty"`
	// Pictos : SVG autonome de chaque pictogramme (internal/picto).
	Pictos map[string]string `json:"pictos"`
	// Legend : légende unique du document (render.TopoLegend), sur la page de la table des
	// secteurs : relais, grande voie, projet, voie fermée, pictogrammes, chemins, zones.
	Legend []AnnotLegendItem `json:"legend"`
	// Choices : fiches des voies choisies (voir choices.go), site par site, de la plus notée à la
	// moins notée ; absentes sans voie choisie (data.json inchangé).
	Choices []ChoiceSheet `json:"choices,omitempty"`
}

// CoverData : couverture composée : image (cadrée sur Focus), fond sans image, textes.
type CoverData struct {
	Image string      `json:"image"`
	W     int         `json:"w"`
	H     int         `json:"h"`
	Focus [2]float64  `json:"focus"`
	Color string      `json:"color"` // vide : couleur d'accent
	Texts []CoverText `json:"texts"`
	// Shapes : formes et tracés (model.CoverShape), dans l'ordre du dessin.
	Shapes []model.CoverShape `json:"shapes"`
}

// CoverText : un texte de couverture (model.CoverText, valeurs par défaut appliquées).
type CoverText struct {
	Text    string  `json:"text"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	Size    float64 `json:"size"`
	Font    string  `json:"font"` // vide : police des titres
	Bold    bool    `json:"bold"`
	Italic  bool    `json:"italic"`
	Align   string  `json:"align"`
	Color   string  `json:"color"`
	Outline string  `json:"outline"`
	Shadow  bool    `json:"shadow"`
}

// PrintData : réglages de l'imprimé passés au gabarit (mm).
type PrintData struct {
	Part    string  `json:"part"` // interior | cover
	Bleed   float64 `json:"bleed"`
	Binding float64 `json:"binding"`
	Spine   float64 `json:"spine"`
}

// Access : accès d'un site sur sa page d'ouverture (ou sur la page des secteurs d'un
// topo à un seul site) : parking et pied de la falaise en clair, code QR de l'itinéraire.
// Absent sans aucune coordonnée.
type Access struct {
	// Points : parking et pied de la falaise (la position du site est déjà écrite
	// sur la page d'ouverture).
	Points []AccessPt `json:"points"`
	// RouteLabel : « Itinéraire vers le parking » ; URL : lien codé dans le QR.
	RouteLabel string `json:"route_label"`
	Hint       string `json:"hint"` // « Scannez pour ouvrir l'itinéraire »
	URL        string `json:"url"`
	// QR : lignes de modules, « 1 » sombre, « 0 » clair (sans zone de silence).
	QR []string `json:"qr"`
}

// AccessPt : un point nommé et ses coordonnées.
type AccessPt struct {
	Label  string `json:"label"`
	Coords string `json:"coords"`
}

// buildAccess prépare l'accès d'un site : nil sans coordonnées. Le QR code le lien
// d'itinéraire OpenStreetMap vers le parking, à défaut le pied de la falaise, à
// défaut la position du site.
func buildAccess(st *model.Site, lang string) (*Access, error) {
	target := render.RouteTarget(st)
	if target == nil {
		return nil, nil
	}
	lb := accessLabels(lang)
	a := &Access{Points: []AccessPt{}, RouteLabel: lb["route_"+target.Kind], Hint: lb["qr_hint"]}
	for _, p := range render.AccessPoints(st) {
		if p.Kind != "site" {
			a.Points = append(a.Points, AccessPt{lb[p.Kind], render.Coords(p.Loc)})
		}
	}
	a.URL = render.OSMRoute(target.Loc)
	mat, err := qr.Encode(a.URL)
	if err != nil {
		return nil, fmt.Errorf("code QR du site %s : %w", st.Name, err)
	}
	a.QR = qrRows(mat)
	return a, nil
}

// qrRows : la matrice d'un code QR, une chaîne par ligne (« 1 » sombre).
func qrRows(mat [][]bool) []string {
	var out []string
	for _, row := range mat {
		var b strings.Builder
		for _, d := range row {
			if d {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		out = append(out, b.String())
	}
	return out
}

// accessLabels : libellés du bloc d'accès (data.json sans coordonnées : inchangé).
func accessLabels(lang string) map[string]string {
	return render.Labels(map[string]string{
		"parking": i18n.K("Parking"), "foot": i18n.K("Pied de la falaise"), "site": i18n.K("Site"),
		"route_parking": i18n.K("Itinéraire vers le parking"), "route_foot": i18n.K("Itinéraire vers le pied de la falaise"),
		"route_site": i18n.K("Itinéraire vers le site"), "qr_hint": i18n.K("Scannez pour ouvrir l'itinéraire"),
	}, lang)
}

// WarnItem : une ligne de bandeau d'interdiction. Prefix (« Voies 11, 12 », texte
// brut) est vide pour un site ou un secteur ; Text est du balisage Typst.
type WarnItem struct {
	Scope  string `json:"scope"`
	Prefix string `json:"prefix,omitempty"`
	Text   string `json:"text"`
}

// warnItems convertit les avertissements d'un secteur pour le gabarit.
func warnItems(items []render.WarningItem, lang string) []WarnItem {
	var out []WarnItem
	for _, w := range items {
		out = append(out, WarnItem{Scope: w.Scope, Prefix: w.Prefix(lang), Text: mdtypst.Inline(w.Text)})
	}
	return out
}

// Site : un site d'un topo à plusieurs sites, avec l'ouverture de ses pages.
type Site struct {
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Approach    string    `json:"approach"`
	Panorama    *Panorama `json:"panorama"`
	// Position : « 45.1234, 6.5678 » (texte libre pour la page d'ouverture) ; vide sans location.
	Position  string `json:"position"`
	MapURL    string `json:"map_url"`
	NumRoutes int    `json:"num_routes"`
	// Sectors : slugs des secteurs du site (le détail est dans data.sectors).
	Sectors []string `json:"sectors"`
	// Warnings : avertissement du site ; Warn : un avertissement touche le site
	// (le sien, un secteur ou une voie). Absents sans avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Warn     bool       `json:"warn,omitempty"`
	Access   *Access    `json:"access,omitempty"`
	// Cover : couverture du site (image ou textes composés) ; elle ouvre le site dans le document complet.
	Cover *CoverData `json:"cover,omitempty"`
	// Pages : pages libres du site (histoire, anecdotes), après sa page d'ouverture.
	Pages []Page `json:"pages,omitempty"`
}

// Page : page libre d'un site (model.SitePage) : titre et morceaux (texte ou figure).
type Page struct {
	Title  string      `json:"title"`
	Blocks []PageBlock `json:"blocks"`
}

// PageBlock : texte (balisage Typst ; Parts : le même en morceaux de premier niveau, pour en poser une partie à
// côté d'une image) ou figure (File, dimensions, légende ; Size : small | medium | large, Pos : left | center |
// right, vides sans réglage).
type PageBlock struct {
	Text    string   `json:"text,omitempty"`
	Parts   []string `json:"parts,omitempty"`
	File    string   `json:"file,omitempty"`
	W       int      `json:"w,omitempty"`
	H       int      `json:"h,omitempty"`
	Caption string   `json:"caption,omitempty"`
	Size    string   `json:"size,omitempty"`
	Pos     string   `json:"pos,omitempty"`
}

// Band : couleur d'une bande de cotation.
type Band struct {
	Key   string `json:"key"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

// OpenerStat : la fiche d'un ouvreur (voir model.OpenerStat). Range : « 4c – 8a », vide sans voie cotée.
type OpenerStat struct {
	Name      string    `json:"name"`
	Routes    int       `json:"routes"`
	Sectors   int       `json:"sectors"`
	Range     string    `json:"range"`
	Histogram []HistBar `json:"histogram"`
}

// Panorama image d'ensemble.
type Panorama struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	// Annots : annotations libres du panorama (absentes sans).
	Annots []Annot `json:"annots,omitempty"`
}

// Credit rôle + noms.
type Credit struct {
	Role  string   `json:"role"`
	Names []string `json:"names"`
}

// Sector secteur.
type Sector struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Layout : disposition voulue (model.SectorLayouts), « auto » par défaut.
	Layout string `json:"layout"`
	// PhotoLayout : mise en page des photos (model.SectorPhotoLayouts), « auto » par défaut.
	PhotoLayout string `json:"photo_layout"`
	// PageBreaks : numéros des voies avant lesquelles la liste change de page (toujours une liste).
	PageBreaks []string `json:"page_breaks"`
	// Site : slug du site (topo à plusieurs sites seulement). Key : identifiant
	// unique du secteur dans le document (« <site>-<secteur> », ancre des renvois
	// de page) ; vide avec un seul site, où le slug suffit.
	Site          string         `json:"site,omitempty"`
	Key           string         `json:"key,omitempty"`
	Description   string         `json:"description"`
	Approach      string         `json:"approach"`
	Orientation   string         `json:"orientation"`
	NumRoutes     int            `json:"num_routes"`
	Histogram     []HistBar      `json:"histogram"`
	Photos        []Photo        `json:"photos"`
	Illustrations []Illustration `json:"illustrations"`
	Routes        []Route        `json:"routes"`
	// Warnings : bandeau du secteur (site, secteur, voies regroupées) ; Warn : un
	// avertissement touche le secteur. Absents sans avertissement.
	Warnings []WarnItem `json:"warnings,omitempty"`
	Warn     bool       `json:"warn,omitempty"`
	// Overview, Parts : sous-secteurs (model.Sector.Parts) ; Parts vide = secteur d'un seul tenant.
	// Overview : identifiants des photos de la vue d'ensemble.
	Overview []string     `json:"overview,omitempty"`
	Parts    []SectorPart `json:"parts,omitempty"`
}

// SectorPart : un sous-secteur, sa vue (ses photos) et ses voies (indices dans Sector.Routes).
// Warnings : avertissements de ses voies seulement (ceux du site et du secteur sont sur la vue
// d'ensemble, une fois).
type SectorPart struct {
	Name     string     `json:"name"`
	Photos   []string   `json:"photos"`
	Routes   []int      `json:"routes"`
	Warnings []WarnItem `json:"warnings"`
}

// HistBar : voies d'une bande.
type HistBar struct {
	Band  string `json:"band"`
	Color string `json:"color"`
	Text  string `json:"text"` // couleur lisible sur Color
	Count int    `json:"count"`
}

// Photo avec ses tracés.
type Photo struct {
	// pixels, label : largeur du fichier d'origine et nom de la photo pour l'auteur (lowPhotos) ; pas dans data.json.
	pixels  int
	label   string
	ID      string `json:"id"`
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	NoTitle bool   `json:"no_title"`
	// Overlay : full | lines | badges | none (ce que le gabarit dessine sur la photo).
	Overlay string `json:"overlay"`
	// NumSize : overlay lines, corps des numéros écrits seuls, en fraction de la largeur de la photo.
	NumSize float64 `json:"num_size,omitempty"`
	// Side : côté de la photo à côté de sa liste (left | right ; vide : au choix de la mise en page).
	Side string `json:"side"`
	// TextScale : facteurs effectifs (thème × photo) de la taille des cotations,
	// des noms et des pastilles ; 1 = taille de base. Le gabarit applique le
	// facteur après les bornes min/max de la taille de base.
	TextScale TextScale `json:"text_scale"`
	Lines     []Line    `json:"lines"`
	// Profile : profil de la paroi sous la photo (disposition legend), voir render.Profile.
	Profile []render.ProfileBar `json:"profile,omitempty"`
	// Annots : annotations libres de la photo (leur légende est dans Data.Legend).
	Annots []Annot `json:"annots"`
	// Zones : sous-secteurs zoomés sur cette photo de la vue d'ensemble (cadre et nom).
	Zones []PhotoZone `json:"zones,omitempty"`
}

// PhotoZone : un sous-secteur sur la vue d'ensemble ; Rect : [x, y, w, h] en fractions de la photo.
type PhotoZone struct {
	Name string     `json:"name"`
	Rect [4]float64 `json:"rect"`
}

// TextScale : facteurs de taille du texte d'une photo.
type TextScale struct {
	Grade float64 `json:"grade"`
	Name  float64 `json:"name"`
	Badge float64 `json:"badge"`
}

// Illustration décorative.
type Illustration struct {
	File    string `json:"file"`
	Width   int    `json:"w"`
	Height  int    `json:"h"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	// Place : auto | page (model.Illustration.EffPlace) ; Route : numéro de la voie après laquelle
	// l'illustration s'insère dans la liste (vide : aucune) ; Frac : largeur voulue dans le fil de la
	// liste, en fraction de la largeur utile (model.Illustration.EffWidth / 100) ; 0 : largeur d'une
	// colonne de la liste.
	Place string  `json:"place"`
	Route string  `json:"route"`
	Frac  float64 `json:"width"`
	// Side : left | right (model.Illustration.EffSide) : côté de l'image quand la liste l'habille.
	Side string `json:"side"`
}

// Relay : un relais (position normalisée) et son type (internal/belay).
type Relay struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Type string  `json:"type"`
}

// Line : tracé d'une voie (coordonnées normalisées ; segments = c1x c1y c2x c2y x y).
type Line struct {
	Num    string `json:"num"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Dotted bool   `json:"dotted"`
	// Width : facteur d'épaisseur du trait ; Dash : solid | dotted | dashed ; Halo : liseré
	// auto | none | #rrggbb (render.EffLineStyle).
	Width float64      `json:"width"`
	Dash  string       `json:"dash"`
	Halo  string       `json:"halo"`
	Start [2]float64   `json:"start"`
	Segs  [][6]float64 `json:"segs"`
	// Starts : autres départs de la voie (même forme qu'un morceau : couleur, départ, segments).
	Starts []Piece    `json:"starts,omitempty"`
	Relays []Relay    `json:"relays"`
	Label  [2]float64 `json:"label"`
	// NumPos : overlay lines, centre du numéro écrit seul, liseré blanc (render.PlaceNums).
	NumPos *[2]float64 `json:"num_pos,omitempty"`
	// Border : voie d'un secteur voisin, tracée à titre indicatif (tirets, sans cotation).
	Border bool `json:"border,omitempty"`
	// Recalls : étiquettes de rappel posées sur le tracé (même pastille que label).
	Recalls [][2]float64 `json:"recalls,omitempty"`
	// BadgeEasy, BadgeHard : grande voie à plusieurs tranches de couleur : liseré de la
	// pastille en dégradé, de la longueur la plus facile (en bas) à la plus dure (en haut).
	BadgeEasy string `json:"badge_easy,omitempty"`
	BadgeHard string `json:"badge_hard,omitempty"`
	// LeaderFrom : la pastille est écartée de son pied ; un trait de rappel part de ce point.
	LeaderFrom *[2]float64 `json:"leader_from,omitempty"`
	Grade      string      `json:"grade"`
	GradePos   [2]float64  `json:"grade_pos"`
	// Nom écrit le long du tracé : texte, ligne de base (polyligne normalisée,
	// dans le sens de lecture) et corps en fraction de la largeur de la photo.
	// Absents : pas de nom. name_size est le corps de base (réduction automatique
	// comprise, sans le facteur utilisateur), name_factor le facteur thème ×
	// photo × voie à appliquer ensuite.
	NameText   string       `json:"name_text,omitempty"`
	NamePath   [][2]float64 `json:"name_path,omitempty"`
	NameSize   float64      `json:"name_size,omitempty"`
	NameFactor float64      `json:"name_factor,omitempty"`
	// Warn : la voie porte son propre avertissement (celui du secteur
	// ou du site a son bandeau) ; WarnSide : côté de la pastille où poser le sens interdit.
	Warn     bool   `json:"warn,omitempty"`
	WarnSide string `json:"warn_side,omitempty"`
	// WarnOwn : la voie porte son propre avertissement (liseré rouge du tracé).
	WarnOwn bool `json:"warn_own,omitempty"`
	// Closed : voie fermée : tracé gris en tirets, pastille barrée d'une croix.
	Closed bool `json:"closed,omitempty"`
	// PitchLabels : étiquettes des longueurs d'une grande voie (absentes sinon).
	PitchLabels []PitchLabel `json:"pitch_labels,omitempty"`
	// Pieces : une grande voie dessinée en morceaux entre relais, chacun à la
	// couleur de sa cotation (absents : trait d'une seule couleur, Color) ; la voie
	// reçoit alors le halo (PitchHalo).
	Pieces []Piece `json:"pieces,omitempty"`
	// Shared : tronçons communs avec une voie d'une autre couleur (départ ou arrivée
	// commune, render.CommonPart.Mixed), repassés en tirets de la couleur de la voie,
	// alternés avec ceux de la référence ; absents sinon.
	Shared []Piece `json:"shared,omitempty"`
	// Fade : cotation à cheval sur deux niveaux (absent sinon).
	Fade *Fade `json:"fade,omitempty"`
}

// Fade : dégradé d'un tracé à cheval sur deux niveaux (render.Fade) : sa couleur jusqu'à a, color à partir de b.
type Fade struct {
	Color      string  `json:"color"`
	Horizontal bool    `json:"horizontal,omitempty"`
	A          float64 `json:"a"`
	B          float64 `json:"b"`
}

// Piece : un morceau du tracé d'une grande voie (même forme que Line.Start/Segs).
type Piece struct {
	Color string       `json:"color"`
	Fade  *Fade        `json:"fade,omitempty"`
	Start [2]float64   `json:"start"`
	Segs  [][6]float64 `json:"segs"`
}

// Route voie ; Desc est du balisage Typst (Markdown converti), le reste du texte brut.
type Route struct {
	Num     string `json:"num"`
	Name    string `json:"name"`
	Grade   string `json:"grade"`
	Band    string `json:"band"`
	Color   string `json:"color"`
	Text    string `json:"text"`
	Desc    string `json:"desc"`
	Openers string `json:"openers"`
	Meta    string `json:"meta"`
	Status  string `json:"status"`
	// Warn : la voie porte son propre avertissement (symbole) ; WarnText : son avertissement propre (balisage Typst). Absents sinon.
	Warn     bool   `json:"warn,omitempty"`
	WarnText string `json:"warn_text,omitempty"`
	// Pitches : tableau des longueurs d'une grande voie (au moins deux), absent
	// sinon.
	Pitches []PitchRow `json:"pitches,omitempty"`
	// Photos : photos du secteur sur lesquelles la voie est tracée (2 points au moins), dans
	// l'ordre de ses tracés ; toujours une liste (mise en page « each »).
	Photos []string `json:"photos"`
	GradeTo
}

// PitchRow : une longueur d'une grande voie. N : « L1 » ; Length en mètres et
// Bolts en dégaines (0 : non renseigné) ; Name texte brut, Desc balisage Typst.
type PitchRow struct {
	N      string `json:"n"`
	Grade  string `json:"grade"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Length int    `json:"length,omitempty"`
	Bolts  int    `json:"bolts,omitempty"`
	Name   string `json:"name,omitempty"`
	Desc   string `json:"desc,omitempty"`
	GradeTo
}

// GradeTo : fond et texte de la seconde moitié d'une cotation à cheval sur deux niveaux (« 8c+/9a »), dont l'étiquette
// est en deux couleurs ; absents sinon.
type GradeTo struct {
	ColorTo string `json:"color_to,omitempty"`
	TextTo  string `json:"text_to,omitempty"`
}

func gradeTo(rc *render.Context, g grade.Grade) GradeTo {
	if g.BandTo == "" {
		return GradeTo{}
	}
	return GradeTo{rc.Theme.BandColor(g.BandTo), rc.Theme.BandText(g.BandTo)}
}

// PitchLabel : étiquette « L1 » + cotation de la longueur posée sur la photo
// (centre normalisé), à la couleur de cette cotation (Color ; celle de la voie si
// la longueur n'a pas de cotation, Grade vide).
type PitchLabel struct {
	Text  string `json:"text"`
	Grade string `json:"grade,omitempty"`
	Color string `json:"color"`
	// ColorTo : couleur de la seconde moitié d'une cotation à cheval sur deux niveaux (absente sinon).
	ColorTo string  `json:"color_to,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

// IndexEntry : ligne de l'index alphabétique.
type IndexEntry struct {
	Name   string `json:"name"`
	Num    string `json:"num"`
	Grade  string `json:"grade"`
	Color  string `json:"color"`
	Text   string `json:"text"`
	Sector string `json:"sector"`
	Slug   string `json:"slug"`
	// Site, Key : voir Sector (topo à plusieurs sites seulement).
	Site string `json:"site,omitempty"`
	Key  string `json:"key,omitempty"`
	// Warn : voie concernée par un avertissement.
	Warn bool `json:"warn,omitempty"`
	GradeTo
}
