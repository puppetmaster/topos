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

// Blocks convertit du Markdown multi-paragraphes : paragraphes, titres, listes à puces et numérotées (un niveau
// d'imbrication par deux espaces), citations (« > »), séparateurs (« --- »), blocs de code (« ``` ») et passages
// alignés (« ::: center » … « ::: », voir internal/render/site/mdalign.go : center, right, justify, left).
func Blocks(md string) string {
	return blocks(splitLines(md), 0)
}

// splitLines découpe md en lignes. Un « \r » isolé (ni « \r\n », ni « \n ») devient une espace : Typst le lirait
// comme un saut de ligne, et une ligne « = … » ou « + … » glissée ainsi dans un élément de liste ou un titre
// deviendrait un titre ou une liste.
func splitLines(md string) []string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	return strings.Split(strings.ReplaceAll(md, "\r", " "), "\n")
}

// Units convertit du Markdown multi-paragraphes en morceaux de premier niveau (un paragraphe, un titre, une
// liste, une citation, un passage aligné, un bloc de code chacun) : le PDF peut alors en poser une partie à côté
// d'une image (pages des sites) et le reste en dessous. Blocks(md) équivaut à la jonction des morceaux.
func Units(md string) []string {
	lines := splitLines(md)
	var out []string
	var cur []string
	fence, align := false, false
	flush := func() {
		if b := blocks(cur, 0); strings.TrimSpace(b) != "" {
			out = append(out, b)
		}
		cur = nil
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```") && !align:
			fence = !fence
		case !fence:
			if w, c := alignOpen(t); w != "" && !align {
				flush()
				align = true
			} else if c && align {
				cur = append(cur, l)
				align = false
				flush()
				continue
			}
		}
		if t == "" && !fence && !align {
			flush()
			continue
		}
		cur = append(cur, l)
	}
	flush()
	return out
}

// alignWords : sens d'alignement des blocs « ::: » (mêmes que le site).
var alignWords = map[string]bool{"center": true, "right": true, "justify": true, "left": true}

// alignOpen : sens d'une ligne « ::: sens » ; closing : ligne « ::: » seule.
func alignOpen(t string) (word string, closing bool) {
	if !strings.HasPrefix(t, ":::") {
		return "", false
	}
	rest := strings.ToLower(strings.TrimSpace(strings.TrimLeft(t, ":")))
	if rest == "" {
		return "", true
	}
	if alignWords[rest] {
		return rest, false
	}
	return "", false
}

// hrLine : « --- », « *** », « ___ » (espaces permis).
func hrLine(t string) bool {
	c := strings.ReplaceAll(t, " ", "")
	if len(c) < 3 {
		return false
	}
	return strings.Trim(c, "-") == "" || strings.Trim(c, "*") == "" || strings.Trim(c, "_") == ""
}

// olItem : élément de liste numérotée « 12. texte » ou « 12) texte » : numéro et texte.
func olItem(t string) (string, string, bool) {
	n := 0
	for n < len(t) && n < 9 && t[n] >= '0' && t[n] <= '9' {
		n++
	}
	if n == 0 || n+1 >= len(t) || (t[n] != '.' && t[n] != ')') || t[n+1] != ' ' {
		return "", "", false
	}
	return t[:n], strings.TrimSpace(t[n+2:]), true
}

// maxQuoteDepth : citations imbriquées (« > > > … ») au-delà desquelles « > » reste du texte : chaque niveau
// recopie ses lignes, des milliers de niveaux coûtaient un temps quadratique (et Typst refuserait l'imbrication).
const maxQuoteDepth = 8

// blocks convertit des lignes Markdown ; depth : niveau de citation.
func blocks(lines []string, depth int) string {
	var out []string
	// nextClose[k] : première ligne « ::: » seule à partir de k (len(lines) s'il n'y en a pas), calculée une
	// fois : chaque « ::: sens » ne relit plus tout le reste du texte.
	var nextClose []int
	closeAfter := func(i int) int {
		if nextClose == nil {
			nextClose = make([]int, len(lines)+1)
			nextClose[len(lines)] = -1
			for k := len(lines) - 1; k >= 0; k-- {
				if _, c := alignOpen(strings.TrimSpace(lines[k])); c {
					nextClose[k] = k
				} else {
					nextClose[k] = nextClose[k+1]
				}
			}
		}
		return nextClose[i+1]
	}
	var para, list []string
	flushPara := func() {
		if len(para) > 0 {
			out = append(out, notEnum(convert(strings.Join(strings.Fields(strings.Join(para, " ")), " "))))
			para = nil
		}
	}
	flushList := func() {
		if len(list) > 0 {
			out = append(out, strings.Join(list, "\n"))
			list = nil
		}
	}
	flush := func() { flushPara(); flushList() }
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		t := strings.TrimSpace(line)
		indent := strings.Repeat("  ", (len(line)-len(strings.TrimLeft(line, " ")))/2)
		if w, _ := alignOpen(t); w != "" {
			// passage aligné : jusqu'à la ligne « ::: » (sinon, texte ordinaire)
			if end := closeAfter(i); end > 0 {
				flush()
				out = append(out, alignBlock(w, blocks(lines[i+1:end], depth)))
				i = end
				continue
			}
		}
		switch {
		case t == "":
			flush()
		case strings.HasPrefix(t, "```"):
			// bloc de code : texte brut jusqu'à la clôture
			flush()
			var code []string
			k := i + 1
			for ; k < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[k]), "```"); k++ {
				code = append(code, lines[k])
			}
			out = append(out, "#raw(block: true, "+String(strings.Join(code, "\n"))+")")
			i = k
		case hrLine(t) && len(para) == 0:
			flushList()
			out = append(out, `#line(length: 100%, stroke: 0.6pt + luma(170))`)
		case strings.HasPrefix(t, ">") && depth < maxQuoteDepth:
			// citation : ses lignes (sans « > »), converties à leur tour
			flush()
			var q []string
			k := i
			for ; k < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[k]), ">"); k++ {
				q = append(q, strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(lines[k]), ">"), " "))
			}
			out = append(out, "#quote(block: true)["+blocks(q, depth+1)+"]")
			i = k - 1
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ "):
			flushPara()
			list = append(list, indent+"- "+convert(strings.TrimSpace(t[2:])))
		case strings.HasPrefix(t, "#"):
			flush()
			n := len(t) - len(strings.TrimLeft(t, "#"))
			if n > 4 {
				n = 4
			}
			out = append(out, strings.Repeat("=", n+1)+" "+convert(strings.TrimSpace(t[n:])))
		default:
			if num, txt, ok := olItem(t); ok && (len(para) == 0 || len(list) > 0) {
				flushPara()
				list = append(list, indent+num+". "+convert(txt))
				continue
			}
			if len(list) > 0 && indent != "" {
				// suite d'un élément de liste (ligne en retrait) : ajoutée à cet élément
				list[len(list)-1] += " " + convert(t)
				continue
			}
			flushList()
			para = append(para, t)
		}
	}
	flush()
	return strings.Join(out, "\n\n")
}

// notEnum : un paragraphe qui commence par « 12. » (écrit « 12\. » en Markdown : pas une liste) serait une liste
// numérotée pour Typst : le point est écrit #[.].
func notEnum(p string) string {
	n := 0
	for n < len(p) && p[n] >= '0' && p[n] <= '9' {
		n++
	}
	if n > 0 && n+1 < len(p) && p[n] == '.' && p[n+1] == ' ' {
		return p[:n] + "#[.]" + p[n+1:]
	}
	return p
}

// alignBlock : passage aligné ; hors « justify », les lignes ne sont pas justifiées (un texte centré justifié
// s'étirerait sur toute la largeur).
func alignBlock(word, body string) string {
	set := "#set par(justify: false)\n#set align(" + word + ")"
	if word == "justify" {
		set = "#set par(justify: true)"
	}
	return "#block(width: 100%)[" + set + "\n" + body + "\n]"
}

func isPunct(b byte) bool { return strings.IndexByte("\\`*_{}[]()#+-.!<>~|$@\"'/=", b) >= 0 }

func wordRune(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	r := []rune(s[i : i+1])[0]
	return unicode.IsLetter(r) || unicode.IsDigit(r) || s[i] >= 0x80
}

// maxInlineDepth : styles et liens imbriqués au-delà desquels « * », « _ » et « [ » restent du texte : chaque
// niveau reconvertit son contenu, des milliers de niveaux (« *a *a *a … a* ») coûtaient un temps quadratique.
const maxInlineDepth = 8

func convert(s string) string { return convertAt(s, 0) }

// inline : état d'une conversion en ligne (texte s, niveau d'imbrication depth) et index calculés une fois,
// pour qu'un texte piégé (milliers de « * », « [ », « <http:// » sans fermeture) reste linéaire.
type inline struct {
	s     string
	depth int
	// noClose[marker] : plus petite position de départ d'où aucune fermeture de marker n'a été trouvée (une
	// recherche partie plus loin échouerait aussi).
	noClose map[string]int
	// match[i] : « ] » qui ferme le « [ » de la position i (-1 sinon), calculé au premier crochet.
	match                []int
	paren, gt, space, nl nextByte
}

// nextByte : prochaine occurrence d'un octet, avec la dernière réponse en mémoire : une recherche partie
// entre le dernier départ et la position trouvée a la même réponse.
type nextByte struct {
	c        byte
	from, at int
	known    bool
}

func (n *nextByte) find(s string, from int) int {
	if n.known && from >= n.from && (n.at < 0 || from <= n.at) {
		return n.at
	}
	n.from, n.known = from, true
	if from > len(s) {
		n.at = -1
	} else if k := strings.IndexByte(s[from:], n.c); k >= 0 {
		n.at = from + k
	} else {
		n.at = -1
	}
	return n.at
}

func convertAt(s string, depth int) string {
	in := &inline{s: s, depth: depth, paren: nextByte{c: ')'}, gt: nextByte{c: '>'}, space: nextByte{c: ' '}, nl: nextByte{c: '\n'}}
	nested := depth < maxInlineDepth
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
		case c == '[' && nested:
			if end, url, next, ok := in.parseLink(i); ok {
				// PDF : seules les URL absolues (http, https, mailto) deviennent des liens ;
				// un lien relatif ou une ancre n'a pas de cible dans un document imprimé et
				// reste du texte simple (le site, lui, les conserve : urlpolicy.AllowedSite).
				if urlpolicy.Allowed(url) {
					b.WriteString("#link(" + String(url) + ")[" + convertAt(s[i+1:end], depth+1) + "]" + guard)
				} else {
					b.WriteString(convertAt(s[i+1:end], depth+1)) // schéma non autorisé : texte seul
				}
				i = next
				continue
			}
			b.WriteString("\\[")
			i++
		case c == '<' && in.autolinkEnd(i) > 0:
			e := in.autolinkEnd(i)
			url := s[i+1 : e]
			b.WriteString("#link(" + String(url) + ")[" + Escape(url) + "]" + guard)
			i = e + 1
		case (c == '*' || c == '_') && nested && i+1 < n && s[i+1] == c:
			if j := in.closing(i+2, s[i:i+2]); j > 0 && !intraword(s, c, i, j+2) {
				b.WriteString("#strong[" + convertAt(s[i+2:j], depth+1) + "]" + guard)
				i = j + 2
				continue
			}
			b.WriteString(Escape(string(c)))
			i++
		case (c == '*' || c == '_') && nested:
			if j := in.closing(i+1, s[i:i+1]); j > 0 && !intraword(s, c, i, j+1) {
				b.WriteString("#emph[" + convertAt(s[i+1:j], depth+1) + "]" + guard)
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
func (in *inline) closing(from int, marker string) int {
	s := in.s
	if from >= len(s) || s[from] == ' ' {
		return -1
	}
	if f, ok := in.noClose[marker]; ok && from >= f {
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
	if in.noClose == nil {
		in.noClose = map[string]int{}
	}
	if f, ok := in.noClose[marker]; !ok || from < f {
		in.noClose[marker] = from
	}
	return -1
}

// parseLink reconnaît "[texte](url)" ; renvoie l'index du "]" et l'URL.
func (in *inline) parseLink(i int) (end int, url string, next int, ok bool) {
	s := in.s
	if in.match == nil {
		in.match = matchBrackets(s)
	}
	j := in.match[i]
	if j < 0 || j+1 >= len(s) || s[j+1] != '(' {
		return 0, "", 0, false
	}
	k := in.paren.find(s, j+2)
	if k < 0 {
		return 0, "", 0, false
	}
	return j, strings.TrimSpace(s[j+2 : k]), k + 1, true
}

// matchBrackets : pour chaque « [ » de s, la position du « ] » qui le ferme (crochets imbriqués comptés, le
// caractère qui suit « \\ » sauté), -1 sinon ; en un seul passage.
func matchBrackets(s string) []int {
	m := make([]int, len(s))
	var open []int
	for j := 0; j < len(s); j++ {
		m[j] = -1
		switch s[j] {
		case '\\':
			if j+1 < len(s) {
				m[j+1] = -1
			}
			j++
		case '[':
			open = append(open, j)
		case ']':
			if len(open) > 0 {
				m[open[len(open)-1]] = j
				open = open[:len(open)-1]
			}
		}
	}
	return m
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

// autolinkEnd : position du « > » d'un lien automatique « <http…> » commençant en i, -1 sinon.
func (in *inline) autolinkEnd(i int) int {
	s := in.s
	if !hasAutolinkScheme(s[i:]) {
		return -1
	}
	j := in.gt.find(s, i)
	if j <= i {
		return -1
	}
	// ni espace ni saut de ligne avant « > »
	if sp := in.space.find(s, i); sp >= 0 && sp < j {
		return -1
	}
	if nl := in.nl.find(s, i); nl >= 0 && nl < j {
		return -1
	}
	return j
}
