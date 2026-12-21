package grade

import (
	"regexp"
	"strings"
)

func init() {
	register(converted{name: "uiaa", table: uiaaTable, norm: uiaaNorm})
	register(converted{name: "yds", table: ydsTable, norm: ydsNorm})
	register(font{})
}

// converted : système converti vers l'échelle française par une table
// d'équivalence approximative, ce qui fournit rang et bande.
type converted struct {
	name  string
	table map[string]string
	norm  func(string) string
}

func (c converted) Name() string    { return c.name }
func (c converted) Bands() []string { return french{}.Bands() }
func (c converted) Parse(s string) (Grade, bool) {
	if isUnknownText(s) {
		return unknown(s), true
	}
	first, _, _ := strings.Cut(strings.TrimSpace(s), "/")
	fr, ok := c.table[c.norm(first)]
	if !ok {
		return unknown(s), false
	}
	rank, band, _ := frenchRank(fr)
	return Grade{Raw: s, Rank: rank, Band: band}, true
}

var romanPrefixes = [][2]string{{"XI", "11"}, {"IX", "9"}, {"VIII", "8"}, {"VII", "7"}, {"VI", "6"}, {"IV", "4"}, {"III", "3"}, {"II", "2"}, {"X", "10"}, {"V", "5"}}

func uiaaNorm(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	for _, p := range romanPrefixes {
		if strings.HasPrefix(s, p[0]) {
			return p[1] + s[len(p[0]):]
		}
	}
	return s
}

var uiaaTable = map[string]string{
	"3": "3a", "4": "4a", "5-": "4c", "5": "5a", "5+": "5b", "6-": "5c", "6": "6a", "6+": "6a+",
	"7-": "6b", "7": "6c", "7+": "7a", "8-": "7a+", "8": "7b", "8+": "7c", "9-": "7c+",
	"9": "8a", "9+": "8b", "10-": "8b+", "10": "8c", "10+": "8c+", "11-": "9a",
}

func ydsNorm(s string) string { return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(s, "5."))) }

var ydsTable = map[string]string{
	"6": "4a", "7": "4c", "8": "5a", "9": "5b", "10a": "5c", "10b": "6a", "10c": "6a+",
	"10d": "6b", "11a": "6b+", "11b": "6c", "11c": "6c+", "11d": "7a", "12a": "7a+",
	"12b": "7b", "12c": "7b+", "12d": "7c", "13a": "7c+", "13b": "8a", "13c": "8a+",
	"13d": "8b", "14a": "8b+", "14b": "8c", "14c": "8c+", "14d": "9a",
}

// font : bloc, "6A+", "7b"…
type font struct{}

// fontRe : le chiffre reste dans les bandes (Bands, 3 à 9).
var fontRe = regexp.MustCompile(`^([3-9])([abc])?(\+)?$`)

func (font) Name() string    { return "font" }
func (font) Bands() []string { return []string{"3", "4", "5", "6", "7", "8", "9"} }
func (font) Parse(s string) (Grade, bool) {
	if isUnknownText(s) {
		return unknown(s), true
	}
	m := fontRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return unknown(s), false
	}
	rank, band, _ := frenchRank(m[0])
	return Grade{Raw: s, Rank: rank, Band: band}, true
}
