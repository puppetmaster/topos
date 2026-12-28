// Package grade définit les systèmes de cotation : lecture d'une cotation,
// rang comparable entre voies et bande de couleur.
package grade

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"sort"
	"strings"
)

// Unknown est la bande des voies sans cotation lisible.
const Unknown = "?"

// Grade est une cotation interprétée.
type Grade struct {
	Raw  string // texte d'origine
	Rank int    // rang comparable (-1 si inconnu)
	Band string // bande de couleur ("3".."9", "?")
	// BandTo : bande de la seconde moitié d'une cotation double à cheval sur deux bandes
	// (« 8c+/9a » : "9") ; vide sinon.
	BandTo string
}

// bandTo : bande de la seconde moitié (hi, déjà lue) si elle est plus haute que band, vide sinon.
func bandTo(band, hi string) string {
	if hi > band {
		return hi
	}
	return ""
}

// IsUnknown indique une cotation absente ou "?".
func (g Grade) IsUnknown() bool { return g.Rank < 0 }

// System est un système de cotation.
type System interface {
	Name() string
	// Parse lit une cotation. "?" et "" donnent une cotation inconnue valide ;
	// une chaîne illisible donne ok=false.
	Parse(s string) (Grade, bool)
	// Bands liste les bandes dans l'ordre croissant (sans "?").
	Bands() []string
}

var systems = map[string]System{}

func register(s System) { systems[s.Name()] = s }

// Get renvoie le système demandé (défaut : french).
func Get(name string) (System, error) {
	if name == "" {
		name = "french"
	}
	s, ok := systems[strings.ToLower(name)]
	if !ok {
		return nil, i18n.Errorf("système de cotation inconnu %q (disponibles : %s)", name, strings.Join(Names(), ", "))
	}
	return s, nil
}

// Names liste les systèmes disponibles.
func Names() []string {
	var n []string
	for k := range systems {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func unknown(raw string) Grade { return Grade{Raw: raw, Rank: -1, Band: Unknown} }

func isUnknownText(s string) bool {
	switch strings.TrimSpace(s) {
	case "", "?", "??", "-":
		return true
	}
	return false
}
