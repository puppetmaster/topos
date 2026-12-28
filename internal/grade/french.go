package grade

import (
	"regexp"
	"strings"
)

func init() { register(french{}) }

// french : 2a … 9c, avec "+" et cotations composées ("6b+/c", "5c+/6a"). Le chiffre
// reste dans les bandes (Bands) : une cotation lue a toujours une bande de l'histogramme.
type french struct{}

func (french) Name() string    { return "french" }
func (french) Bands() []string { return []string{"2", "3", "4", "5", "6", "7", "8", "9"} }

var frenchRe = regexp.MustCompile(`^([2-9])([abc])?(\+)?$`)

// frenchRank : 6a=600, 6a+=610, 6b=620 … ; strictement croissant.
func frenchRank(s string) (rank int, band string, ok bool) {
	m := frenchRe.FindStringSubmatch(s)
	if m == nil {
		return 0, "", false
	}
	rank = int(m[1][0]-'0') * 100
	if m[2] != "" {
		rank += int(m[2][0]-'a') * 20
	}
	if m[3] != "" {
		rank += 10
	}
	return rank, m[1], true
}

func (french) Parse(s string) (Grade, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	if isUnknownText(t) {
		return unknown(s), true
	}
	first, rest, alt := strings.Cut(t, "/")
	first = strings.TrimSpace(first)
	rank, band, ok := frenchRank(first)
	if !ok || alt && !validAlt(first, rest) {
		return unknown(s), false
	}
	_, hi, _ := frenchRank(strings.TrimSpace(rest)) // « 6a/b », « 7a/+ » : même bande, rien à lire
	return Grade{Raw: s, Rank: rank, Band: band, BandTo: bandTo(band, hi)}, true
}

var altRe = regexp.MustCompile(`^[abc]\+?$`)

// validAlt : seconde moitié d'une cotation double : « c », « c+ », « 6a » ou le « + » implicite de « 7a/+ ».
func validAlt(first, rest string) bool {
	rest = strings.TrimSpace(rest)
	if rest == "+" {
		return strings.ContainsAny(first, "abc") && !strings.HasSuffix(first, "+")
	}
	_, _, ok := frenchRank(rest)
	return ok || altRe.MatchString(rest)
}
