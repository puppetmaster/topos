package model

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// OpenerCredits liste les ouvreurs pour les crédits (PDF, site), triés par nombre de
// voies décroissant : les variantes d'un même nom sont regroupées (voir
// ConsolidateNames). Les fiches des voies, elles, gardent l'écriture des données.
func (t *Topo) OpenerCredits() []string {
	counts := map[string]int{}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	return ConsolidateNames(counts)
}

// accentFold : lettres accentuées latines ramenées à leur base (comparaison seulement).
var accentFold = func() map[rune]string {
	m := map[rune]string{'œ': "oe", 'æ': "ae", 'ß': "ss"}
	for base, list := range map[string]string{"a": "àáâãäåā", "c": "çć", "e": "èéêëē", "i": "ìíîïī", "n": "ñ", "o": "òóôõöøō", "u": "ùúûüū", "y": "ýÿ"} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()

var parenNote = regexp.MustCompile(`\s*\([^)]*\)`)

// openerKey : forme de comparaison d'un nom : sans précision entre parenthèses
// (« Jean-Yves Salin (août 2022) »), sans accents, casse, espaces ni ponctuation.
func openerKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(parenNote.ReplaceAllString(name, "")) {
		if f, ok := accentFold[r]; ok {
			b.WriteString(f)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// openerDisplay : nom affiché : sans la précision entre parenthèses, espaces normalisés.
func openerDisplay(name string) string {
	return strings.Join(strings.Fields(parenNote.ReplaceAllString(name, "")), " ")
}

// oneEdit : a et b ne diffèrent que d'une lettre (ajoutée, retirée ou changée).
func oneEdit(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	if len(ra)-len(rb) > 1 {
		return false
	}
	i := 0
	for i < len(rb) && ra[i] == rb[i] {
		i++
	}
	if len(ra) == len(rb) {
		return string(ra[i+1:]) == string(rb[i+1:])
	}
	return string(ra[i+1:]) == string(rb[i:])
}

// ConsolidateNames regroupe les variantes d'un même nom et renvoie un nom par
// personne, trié par nombre d'occurrences décroissant puis par nom :
//   - précisions entre parenthèses, accents, casse, espaces et ponctuation ignorés
//     (« J.B. Cappicot » = « J.B.Cappicot », « Gilles Déschamps » = « Gilles Deschamps ») ;
//   - une lettre d'écart sur un nom d'au moins 8 lettres (« JB Capicot ») ;
//   - une initiale (« P. Courtois ») ou un prénom seul (« Youri ») quand un seul nom
//     complet y correspond.
//
// Le nom affiché est l'écriture la plus fréquente du groupe. Un surnom ambigu
// (« Phi », « Max ») reste tel quel.
func ConsolidateNames(counts map[string]int) []string {
	groups := consolidate(counts)
	res := make([]string, len(groups))
	for i, g := range groups {
		res[i] = g.name
	}
	return res
}

// nameGroup : une personne (nom affiché) et toutes les écritures de son nom dans les données.
type nameGroup struct {
	name     string
	variants []string
}

// consolidate : voir ConsolidateNames.
func consolidate(counts map[string]int) []nameGroup {
	type group struct {
		key      string
		total    int
		spelling map[string]int
		variants []string
	}
	var groups []*group
	byKey := map[string]*group{}
	add := func(g *group, name string, n int) {
		g.total += n
		g.spelling[openerDisplay(name)] += n
		g.variants = append(g.variants, name)
	}
	// noms dans un ordre stable : les plus fréquents d'abord (ils donnent la clé du groupe)
	names := make([]string, 0, len(counts))
	for n := range counts {
		if openerKey(n) != "" {
			names = append(names, n)
		}
	}
	sortStrings(names, func(a, b string) bool {
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a < b
	})
	for _, n := range names {
		k := openerKey(n)
		g := byKey[k]
		if g == nil && len([]rune(k)) >= 8 {
			for _, o := range groups {
				if oneEdit(o.key, k) {
					g = o
					break
				}
			}
		}
		if g == nil {
			g = &group{key: k, spelling: map[string]int{}}
			groups = append(groups, g)
		}
		byKey[k] = g
		add(g, n, counts[n])
	}
	// initiale ou prénom seul : rattaché au seul nom complet qui y correspond
	display := func(g *group) string {
		best := ""
		for s, n := range g.spelling {
			if best == "" || n > g.spelling[best] || (n == g.spelling[best] && len(s) > len(best)) || (n == g.spelling[best] && len(s) == len(best) && s < best) {
				best = s
			}
		}
		return best
	}
	short := func(g *group) (first, last string, ok bool) {
		f := strings.Fields(display(g))
		switch {
		case len(f) == 1:
			return f[0], "", true
		case len(f) == 2 && strings.HasSuffix(f[0], ".") && len([]rune(f[0])) == 2:
			return strings.TrimSuffix(f[0], "."), f[1], true
		}
		return "", "", false
	}
	merged := map[*group]bool{}
	for _, g := range groups {
		first, last, ok := short(g)
		if !ok {
			continue
		}
		var match *group
		n := 0
		for _, o := range groups {
			if o == g || merged[o] {
				continue
			}
			f := strings.Fields(display(o))
			if len(f) < 2 {
				continue
			}
			ofirst := openerKey(f[0])
			olast := openerKey(strings.Join(f[1:], " "))
			if last == "" && ofirst == openerKey(first) ||
				last != "" && olast == openerKey(last) && strings.HasPrefix(ofirst, openerKey(first)) {
				match, n = o, n+1
			}
		}
		if n == 1 { // l'écriture courte n'est pas reprise : le nom complet s'affiche
			match.total += g.total
			match.variants = append(match.variants, g.variants...)
			merged[g] = true
		}
	}
	var out []*group
	for _, g := range groups {
		if !merged[g] {
			out = append(out, g)
		}
	}
	sortGroups := func(a, b *group) bool {
		if a.total != b.total {
			return a.total > b.total
		}
		return display(a) < display(b)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && sortGroups(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	res := make([]nameGroup, len(out))
	for i, g := range out {
		res[i] = nameGroup{name: display(g), variants: g.variants}
	}
	return res
}

// OpenerStat : ce qu'une personne a ouvert dans le topo.
type OpenerStat struct {
	Name            string
	Routes, Sectors int
	// Bands : voies par niveau, dans l'ordre de Histogram.
	Bands []BandCount
	// Easiest, Hardest : cotations extrêmes, telles qu'écrites ; vides sans voie cotée.
	Easiest, Hardest string
}

// OpenerStats : les ouvreurs de OpenerCredits avec leurs chiffres, par nombre de voies décroissant. Une voie ouverte à
// plusieurs compte pour chacun ; un projet n'est pas encore ouvert : il ne compte pas, et qui n'a que des projets n'y est pas.
func (t *Topo) OpenerStats() []OpenerStat {
	counts := map[string]int{}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	groups := consolidate(counts)
	who := map[string]int{}
	routes := make([][]*Route, len(groups))
	stats := make([]OpenerStat, len(groups))
	for i, g := range groups {
		stats[i].Name = g.name
		for _, v := range g.variants {
			who[v] = i
		}
	}
	for _, s := range t.AllSectors() {
		inSector := map[int]bool{}
		for _, r := range s.Routes {
			if r.IsProject() {
				continue
			}
			inRoute := map[int]bool{}
			for _, o := range r.Openers {
				i, ok := who[o]
				if !ok || inRoute[i] {
					continue
				}
				inRoute[i] = true
				routes[i] = append(routes[i], r)
				if !inSector[i] {
					inSector[i] = true
					stats[i].Sectors++
				}
			}
		}
	}
	for i := range stats {
		st := &stats[i]
		st.Routes = len(routes[i])
		st.Bands = t.Histogram(&Sector{Routes: routes[i]})
		var lo, hi *Route
		for _, r := range routes[i] {
			if r.Parsed.IsUnknown() {
				continue
			}
			if lo == nil || r.Parsed.Rank < lo.Parsed.Rank {
				lo = r
			}
			if hi == nil || r.Parsed.Rank > hi.Parsed.Rank {
				hi = r
			}
		}
		if lo != nil {
			st.Easiest, st.Hardest = lo.Parsed.Raw, hi.Parsed.Raw
		}
	}
	stats = slices.DeleteFunc(stats, func(o OpenerStat) bool { return o.Routes == 0 })
	slices.SortStableFunc(stats, func(a, b OpenerStat) int { return b.Routes - a.Routes })
	return stats
}
