package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// Garde-fous de l'interface traduite :
//   - TestJSFrenchLiterals : un littéral accentué (ou « ») du JavaScript de l'éditeur doit passer par tr(),
//     trn() ou trh() ; sinon l'interface anglaise l'affiche en français ;
//   - TestEnglishTypography : les catalogues anglais n'ont ni espace avant « : ; ! ? », ni guillemets
//     français, ni espace insécable.

// jsFrenchOK : littéraux accentués volontairement hors tr() (fichier → extraits de littéraux tolérés).
var jsFrenchOK = map[string][]string{
	"mdser.js":   {"centrée"},                                                              // synonyme d'alignement lu dans le Markdown
	"publish.js": {"Préparation", "Sauvegarde des données", "Envoi vers", "Envoi du site"}, // débuts des messages d'étape du serveur (clés)
	"renum.js":   {" à "},
	"history.js": {"accès", "abréviation"},                                                                    // libellés de champs envoyés par l'API (clés de histFieldLabels)                                                                                     // motif de reconnaissance « 12 à 14 »
	"orient.js":  {"àâäçéèêëîïôöùûüÿœ", "è", "ê", "ë", "à", "â", "ô", "ö", "ù", "û", "ü", "î", "ï", "é", "ç"}, // table de dé-accentuation
}

func isFrench(s string) bool {
	for _, r := range s {
		if strings.ContainsRune("«»", r) || (unicode.IsLetter(r) && r >= 0xC0 && r <= 0x17F) {
			return true
		}
	}
	return false
}

// jsLiterals parcourt un source JavaScript (commentaires et expressions régulières ignorés) et appelle fn
// avec chaque littéral de chaîne, sa ligne et le nom de la fonction dont il est un argument direct.
func jsLiterals(src string, fn func(line int, lit, call string)) {
	type frame struct{ name string }
	var stack []frame
	line, i, n := 1, 0, len(src)
	var prev byte // dernier caractère significatif
	ident := func(end int) string {
		j := end
		for j > 0 && (src[j-1] == '_' || src[j-1] == '$' || (src[j-1] >= '0' && src[j-1] <= '9') || (src[j-1] >= 'a' && src[j-1] <= 'z') || (src[j-1] >= 'A' && src[j-1] <= 'Z')) {
			j--
		}
		return src[j:end]
	}
	for i < n {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < n && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				return
			}
			line += strings.Count(src[i:i+2+j], "\n")
			i += j + 4
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for j < n && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				if j < n && src[j] == '\n' && c != '`' {
					break
				}
				j++
			}
			if j > n {
				j = n
			}
			call := ""
			if len(stack) > 0 && (prev == '(' || prev == ',') {
				call = stack[len(stack)-1].name
			}
			lit := src[i+1 : min(j, n)]
			if c == '`' {
				lit = tmplExpr.ReplaceAllString(lit, "")
			}
			fn(line, lit, call)
			line += strings.Count(src[i:min(j+1, n)], "\n")
			i = j + 1
			prev = 'a'
		case c == '/' && strings.ContainsRune("(,=:[!&|?{};", rune(prev)) || c == '/' && prev == 0:
			j, incls := i+1, false
			for j < n && (src[j] != '/' || incls) && src[j] != '\n' {
				switch src[j] {
				case '\\':
					j++
				case '[':
					incls = true
				case ']':
					incls = false
				}
				j++
			}
			i = j + 1
			prev = 'a'
		default:
			if c == '(' {
				stack = append(stack, frame{ident(i)})
			} else if c == ')' && len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			prev = c
			i++
		}
	}
}

func TestJSFrenchLiterals(t *testing.T) {
	root := repoRoot(t)
	files, _ := filepath.Glob(filepath.Join(root, "internal/editor/web/*.js"))
	if len(files) == 0 {
		t.Fatal("aucun fichier JavaScript trouvé")
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(p)
		jsLiterals(string(b), func(line int, lit, call string) {
			if !isFrench(lit) || call == "tr" || call == "trn" || call == "trh" {
				return
			}
			for _, ok := range jsFrenchOK[name] {
				if strings.Contains(lit, ok) {
					return
				}
			}
			t.Errorf("%s:%d : littéral français hors tr() : %q", name, line, truncate(lit, 70))
		})
	}
}

// tmplExpr : les ${…} d'un gabarit JavaScript (leurs littéraux sont examinés à part, dans le code).
var tmplExpr = regexp.MustCompile(`\$\{[^}]*\}`)

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// enBadTypo : typographie française dans un texte anglais.
var enBadTypo = regexp.MustCompile(`[\x{00a0}\x{202f}«»]|[\p{L}\p{N})\]”] [:;!?](?:\s|$)|^ [:;!?]`)

func TestEnglishTypography(t *testing.T) {
	ents, err := os.ReadDir(filepath.Join("locales", "en"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join("locales", "en", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]json.RawMessage{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for k, raw := range m {
			var forms []string
			var s string
			if json.Unmarshal(raw, &s) == nil {
				forms = []string{s}
			} else {
				_ = json.Unmarshal(raw, &forms)
			}
			for _, f := range forms {
				if enBadTypo.MatchString(f) {
					t.Errorf("en/%s : %q → %q : typographie française dans l'anglais (espace avant « : ; ! ? », « », espace insécable)", e.Name(), k, f)
				}
			}
		}
	}
}
