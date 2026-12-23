package i18n

import (
	"html"
	"regexp"
	"strings"
)

// Pages HTML statiques : une balise marquée data-t a son texte traduit (le texte qui la
// suit jusqu'à la balise suivante) ; data-t-title, data-t-placeholder, data-t-aria-label…
// traduisent la valeur de l'attribut nommé. <html lang="fr"> prend la langue.
var (
	htmlTag  = regexp.MustCompile(`<[a-zA-Z][^<>]*\bdata-t[^<>]*>([^<]*)`)
	htmlAttr = regexp.MustCompile(`([a-zA-Z][\w-]*)(?:="([^"]*)")?`)
	htmlLang = regexp.MustCompile(`<html lang="fr"`)
)

type htmlMark struct {
	attr string // "" : le texte
	key  string // texte normalisé (espaces réduits, entités décodées)
}

func htmlMarks(tag, text string) []htmlMark {
	attrs := map[string]string{}
	var out []htmlMark
	var names []string
	for _, a := range htmlAttr.FindAllStringSubmatch(tag[1:], -1) {
		attrs[a[1]] = a[2]
		if a[1] == "data-t" {
			names = append(names, "")
		} else if x, ok := strings.CutPrefix(a[1], "data-t-"); ok {
			names = append(names, x)
		}
	}
	for _, n := range names {
		v := text
		if n != "" {
			v = attrs[n]
		}
		if k := normKey(v); k != "" {
			out = append(out, htmlMark{n, k})
		}
	}
	return out
}

func normKey(v string) string { return strings.Join(strings.Fields(html.UnescapeString(v)), " ") }

// HTMLKeys : les textes à traduire d'une page HTML (pour la recherche des clés).
func HTMLKeys(src string) []string {
	var out []string
	for _, m := range htmlTag.FindAllStringSubmatchIndex(src, -1) {
		for _, mk := range htmlMarks(src[m[0]:m[2]], src[m[2]:m[3]]) {
			out = append(out, mk.key)
		}
	}
	return out
}

// TranslateHTML : la page dans lang (voir HTMLKeys) ; telle quelle en français.
func TranslateHTML(src, lang string) string {
	if lang == Default || !Supported(lang) {
		return src
	}
	src = htmlLang.ReplaceAllString(src, `<html lang="`+lang+`"`)
	return htmlTag.ReplaceAllStringFunc(src, func(m string) string {
		end := strings.IndexByte(m, '>') + 1
		tag, text := m[:end], m[end:]
		for _, mk := range htmlMarks(tag, text) {
			tr := html.EscapeString(T(lang, mk.key))
			if mk.attr == "" {
				lead := text[:len(text)-len(strings.TrimLeft(text, " \t\n"))]
				trail := text[len(strings.TrimRight(text, " \t\n")):]
				text = lead + tr + trail
				continue
			}
			tag = replaceAttr(tag, mk.attr, tr)
		}
		return tag + text
	})
}

func replaceAttr(tag, name, val string) string {
	re := regexp.MustCompile(`(\s` + regexp.QuoteMeta(name) + `=")[^"]*(")`)
	return re.ReplaceAllString(tag, "${1}"+strings.ReplaceAll(val, "$", "$$")+"${2}")
}
