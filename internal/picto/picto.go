// Package picto définit les pictogrammes que l'on pose librement sur une photo
// de secteur ou un panorama (escalade interdite, faune protégée, chute de
// pierres…) : identifiants, libellés de légende et dessins vectoriels (boîte
// 24 × 24). Dessins propres au projet, dans l'esprit des panneaux routiers,
// sans reprendre de panneau officiel. Le site les pose par <use href="#pic-…"> ;
// le PDF reçoit le SVG autonome de chacun (Typst lit le SVG).
package picto

import (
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
)

// Type : un pictogramme et ses libellés de légende.
type Type struct {
	ID string
	FR string
	EN string
}

var types = []Type{
	{Interdit, "Escalade interdite", "No climbing"},
	{Faune, "Faune protégée", "Protected wildlife"},
	{ChutePierres, "Chute de pierres", "Falling rocks"},
	{Danger, "Danger", "Danger"},
	{Info, "Information", "Information"},
	{Eau, "Point d'eau", "Water"},
	{Parking, "Parking", "Parking"},
	{Acces, "Accès", "Access"},
	{Descente, "Descente", "Descent"},
	{Instable, "Rocher instable", "Loose rock"},
	{Abri, "Abri", "Shelter"},
	{Vue, "Point de vue", "Viewpoint"},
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

// Label renvoie le libellé de légende de id (français pour « fr », anglais sinon).
func Label(id, lang string) string {
	for _, t := range types {
		if t.ID == id {
			if lang == "fr" {
				return t.FR
			}
			return t.EN
		}
	}
	return id
}

const (
	red   = "#d40000"
	blue  = "#1565c0"
	green = "#2e7d32"
	ink   = "#111111"
	white = "#ffffff"
)

const triangle = `<path d="M12 2.2L22.6 20.6H1.4Z" fill="` + white + `" stroke="` + red + `" stroke-width="2.4" stroke-linejoin="round"/>`

// inner : contenu SVG de chaque pictogramme (attributs de présentation seulement).
var inner = map[string]string{
	Interdit: `<circle cx="12" cy="12" r="10.4" fill="` + white + `" stroke="` + red + `" stroke-width="2.8"/>` +
		`<circle cx="13" cy="6.4" r="1.7" fill="` + ink + `"/>` +
		`<path d="M12.4 9L11.2 14.2M12.2 10L9 7.2M12.2 10L15.8 8.6M11.2 14.2L8.4 17.6M11.2 14.2L14.4 16.6" fill="none" stroke="` + ink +
		`" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M4.8 4.8L19.2 19.2" stroke="` + red + `" stroke-width="2.8"/>`,
	Faune: `<circle cx="12" cy="12" r="10.6" fill="` + green + `"/>` +
		`<path d="M3.8 10.4C6.6 8.6 9.2 9 12 12C14.8 9 17.4 8.6 20.2 10.4C17.6 10.6 15 12 12 15.6C9 12 6.4 10.6 3.8 10.4Z" fill="` + white + `"/>`,
	ChutePierres: triangle +
		`<path d="M6.2 18.6L8.6 8.4" stroke="` + ink + `" stroke-width="1.8" stroke-linecap="round"/>` +
		`<circle cx="12" cy="10.2" r="1.6" fill="` + ink + `"/><circle cx="14.4" cy="14" r="1.9" fill="` + ink + `"/><circle cx="11.2" cy="17.4" r="1.5" fill="` + ink + `"/>`,
	Danger: triangle +
		`<path d="M12 8.2V14.2" stroke="` + ink + `" stroke-width="2.4" stroke-linecap="round"/><circle cx="12" cy="17.4" r="1.4" fill="` + ink + `"/>`,
	Info: `<circle cx="12" cy="12" r="10.6" fill="` + blue + `"/>` +
		`<circle cx="12" cy="6.8" r="1.6" fill="` + white + `"/><path d="M12 10.4V17.6" stroke="` + white + `" stroke-width="2.8" stroke-linecap="round"/>`,
	Eau: `<circle cx="12" cy="12" r="10.6" fill="` + blue + `"/>` +
		`<path d="M12 4.6C14.8 8.4 17 10.8 17 13.6A5 5 0 0 1 7 13.6C7 10.8 9.2 8.4 12 4.6Z" fill="` + white + `"/>`,
	Acces: `<circle cx="12" cy="12" r="10.6" fill="` + green + `"/>` +
		`<path d="M6 12H17M12.6 7.2L17.4 12L12.6 16.8" fill="none" stroke="` + white + `" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"/>`,
	Descente: `<circle cx="12" cy="12" r="10.6" fill="` + blue + `"/>` +
		`<path d="M12 5.6V17.2M7.4 12.8L12 17.4L16.6 12.8" fill="none" stroke="` + white + `" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"/>` +
		`<path d="M5.4 19.4H18.6" stroke="` + white + `" stroke-width="1.6" stroke-linecap="round"/>`,
	Instable: triangle +
		`<path d="M6.4 18.2L8.6 13.6L12.2 12.4L15.8 14.2L17.6 18.2Z" fill="` + ink + `"/>` +
		`<path d="M11.4 12.6L12.6 15.2L11.6 18" fill="none" stroke="` + white + `" stroke-width="1.2" stroke-linejoin="round"/>`,
	Abri: `<rect x="1.6" y="1.6" width="20.8" height="20.8" rx="3.4" fill="` + blue + `"/>` +
		`<path d="M4.6 12.4L12 5.4L19.4 12.4M7 10.6V18.4H17V10.6" fill="none" stroke="` + white + `" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>`,
	Vue: `<circle cx="12" cy="12" r="10.6" fill="` + blue + `"/>` +
		`<path d="M3.8 12C6 8.2 8.8 6.6 12 6.6S18 8.2 20.2 12C18 15.8 15.2 17.4 12 17.4S6 15.8 3.8 12Z" fill="` + white + `"/>` +
		`<circle cx="12" cy="12" r="3" fill="` + blue + `"/>`,
	Parking: `<rect x="1.6" y="1.6" width="20.8" height="20.8" rx="3.4" fill="` + blue + `"/>` +
		`<path d="M9 18.4V5.6H13.2A3.7 3.7 0 0 1 13.2 13H9" fill="none" stroke="` + white + `" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"/>`,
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
