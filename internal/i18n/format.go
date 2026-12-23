package i18n

import (
	"strconv"
	"strings"
)

var monthsFR = [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

// Month : le nom du mois m (1 à 12) dans lang, en minuscules (traduit par le catalogue).
func Month(lang string, m int) string {
	if m < 1 || m > 12 {
		return ""
	}
	return T(lang, monthsFR[m-1])
}

// MonthYear : « janvier 2026 », « January 2026 » ; s est une date AAAA-MM (ou AAAA-MM-JJ) ;
// rendue telle quelle si illisible. Majuscule initiale si capital.
func MonthYear(lang, s string, capital bool) string {
	parts := strings.Split(s, "-")
	if len(parts) < 2 {
		return s
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || m < 1 || m > 12 {
		return s
	}
	name := Month(lang, m)
	if capital || lang == "en" {
		name = upperFirst(name)
	}
	return name + " " + strconv.Itoa(y)
}

func upperFirst(s string) string {
	for i := range s {
		if i > 0 {
			return strings.ToUpper(s[:i]) + s[i:]
		}
	}
	return strings.ToUpper(s)
}

// Colon : les deux-points collés au mot qui précède : précédés d'une espace
// en français (« Approche : »), sans espace sinon (« Approach: »).
func Colon(lang string) string {
	if lang == "fr" {
		return " :"
	}
	return ":"
}

// Decimal : x avec au plus prec décimales et le séparateur décimal de lang.
func Decimal(lang string, x float64, prec int) string {
	s := strconv.FormatFloat(x, 'f', prec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if lang == "fr" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
