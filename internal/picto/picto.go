// Package picto définit les pictogrammes que l'on pose librement sur une photo
// de secteur ou un panorama (escalade interdite, faune protégée, chute de
// pierres…) et les petits dessins du terrain (arbres, blocs, échelle…) :
// identifiants, libellés de légende et dessins vectoriels (boîte 24 × 24,
// art.go). Dessins propres au projet, dans l'esprit des panneaux, sans en
// reprendre d'officiel. Le site les pose par <use href="#pic-…"> ;
// le PDF reçoit le SVG autonome de chacun (Typst lit le SVG).
package picto

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"slices"
	"strings"
)

// Identifiants.
const (
	Interdit     = "interdit"
	Faune        = "faune"
	ChutePierres = "chute_pierres"
	Danger       = "danger"
	Info         = "info"
	Eau          = "eau"
	Parking      = "parking"
	Acces        = "acces"
	Descente     = "descente"
	Instable     = "instable"
	Abri         = "abri"
	Vue          = "vue"
	Passage      = "passage_interdit"
	Secours      = "secours"
	Bivouac      = "bivouac"
	Soleil       = "soleil"
	// terrain
	Sapin     = "sapin"
	Feuillu   = "feuillu"
	ArbreMort = "arbre_mort"
	Buisson   = "buisson"
	Herbe     = "herbe"
	Bloc      = "bloc"
	Eboulis   = "eboulis"
	Grotte    = "grotte"
	Cairn     = "cairn"
	Echelle   = "echelle"
	Corde     = "corde_fixe"
	Grimpeur  = "grimpeur"
)

// Type : un pictogramme et ses libellés de légende.
type Type struct {
	ID string
	FR string // libellé de légende (clé du catalogue)
	// Land : dessin du terrain (arbre, bloc, échelle…), pas un panneau.
	Land bool
	// Plain : se comprend sans légende (un arbre est un arbre) : il n'y entre pas.
	Plain bool
}

var types = []Type{
	{ID: Interdit, FR: i18n.K("Escalade interdite")},
	{ID: Faune, FR: i18n.K("Faune protégée")},
	{ID: ChutePierres, FR: i18n.K("Chute de pierres")},
	{ID: Danger, FR: i18n.K("Danger")},
	{ID: Info, FR: i18n.K("Information")},
	{ID: Eau, FR: i18n.K("Point d'eau")},
	{ID: Parking, FR: i18n.K("Parking")},
	{ID: Acces, FR: i18n.K("Accès")},
	{ID: Descente, FR: i18n.K("Descente")},
	{ID: Instable, FR: i18n.K("Rocher instable")},
	{ID: Abri, FR: i18n.K("Abri")},
	{ID: Vue, FR: i18n.K("Point de vue")},
	{ID: Passage, FR: i18n.K("Passage interdit")},
	{ID: Secours, FR: i18n.K("Point de secours")},
	{ID: Bivouac, FR: i18n.K("Bivouac")},
	{ID: Soleil, FR: i18n.K("Plein soleil")},
	{ID: Sapin, FR: i18n.K("Sapin"), Land: true, Plain: true},
	{ID: Feuillu, FR: i18n.K("Arbre"), Land: true, Plain: true},
	{ID: ArbreMort, FR: i18n.K("Arbre mort"), Land: true, Plain: true},
	{ID: Buisson, FR: i18n.K("Buisson"), Land: true, Plain: true},
	{ID: Herbe, FR: i18n.K("Herbe"), Land: true, Plain: true},
	{ID: Bloc, FR: i18n.K("Bloc"), Land: true, Plain: true},
	{ID: Eboulis, FR: i18n.K("Éboulis"), Land: true, Plain: true},
	{ID: Grotte, FR: i18n.K("Grotte"), Land: true},
	{ID: Cairn, FR: i18n.K("Cairn"), Land: true},
	{ID: Echelle, FR: i18n.K("Échelle"), Land: true},
	{ID: Corde, FR: i18n.K("Corde fixe"), Land: true},
	{ID: Grimpeur, FR: i18n.K("Grimpeur"), Land: true, Plain: true},
}

// Types renvoie les pictogrammes dans l'ordre canonique.
func Types() []Type { return slices.Clone(types) }

// IDs renvoie les identifiants dans l'ordre canonique.
func IDs() []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = t.ID
	}
	return out
}

// Valid indique si id est un pictogramme connu.
func Valid(id string) bool {
	return slices.ContainsFunc(types, func(t Type) bool { return t.ID == id })
}

// Plain indique un dessin qui se comprend seul et n'entre pas dans la légende.
func Plain(id string) bool {
	return slices.ContainsFunc(types, func(t Type) bool { return t.ID == id && t.Plain })
}

// Label renvoie le libellé de légende de id dans lang.
func Label(id, lang string) string {
	for _, t := range types {
		if t.ID == id {
			return i18n.T(lang, t.FR)
		}
	}
	return id
}

// SymbolID est l'identifiant du <symbol> de id dans un sprite.
func SymbolID(id string) string { return "pic-" + id }

// Symbols renvoie des éléments <symbol> (viewBox 24 × 24) pour ids (tous si
// vide). Les identifiants inconnus sont ignorés.
func Symbols(ids ...string) string {
	if len(ids) == 0 {
		ids = IDs()
	}
	var b strings.Builder
	for _, id := range ids {
		in, ok := inner[id]
		if !ok {
			continue
		}
		b.WriteString(`<symbol id="` + SymbolID(id) + `" viewBox="0 0 24 24">` + in + `</symbol>`)
	}
	return b.String()
}

// SVG renvoie le document SVG autonome du pictogramme id ("" si inconnu).
func SVG(id string) string {
	in, ok := inner[id]
	if !ok {
		return ""
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">` + in + `</svg>`
}

// SpriteSVG renvoie un document SVG contenant tous les symboles (éditeur).
func SpriteSVG() string {
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0">` + Symbols() + `</svg>` + "\n"
}
