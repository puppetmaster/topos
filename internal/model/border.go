package model

import (
	"strings"
	"unicode"
)

// Border : voie d'un secteur voisin du même site, tracée à titre indicatif sur une
// photo de ce secteur (typiquement une voie à la frontière des deux). Elle reste
// décrite dans son secteur (nom, cotation, longueurs) : ici seul son tracé. Ni
// numérotée ni décrite dans ce secteur ; sa pastille porte l'abréviation du
// secteur voisin devant son numéro (« A12 », voir Sector.Short).
type Border struct {
	Sector string `yaml:"sector"` // slug du secteur voisin
	Route  string `yaml:"route"`  // numéro de la voie dans ce secteur
	Line   *Line  `yaml:"line,omitempty"`
}

// BorderRoute résout b : le secteur voisin et sa voie (nil, nil si l'un manque).
func (st *Site) BorderRoute(b *Border) (*Sector, *Route) {
	if st == nil || b == nil {
		return nil, nil
	}
	for _, s := range st.Sectors {
		if s.Slug == b.Sector {
			return s, s.RouteByNum(b.Route)
		}
	}
	return nil, nil
}

// MaxAbbr : longueur maximale de l'abréviation d'un secteur (en caractères).
const MaxAbbr = 4

// articles ignorés pour l'abréviation par défaut (« Le pilier » → P)
var abbrSkip = map[string]bool{"le": true, "la": true, "les": true, "l": true, "du": true, "de": true, "des": true, "d": true, "the": true}

// Short renvoie l'abréviation du secteur, écrite devant le numéro d'une de ses voies
// tracée dans un secteur voisin (Border) : Abbr, sinon l'initiale (majuscule) du
// premier mot significatif de son nom, sinon « ? ».
func (s *Sector) Short() string {
	if a := strings.TrimSpace(s.Abbr); a != "" {
		return a
	}
	words := strings.FieldsFunc(s.Name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if abbrSkip[strings.ToLower(w)] {
			continue
		}
		for _, r := range w {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
}
