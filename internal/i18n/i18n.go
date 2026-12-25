// Package i18n : traduction des textes de croquis.
//
// Le français est la langue de référence : le texte français sert de clé (à la gettext) et
// s'affiche tel quel en français. Chaque autre langue a un dossier locales/<langue>/ de
// catalogues JSON {"texte français": "traduction"} ; une traduction au pluriel est un
// tableau de formes ["une voie", "des voies"] choisies par la règle de la langue.
// Ajouter une langue : créer locales/<langue>/ avec les mêmes fichiers (les tests
// vérifient qu'aucune clé ne manque). Une clé absente s'affiche en français.
//
// Les catalogues sont découpés par domaine (cli.json, check.json, editor.json…) : un
// fichier par partie du logiciel, pour s'y retrouver ; à l'exécution, ils sont fusionnés,
// sauf pour le JavaScript de l'éditeur, qui ne reçoit que web.json.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
)

// Default : langue de référence et langue par défaut.
const Default = "fr"

//go:embed locales
var files embed.FS

type catalog map[string][]string // clé (texte français) → formes traduites (une, ou une par forme du pluriel)

var (
	loadOnce sync.Once
	all      map[string]catalog            // langue → toutes les clés
	byFile   map[string]map[string]catalog // langue → fichier (sans .json) → clés
	langs    []string
)

func load() {
	loadOnce.Do(func() {
		all, byFile = map[string]catalog{}, map[string]map[string]catalog{}
		langs = []string{Default}
		dirs, err := fs.ReadDir(files, "locales")
		if err != nil {
			panic(err)
		}
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			l := d.Name()
			langs = append(langs, l)
			all[l], byFile[l] = catalog{}, map[string]catalog{}
			ents, err := fs.ReadDir(files, path.Join("locales", l))
			if err != nil {
				panic(err)
			}
			// web.json d'abord : ses clés (éditeur, lu par File) cèdent la place à celles du code Go quand un même
			// texte se traduit autrement (« Légende » : « Caption » d'une photo dans l'éditeur, « Legend » du site)
			sort.SliceStable(ents, func(i, j int) bool { return ents[i].Name() == "web.json" && ents[j].Name() != "web.json" })
			for _, e := range ents {
				if !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				c, err := parse(path.Join("locales", l, e.Name()))
				if err != nil {
					panic(err) // catalogue embarqué illisible : vérifié par les tests
				}
				byFile[l][strings.TrimSuffix(e.Name(), ".json")] = c
				for k, v := range c {
					all[l][k] = v
				}
			}
		}
		sort.Strings(langs[1:])
	})
}

func parse(name string) (catalog, error) {
	b, err := files.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s : %w", name, err)
	}
	c := make(catalog, len(raw))
	for k, v := range raw {
		var s string
		if json.Unmarshal(v, &s) == nil {
			c[k] = []string{s}
			continue
		}
		var forms []string
		if err := json.Unmarshal(v, &forms); err != nil || len(forms) == 0 {
			return nil, fmt.Errorf("%s : %q : chaîne ou tableau de chaînes attendu", name, k)
		}
		c[k] = forms
	}
	return c, nil
}

// Langs : les langues gérées, le français en tête.
func Langs() []string {
	load()
	return append([]string(nil), langs...)
}

// Supported : la langue a des catalogues (ou est le français).
func Supported(lang string) bool {
	load()
	_, ok := all[lang]
	return ok || lang == Default
}

// lookup : la forme n de la traduction de key (key elle-même si absente).
func lookup(lang, key string, form int) (string, bool) {
	load()
	forms, ok := all[lang][key]
	if !ok {
		return key, false
	}
	if form >= len(forms) {
		form = len(forms) - 1
	}
	return forms[form], true
}

// T : key traduit dans lang ; avec des arguments, key est un format de fmt (les
// arguments qui sont des erreurs sont traduits aussi : Localize).
func T(lang, key string, args ...any) string {
	s := key
	if lang != Default {
		s, _ = lookup(lang, key, 0)
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, localArgs(lang, args)...)
}

func localArgs(lang string, args []any) []any {
	if lang == Default {
		return args
	}
	out := make([]any, len(args))
	for i, a := range args {
		if e, ok := a.(error); ok {
			out[i] = Localize(e, lang)
		} else {
			out[i] = a
		}
	}
	return out
}

// N : le texte au singulier one ou au pluriel other selon n et la règle de lang ;
// la clé est one (le catalogue donne toutes les formes de la langue). Les arguments
// sont ceux du format (n compris s'il y figure).
func N(lang string, n int, one, other string, args ...any) string {
	var s string
	switch {
	case lang == Default || !Supported(lang):
		s = other
		if pluralForm(Default, n) == 0 {
			s = one
		}
	default:
		var ok bool
		if s, ok = lookup(lang, one, pluralForm(lang, n)); !ok {
			s = other
			if pluralForm(Default, n) == 0 {
				s = one
			}
		}
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, localArgs(lang, args)...)
}

// Plural : one ou other, deux textes déjà traduits en lang, selon n et la règle de lang.
func Plural(lang string, n int, one, other string) string {
	if pluralForm(lang, n) == 0 {
		return one
	}
	return other
}

// pluralForm : l'indice de la forme du pluriel pour n (règles CLDR simplifiées).
func pluralForm(lang string, n int) int {
	if n < 0 {
		n = -n
	}
	switch lang {
	case "fr", "pt":
		if n <= 1 {
			return 0
		}
		return 1
	default: // en, de, es, it, nl…
		if n == 1 {
			return 0
		}
		return 1
	}
}

// File : les clés d'un fichier de catalogue (par exemple "web") dans lang, forme brute
// (une chaîne, ou un tableau pour un pluriel), pour l'envoyer au JavaScript.
func File(lang, name string) map[string]any {
	load()
	c := byFile[lang][name]
	out := make(map[string]any, len(c))
	for k, v := range c {
		if len(v) == 1 {
			out[k] = v[0]
		} else {
			out[k] = v
		}
	}
	return out
}

// K : key telle quelle. Marque un texte à traduire plus tard (table, constante) pour la
// recherche des clés ; le traduire ensuite avec T(lang, texte).
func K(key string) string { return key }
