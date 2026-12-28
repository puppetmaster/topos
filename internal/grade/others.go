package grade

import (
	"regexp"
	"strings"
)

func init() {
	register(converted{name: "uiaa", table: uiaaTable, norm: uiaaNorm})
	register(converted{name: "yds", table: ydsTable, norm: ydsNorm, near: ydsNear})
	register(font{})
}

// converted : système converti vers l'échelle française par une table
// d'équivalence approximative, ce qui fournit rang et bande.
type converted struct {
	name  string
	table map[string]string
	norm  func(string) string
	near  func(string) (key string, shift int) // cotation absente de la table (nil : refusée)
}

func (c converted) Name() string    { return c.name }
func (c converted) Bands() []string { return french{}.Bands() }
func (c converted) Parse(s string) (Grade, bool) {
	if isUnknownText(s) {
		return unknown(s), true
	}
	first, rest, _ := strings.Cut(strings.TrimSpace(s), "/")
	fr, shift, ok := c.french(first)
	if !ok {
		return unknown(s), false
	}
	rank, band, _ := frenchRank(fr)
	hi := ""
	if alt, _, ok := c.french(c.secondHalf(first, rest)); ok {
		_, hi, _ = frenchRank(alt)
	}
	return Grade{Raw: s, Rank: rank + shift, Band: band, BandTo: bandTo(band, hi)}, true
}

// french : équivalent français d'une cotation simple, et petit écart de rang (near).
func (c converted) french(s string) (fr string, shift int, ok bool) {
	key := c.norm(strings.NewReplacer("−", "-", "–", "-").Replace(s))
	if c.near != nil {
		key, shift = c.near(key)
	}
	fr, ok = c.table[key]
	return fr, shift, ok
}

// secondHalf complète la seconde moitié d'une cotation double : « c/d » de « 5.11c/d » vaut « 5.11d », « + » de
// « 7/+ » vaut « 7+ ».
func (converted) secondHalf(first, rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" || !strings.Contains("abcd+-", strings.ToLower(rest)) || len(rest) > 1 {
		return rest
	}
	return strings.TrimRight(strings.TrimSpace(first), "abcdABCD+-−–") + rest
}

// romanPrefixes : le plus long d'abord (« VII » avant « VI », « IV » avant « I »).
var romanPrefixes = [][2]string{{"XII", "12"}, {"XI", "11"}, {"IX", "9"}, {"VIII", "8"}, {"VII", "7"}, {"VI", "6"}, {"IV", "4"},
	{"III", "3"}, {"II", "2"}, {"X", "10"}, {"V", "5"}, {"I", "1"}}

func uiaaNorm(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	for _, p := range romanPrefixes {
		if strings.HasPrefix(s, p[0]) {
			return p[1] + s[len(p[0]):]
		}
	}
	return s
}

// uiaaTable : I à XII+, chacun avec - et + à partir de III.
var uiaaTable = map[string]string{
	"1": "2", "2": "2b",
	"3-": "2c+", "3": "3a", "3+": "3b", "4-": "3c", "4": "4a", "4+": "4b",
	"5-": "4c", "5": "5a", "5+": "5b", "6-": "5c", "6": "6a", "6+": "6a+",
	"7-": "6b", "7": "6c", "7+": "7a", "8-": "7a+", "8": "7b", "8+": "7c", "9-": "7c+",
	"9": "8a", "9+": "8b", "10-": "8b+", "10": "8c", "10+": "8c+", "11-": "9a",
	"11": "9a+", "11+": "9b", "12-": "9b+", "12": "9c", "12+": "9c+",
}

func ydsNorm(s string) string { return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(s, "5."))) }

var ydsTable = map[string]string{
	"0": "2", "1": "2b", "2": "2c", "3": "3a", "4": "3b", "5": "3c",
	"6": "4a", "7": "4c", "8": "5a", "9": "5b", "10a": "5c", "10b": "6a", "10c": "6a+",
	"10d": "6b", "11a": "6b+", "11b": "6c", "11c": "6c+", "11d": "7a", "12a": "7a+",
	"12b": "7b", "12c": "7b+", "12d": "7c", "13a": "7c+", "13b": "8a", "13c": "8a+",
	"13d": "8b", "14a": "8b+", "14b": "8c", "14c": "8c+", "14d": "9a",
	"15a": "9a+", "15b": "9b", "15c": "9b+", "15d": "9c",
}

var ydsRe = regexp.MustCompile(`^(\d{1,2})([+-]?)$`)

// ydsNear : 5.0 à 5.15 sans lettre, avec - ou + au besoin. Rend la cotation de la table la plus proche et un petit
// écart de rang : 5.9- < 5.9 < 5.9+ ; 5.10a < 5.10- < 5.10b < 5.10 < 5.10c < 5.10+ < 5.10d.
func ydsNear(n string) (key string, shift int) {
	m := ydsRe.FindStringSubmatch(n)
	if m == nil {
		return n, 0
	}
	if len(m[1]) == 1 {
		return m[1], map[string]int{"-": -3, "+": 3}[m[2]]
	}
	return m[1] + map[string]string{"-": "a", "": "b", "+": "c"}[m[2]], 3
}

// font : bloc, "6A+", "7b", "6C/6C+"…
type font struct{}

// fontRe : 1 et 2 vont dans la première bande (Bands, 3 à 9), sans lettre.
var fontRe = regexp.MustCompile(`^([12]|[3-9][abc]?)\+?$`)

func (font) Name() string    { return "font" }
func (font) Bands() []string { return []string{"3", "4", "5", "6", "7", "8", "9"} }
func (font) Parse(s string) (Grade, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	if isUnknownText(t) {
		return unknown(s), true
	}
	first, rest, alt := strings.Cut(t, "/")
	first = strings.TrimSpace(first)
	if !fontRe.MatchString(first) || alt && !validAlt(first, rest) {
		return unknown(s), false
	}
	if first[0] <= '2' {
		rank := int(first[0]-'0') * 100
		if strings.HasSuffix(first, "+") {
			rank += 10
		}
		return Grade{Raw: s, Rank: rank, Band: "3"}, true
	}
	rank, band, _ := frenchRank(first)
	_, hi, _ := frenchRank(strings.TrimSpace(rest))
	return Grade{Raw: s, Rank: rank, Band: band, BandTo: bandTo(band, hi)}, true
}
