// Package belay définit les types de relais d'une voie (relais simple,
// moulinette, rappel…) : identifiants, libellés de légende et symboles
// vectoriels. Le site et l'éditeur dessinent les mêmes symboles (SVG généré
// ici) ; le gabarit Typst du PDF les redessine avec des formes natives, à la
// même géométrie (boîte 24 × 24).
package belay

import (
	"slices"
	"strings"
)

// Default : type de relais quand ni la voie ni le thème n'en choisissent un.
const Default = "relais"

// Identifiants des types.
const (
	Relais     = "relais"
	Moulinette = "moulinette"
	Rappel     = "rappel"
	Chaine     = "chaine"
	NonRelie   = "non_relie"
	Arbre      = "arbre"
	Sommet     = "sommet"
	AEquiper   = "a_equiper"
	// Aucun : pas de relais dessiné ; le point reste une fin de longueur, le tracé continue.
	Aucun = "aucun"
)

// Type : un type de relais, avec ses libellés de légende.
type Type struct {
	ID string
	FR string
	EN string
}

// types dans l'ordre canonique (celui des légendes et des listes de choix).
var types = []Type{
	{Relais, "Relais", "Belay"},
	{Moulinette, "Moulinette", "Top rope"},
	{Rappel, "Rappel", "Abseil"},
	{Chaine, "Relais chaîné", "Chained belay"},
	{NonRelie, "Points non reliés", "Unlinked bolts"},
	{Arbre, "Arbre", "Tree"},
	{Sommet, "Sortie au sommet", "Top out"},
	{AEquiper, "Relais à équiper", "Belay to equip"},
	{Aucun, "Pas de relais", "No belay"},
}

// IDs renvoie les identifiants dans l'ordre canonique.
func IDs() []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = t.ID
	}
	return out
}

// Valid indique si id est un type connu.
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

// Un symbole est dessiné dans une boîte de 24 × 24 ; trait #222, fond blanc.
const (
	ink  = "#222222"
	fill = "#ffffff"
)

const ring = `<circle cx="12" cy="12" r="10" fill="` + fill + `" stroke="` + ink + `" stroke-width="2.2"/>`

// inner : contenu SVG de chaque symbole (attributs de présentation seulement :
// aucune feuille de style, donc rien à autoriser côté CSP).
var inner = map[string]string{
	Relais: ring,
	Moulinette: ring + `<path d="M12 6.5V17M7.8 12.8L12 17L16.2 12.8" fill="none" stroke="` + ink +
		`" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
	Rappel: ring + `<path d="M9.2 17.5V6.5H13.2A3.1 3.1 0 0 1 13.2 12.7H9.2M13 12.7L15.6 17.5" fill="none" stroke="` + ink +
		`" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>`,
	Chaine: `<circle cx="12" cy="12" r="10" fill="` + ink + `" stroke="` + ink + `" stroke-width="2.2"/>` +
		`<circle cx="12" cy="12" r="4.8" fill="none" stroke="` + fill + `" stroke-width="2.2"/>`,
	NonRelie: `<circle cx="6.6" cy="12" r="3.8" fill="` + fill + `" stroke="` + ink + `" stroke-width="2.2"/>` +
		`<circle cx="17.4" cy="12" r="3.8" fill="` + fill + `" stroke="` + ink + `" stroke-width="2.2"/>`,
	Arbre: `<path d="M12 1.8L17.4 9.6H14.6L20 17.6H4L9.4 9.6H6.6Z" fill="` + fill + `" stroke="` + ink +
		`" stroke-width="2" stroke-linejoin="round"/><rect x="10.4" y="17.6" width="3.2" height="4.6" fill="` + ink + `"/>`,
	Sommet: `<path d="M12 3L21.4 20.4H2.6Z" fill="` + fill + `" stroke="` + ink +
		`" stroke-width="2.2" stroke-linejoin="round"/>`,
	AEquiper: `<circle cx="12" cy="12" r="10" fill="` + fill + `" stroke="` + ink +
		`" stroke-width="2.2" stroke-dasharray="3.6 2.9"/>`,
	Aucun: "", // symbole vide : rien n'est dessiné
}

// Drawn indique si le type id se dessine (tous sauf Aucun) : un relais « pas de
// relais » n'a ni symbole ni ligne de légende.
func Drawn(id string) bool { return id != Aucun }

// SymbolID est l'identifiant du <symbol> de id dans un sprite.
func SymbolID(id string) string { return "bel-" + id }

// Symbols renvoie des éléments <symbol> (viewBox 24 × 24) pour les types ids
// (tous si ids est vide), à placer dans un <svg> : les symboles sont ensuite
// posés par <use href="#bel-<id>">. Les identifiants inconnus sont ignorés.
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

// SpriteSVG renvoie un document SVG autonome contenant tous les symboles
// (servi à l'éditeur, qui y renvoie par <use href="…/belays.svg#bel-<id>">).
func SpriteSVG() string {
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0">` + Symbols() + `</svg>` + "\n"
}
