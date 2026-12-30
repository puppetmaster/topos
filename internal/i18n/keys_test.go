package i18n

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Recherche des clés employées dans le code, comparées aux catalogues : une clé employée
// manque dans une langue, une clé d'un catalogue n'est plus employée (orpheline), une
// traduction n'a pas les mêmes %v / {0} que sa clé… Les tests échouent en les nommant.
//
// Pour traduire : I18N_DUMP=/chemin/manquantes.json go test ./internal/i18n -run TestKeys
// écrit les clés manquantes (en anglais), rangées par fichier de catalogue.

// goFuncs : fonctions dont un argument est une clé (texte littéral) : nom (sans paquet)
// → indice de l'argument. Les appels i18n.X sont reconnus par leur nom de paquet ; les
// autres par leur seul nom (aides locales qui traduisent leur format).
var i18nFuncs = map[string]int{"T": 1, "S": 0, "R": 1, "Errorf": 0, "New": 0, "K": 0, "N": 2}

var localFuncs = map[string]int{
	"errfC": 2, "errf": 1, "warnf": 1, "addIssue": 1, "nodeErrf": 0, "nodeWarnf": 0, "invalidf": 0, "bad": 0,
	"badReqf": 0, "errorBox": 0, "Logf": 0, "logf": 0, "apiError": 2, "apiFix": 3, "newIssue": 3,
}

type use struct {
	key, file string
	plural    bool
	js        bool
}

func repoRoot(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// domain : le fichier de catalogue d'une clé, d'après le chemin du code qui l'emploie.
func domain(rel string, js bool) string {
	switch {
	case js:
		return "web"
	case strings.HasPrefix(rel, "internal/cli/"), strings.HasPrefix(rel, "cmd/croquis/"), strings.HasPrefix(rel, "cmd/topo/"):
		return "cli"
	case strings.HasPrefix(rel, "internal/model/"), strings.HasPrefix(rel, "internal/theme/"), strings.HasPrefix(rel, "internal/grade/"):
		return "check"
	case strings.HasPrefix(rel, "internal/render/"), strings.HasPrefix(rel, "internal/picto/"), strings.HasPrefix(rel, "internal/belay/"),
		strings.HasPrefix(rel, "internal/grade/"), strings.HasPrefix(rel, "internal/i18n/"), strings.HasPrefix(rel, "themes/"):
		return "render"
	case strings.HasPrefix(rel, "internal/hosting/"), strings.HasPrefix(rel, "cmd/croquis-host/"), strings.HasPrefix(rel, "internal/auth/"),
		strings.HasPrefix(rel, "internal/pages/"), strings.HasPrefix(rel, "internal/store/"):
		return "host"
	case strings.HasPrefix(rel, "desktop/"):
		return "desktop"
	default:
		return "editor"
	}
}

func scanGo(t *testing.T, root string) []use {
	t.Helper()
	var out []use
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "testdata", ".claude", "build":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		// gabarits HTML écrits en Go : marques data-t (TranslateHTML) et {{t "…"}} (fonction de gabarit)
		if src, err := os.ReadFile(p); err == nil {
			for _, k := range HTMLKeys(string(src)) {
				out = append(out, use{key: k, file: rel})
			}
			for _, m := range tmplT.FindAllStringSubmatch(string(src), -1) {
				if k, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
					out = append(out, use{key: k, file: rel})
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			idx, plural := -1, false
			switch fn := c.Fun.(type) {
			case *ast.SelectorExpr:
				if x, ok := fn.X.(*ast.Ident); ok && x.Name == "i18n" {
					if i, ok := i18nFuncs[fn.Sel.Name]; ok {
						idx, plural = i, fn.Sel.Name == "N"
					}
				} else if i, ok := localFuncs[fn.Sel.Name]; ok {
					idx = i
				}
			case *ast.Ident:
				if i, ok := localFuncs[fn.Name]; ok {
					idx = i
				}
				if rel == "internal/i18n/lang.go" || strings.HasPrefix(rel, "internal/i18n/") {
					if i, ok := i18nFuncs[fn.Name]; ok && fn.Name != "New" {
						idx, plural = i, fn.Name == "N"
					}
				}
			}
			if idx < 0 || idx >= len(c.Args) {
				return true
			}
			if lit, ok := c.Args[idx].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					out = append(out, use{key: s, file: rel, plural: plural})
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range monthsFR {
		out = append(out, use{key: m, file: "internal/i18n/format.go"})
	}
	return out
}

// tmplT : {{t "…"}} dans un gabarit html/template écrit en Go.
var tmplT = regexp.MustCompile(`\{\{\s*t\s+"((?:[^"\\\n]|\\.)*)"`)

// jsCall : tr('…') et trn(n, '…', '…') (guillemets simples ou doubles, ou `…` sans ${}).
var (
	jsT  = regexp.MustCompile(`\b(?:tr|trh)\(\s*('(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"|` + "`[^`$]*`" + `)`)
	jsTn = regexp.MustCompile(`\btrn\(\s*[^,()]+(?:\([^()]*\))?\s*,\s*('(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*")`)
)

func jsUnquote(s string) string {
	q := s[0]
	s = s[1 : len(s)-1]
	if q == '`' {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'u':
				if i+4 < len(s) {
					if r, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
						b.WriteRune(rune(r))
						i += 4
						continue
					}
				}
				b.WriteByte('u')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// jsDirs : les dossiers dont le JavaScript et le HTML statique sont traduits par web.json.
var jsDirs = []string{"internal/editor/web"}

func scanJS(t *testing.T, root string) []use {
	t.Helper()
	var out []use
	for _, dir := range jsDirs {
		ents, err := os.ReadDir(filepath.Join(root, dir))
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if e.IsDir() { // polices de l'interface
				continue
			}
			name := e.Name()
			rel := dir + "/" + name
			b, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			src := string(b)
			switch {
			case strings.HasSuffix(name, ".js"):
				for _, m := range jsT.FindAllStringSubmatch(src, -1) {
					out = append(out, use{key: jsUnquote(m[1]), file: rel, js: true})
				}
				for _, m := range jsTn.FindAllStringSubmatch(src, -1) {
					out = append(out, use{key: jsUnquote(m[1]), file: rel, js: true, plural: true})
				}
			case strings.HasSuffix(name, ".html"):
				for _, k := range HTMLKeys(src) {
					out = append(out, use{key: k, file: rel, js: true})
				}
			}
		}
	}
	return out
}

var (
	goVerb = regexp.MustCompile(`%(?:\[\d+\])?[-+# 0]*\d*(?:\.\d+)?[a-zA-Z%]`)
	jsArg  = regexp.MustCompile(`\{\d+\}`)
)

func verbs(s string, js bool) string {
	var v []string
	if js {
		v = jsArg.FindAllString(s, -1)
	} else {
		for _, x := range goVerb.FindAllString(s, -1) {
			x = regexp.MustCompile(`^%\[\d+\]`).ReplaceAllString(x, "%")
			if x == "%w" {
				x = "%v"
			}
			v = append(v, x)
		}
	}
	sort.Strings(v)
	return strings.Join(v, " ")
}

func rawFiles(t *testing.T, lang string) map[string]map[string]json.RawMessage {
	t.Helper()
	out := map[string]map[string]json.RawMessage{}
	ents, err := os.ReadDir(filepath.Join("locales", lang))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join("locales", lang, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]json.RawMessage{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s/%s : %v", lang, e.Name(), err)
		}
		out[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	return out
}

func TestKeys(t *testing.T) {
	root := repoRoot(t)
	uses := append(scanGo(t, root), scanJS(t, root)...)
	type info struct {
		files    []string
		plural   bool
		js, isGo bool
	}
	keys := map[string]*info{}
	for _, u := range uses {
		k := keys[u.key]
		if k == nil {
			k = &info{}
			keys[u.key] = k
		}
		k.files = append(k.files, u.file)
		k.plural = k.plural || u.plural
		if u.js {
			k.js = true
		} else {
			k.isGo = true
		}
	}
	dump := map[string]map[string]any{}
	for _, lang := range Langs()[1:] {
		files := rawFiles(t, lang)
		where := map[string]string{}
		for f, m := range files {
			for k := range m {
				if prev, dup := where[k]; dup && prev != "web" && f != "web" {
					t.Errorf("%s : %q dans %s.json et %s.json", lang, k, prev, f)
				}
				if f != "web" || where[k] == "" {
					where[k] = f
				}
			}
		}
		for k, in := range keys {
			check := func(file string, raw json.RawMessage, js bool) {
				var s string
				var forms []string
				if json.Unmarshal(raw, &s) == nil {
					forms = []string{s}
					if in.plural {
						t.Errorf("%s/%s.json : %q est un pluriel : tableau de formes attendu", lang, file, k)
					}
				} else if json.Unmarshal(raw, &forms) != nil || (!in.plural && len(forms) > 1) {
					t.Errorf("%s/%s.json : %q : chaîne attendue", lang, file, k)
				}
				for _, f := range forms {
					if f == "" {
						t.Errorf("%s/%s.json : %q : traduction vide", lang, file, k)
					} else if verbs(f, js) != verbs(k, js) && !in.plural {
						t.Errorf("%s/%s.json : %q → %q : paramètres différents", lang, file, k, f)
					}
				}
			}
			missing := func(file string) {
				t.Errorf("%s : clé manquante dans %s.json (employée dans %s) : %q", lang, file, in.files[0], k)
				if dump[file] == nil {
					dump[file] = map[string]any{}
				}
				if in.plural {
					dump[file][k] = []string{"", ""}
				} else {
					dump[file][k] = ""
				}
			}
			if in.js {
				if raw, ok := files["web"][k]; ok {
					check("web", raw, true)
				} else {
					missing("web")
				}
			}
			if in.isGo {
				f, ok := where[k]
				if ok && f == "web" {
					if _, ok2 := goOnly(files, k); !ok2 {
						ok = false
					}
				}
				if ok {
					raw, _ := goOnly(files, k)
					check(f, raw, false)
				} else {
					var rel string
					for _, x := range in.files {
						if !strings.HasSuffix(x, ".js") && !strings.HasSuffix(x, ".html") {
							rel = x
							break
						}
					}
					missing(domain(rel, false))
				}
			}
		}
		for f, m := range files {
			for k := range m {
				in, used := keys[k]
				if !used || (f == "web" && !in.js) || (f != "web" && !in.isGo) {
					t.Errorf("%s/%s.json : clé orpheline (plus employée) : %q", lang, f, k)
				}
			}
		}
	}
	if p := os.Getenv("I18N_DUMP"); p != "" && len(dump) > 0 {
		b, _ := json.MarshalIndent(dump, "", "  ")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "clés manquantes écrites dans %s\n", p)
	}
}

// goOnly : la traduction de k dans un fichier autre que web.json.
func goOnly(files map[string]map[string]json.RawMessage, k string) (json.RawMessage, bool) {
	for f, m := range files {
		if f == "web" {
			continue
		}
		if raw, ok := m[k]; ok {
			return raw, true
		}
	}
	return nil, false
}
