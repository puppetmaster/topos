// Package mdtypst convertit un sous-ensemble de Markdown (paragraphes, listes à
// puces, titres, gras, italique, code, liens) en balisage Typst correctement
// échappé, destiné à être évalué par `eval(..., mode: "markup")`.
package mdtypst

import (
	"strings"
	"unicode"

	"github.com/puppetmaster/topos/internal/urlpolicy"
)

// guard termine une expression "#fonction[...]" pour que le texte qui suit
// (".", "(", "[") ne soit pas interprété comme un appel ou un accès de champ.
const guard = "/**/"

// Escape échappe un texte brut pour le mode balisage de Typst.
func Escape(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		switch r {
		case '\\', '#', '$', '*', '_', '@', '<', '>', '[', ']', '`', '~', '{', '}', '=', '"', '\'':
			if r == '"' || r == '\'' || r == '=' && i > 0 && rs[i-1] != '\n' {
				b.WriteRune(r) // guillemets droits : typographie intelligente de Typst ; "=" sans effet hors début de ligne
				continue
			}
			b.WriteByte('\\')
			b.WriteRune(r)
		case '/':
			if i+1 < len(rs) && (rs[i+1] == '/' || rs[i+1] == '*') || i > 0 && rs[i-1] == '*' {
				b.WriteString(`\/`) // évite les commentaires // et /*
			} else {
				b.WriteRune(r)
			}
		case '-', '+':
			// marqueurs de liste ou tirets "--" en début de texte
			if i == 0 || rs[i-1] == '\n' {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '\n':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// String produit une chaîne littérale Typst ("...") pour un code ou une URL.
func String(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r', '\t':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Inline convertit du Markdown "en ligne" (une seule ligne logique).
func Inline(md string) string {
	return convert(strings.Join(strings.Fields(md), " "))
}

// Blocks convertit du Markdown multi-paragraphes.
func Blocks(md string) string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	var out []string
	var para []string
	var list []string
	flushPara := func() {
		if len(para) > 0 {
			out = append(out, convert(strings.Join(strings.Fields(strings.Join(para, " ")), " ")))
			para = nil
		}
	}
	flushList := func() {
		if len(list) > 0 {
			out = append(out, strings.Join(list, "\n"))
			list = nil
		}
	}
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case t == "":
			flushPara()
			flushList()
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			flushPara()
			list = append(list, "- "+convert(strings.TrimSpace(t[2:])))
		case strings.HasPrefix(t, "#"):
			flushPara()
			flushList()
			n := len(t) - len(strings.TrimLeft(t, "#"))
			if n > 4 {
				n = 4
			}
			out = append(out, strings.Repeat("=", n+1)+" "+convert(strings.TrimSpace(t[n:])))
		default:
			flushList()
			para = append(para, t)
		}
	}
	flushPara()
	flushList()
	return strings.Join(out, "\n\n")
}

func isPunct(b byte) bool { return strings.IndexByte("\\`*_{}[]()#+-.!<>~|$@\"'/=", b) >= 0 }

func wordRune(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	r := []rune(s[i : i+1])[0]
	return unicode.IsLetter(r) || unicode.IsDigit(r) || s[i] >= 0x80
}

func convert(s string) string {
	var b strings.Builder
	n := len(s)
	atStart := true
	for i := 0; i < n; {
		c := s[i]
		start := atStart
		atStart = false
		switch {
		case c == '\\' && i+1 < n && isPunct(s[i+1]):
			if s[i+1] == '/' {
				b.WriteString(`\/`) // « \/\/ » ne doit pas redonner un commentaire //
			} else {
				b.WriteString(Escape(s[i+1 : i+2]))
			}
			i += 2
		case c == '`':
			if j := strings.IndexByte(s[i+1:], '`'); j >= 0 {
				b.WriteString("#raw(" + String(s[i+1:i+1+j]) + ")" + guard)
				i += j + 2
				continue
			}
			b.WriteString("\\`")
			i++
		case c == '[':
			if end, url, next, ok := parseLink(s, i); ok {
				// PDF : seules les URL absolues (http, https, mailto) deviennent des liens ;
				// un lien relatif ou une ancre n'a pas de cible dans un document imprimé et
				// reste du texte simple (le site, lui, les conserve : urlpolicy.AllowedSite).
				if urlpolicy.Allowed(url) {
					b.WriteString("#link(" + String(url) + ")[" + convert(s[i+1:end]) + "]" + guard)
				} else {
					b.WriteString(convert(s[i+1 : end])) // schéma non autorisé : texte seul
				}
				i = next
				continue
			}
			b.WriteString("\\[")
			i++
		case c == '<' && autolinkEnd(s, i) > 0:
			e := autolinkEnd(s, i)
			url := s[i+1 : e]
			b.WriteString("#link(" + String(url) + ")[" + Escape(url) + "]" + guard)
			i = e + 1
		case (c == '*' || c == '_') && i+1 < n && s[i+1] == c:
			if j := closing(s, i+2, s[i:i+2]); j > 0 && !intraword(s, c, i, j+2) {
				b.WriteString("#strong[" + convert(s[i+2:j]) + "]" + guard)
				i = j + 2
				continue
			}
			b.WriteString(Escape(string(c)))
			i++
		case c == '*' || c == '_':
			if j := closing(s, i+1, s[i:i+1]); j > 0 && !intraword(s, c, i, j+1) {
				b.WriteString("#emph[" + convert(s[i+1:j]) + "]" + guard)
				i = j + 1
				continue
			}
			b.WriteString(Escape(string(c)))
			i++
		case (strings.HasPrefix(s[i:], "http://") || strings.HasPrefix(s[i:], "https://")) && !wordRune(s, i-1):
			e := i
			for e < n && s[e] != ' ' && s[e] != '<' && s[e] != ')' {
				e++
			}
			for e > i && strings.IndexByte(".,;:!?»", s[e-1]) >= 0 {
				e--
			}
			b.WriteString("#link(" + String(s[i:e]) + ")[" + Escape(s[i:e]) + "]" + guard)
			i = e
		default:
			// caractère simple (rune entière)
			j := i + 1
			for j < n && s[j]&0xC0 == 0x80 {
				j++
			}
			ch := s[i:j]
			switch {
			case start && (ch == "-" || ch == "+" || ch == "=" || ch == "/"):
				b.WriteString("\\" + ch)
			case ch == "/" && i+1 < n && (s[i+1] == '/' || s[i+1] == '*'):
				b.WriteString(`\/`) // « // » et « /* » ouvriraient un commentaire Typst
			default:
				b.WriteString(Escape(ch))
			}
			i = j
		}
	}
	return b.String()
}

// closing trouve la prochaine occurrence de marker qui ferme un style : non
// précédée d'un espace.
func closing(s string, from int, marker string) int {
	if from >= len(s) || s[from] == ' ' {
		return -1
	}
	for j := from; j+len(marker) <= len(s); j++ {
		if s[j] == '\\' {
			j++
			continue
		}
		if strings.HasPrefix(s[j:], marker) && j > from && s[j-1] != ' ' {
			return j
		}
	}
	return -1
}

// parseLink reconnaît "[texte](url)" ; renvoie l'index du "]" et l'URL.
func parseLink(s string, i int) (end int, url string, next int, ok bool) {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if j+1 < len(s) && s[j+1] == '(' {
					if k := strings.IndexByte(s[j+2:], ')'); k >= 0 {
						return j, strings.TrimSpace(s[j+2 : j+2+k]), j + 2 + k + 1, true
					}
				}
				return 0, "", 0, false
			}
		}
	}
	return 0, "", 0, false
}

// intraword indique un « _ » collé à un mot (ex. snake_case) : il ne doit pas
// ouvrir d'emphase. Les « * » ne sont jamais concernés.
func intraword(s string, c byte, open, close int) bool {
	return c == '_' && (wordRune(s, open-1) || wordRune(s, close))
}

// hasAutolinkScheme indique si s commence par un lien automatique « <http…> ».
func hasAutolinkScheme(s string) bool {
	for _, p := range []string{"<http://", "<https://", "<mailto:"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func autolinkEnd(s string, i int) int {
	if !hasAutolinkScheme(s[i:]) {
		return -1
	}
	if j := strings.IndexByte(s[i:], '>'); j > 0 && !strings.ContainsAny(s[i:i+j], " \n") {
		return i + j
	}
	return -1
}
