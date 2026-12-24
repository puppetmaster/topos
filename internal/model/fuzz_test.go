package model

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/i18n"
)

// poWrite réécrit des entrées comme ExportPO (mêmes formes, sans commentaires ni références).
func poWrite(es []poEntry, header string) string {
	var b strings.Builder
	b.WriteString("msgid \"\"\nmsgstr " + poQuote(header) + "\n")
	for _, e := range es {
		b.WriteString("\n")
		if e.fuzzy {
			b.WriteString("#, fuzzy\n")
		}
		if e.prev != "" {
			for i, l := range strings.Split(poQuote(e.prev), "\n") {
				if i == 0 {
					b.WriteString("#| msgid " + l + "\n")
				} else {
					b.WriteString("#| " + l + "\n")
				}
			}
		}
		b.WriteString("msgctxt " + poQuote(e.ctx) + "\nmsgid " + poQuote(e.id) + "\nmsgstr " + poQuote(e.str) + "\n")
	}
	return b.String()
}

// Un catalogue venu d'un traducteur : jamais de panique ; s'il se lit, réécrit puis relu il donne les mêmes entrées.
func FuzzParsePO(f *testing.F) {
	if topo, err := Load(filepath.Join("..", "..", "examples", "demo")); err == nil {
		var b bytes.Buffer
		if topo.ExportPO(&b, "en", i18n.Default) == nil {
			f.Add(b.Bytes())
		}
	}
	f.Add([]byte("msgid \"\"\nmsgstr \"Language: en\\n\"\n\n#, fuzzy\n#| msgid \"a\"\nmsgctxt \"topo\"\nmsgid \"b\"\nmsgstr \"c\"\n"))
	f.Add([]byte("msgid \"\"\nmsgstr \"\"\n\"Language: en\\n\"\n\nmsgid \"x\"\nmsgstr \"\"\n\"a\\n\"\n\"b\"\n#~ msgid \"old\"\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		es, header, err := parsePO(bytes.NewReader(data))
		if err != nil {
			return
		}
		// strconv.Unquote remplace un octet invalide par U+FFFD dans une chaîne entre guillemets : sans effet sur un
		// catalogue valide (UTF-8), hors de la propriété.
		if !utf8.ValidString(header) {
			return
		}
		for _, e := range es {
			if !utf8.ValidString(e.ctx + e.id + e.str + e.prev) {
				return
			}
		}
		es2, header2, err := parsePO(strings.NewReader(poWrite(es, header)))
		if err != nil {
			t.Fatalf("réécriture illisible : %v", err)
		}
		norm := func(es []poEntry) []poEntry {
			out := make([]poEntry, len(es))
			for i, e := range es {
				out[i] = poEntry{fuzzy: e.fuzzy, prev: e.prev, ctx: e.ctx, id: e.id, str: e.str}
			}
			return out
		}
		if header != header2 || !reflect.DeepEqual(norm(es), norm(es2)) {
			t.Fatalf("relecture différente :\n%v\n%v", norm(es), norm(es2))
		}
	})
}

// Un secteur YAML (fichier du topo, souvent édité à la main) : jamais de panique au chargement ni à l'écriture ;
// ce que SectorYAML écrit se relit, et le réécrire ne change plus rien.
func FuzzSectorYAML(f *testing.F) {
	for _, p := range []string{"01-mur-echauffement.yaml", "02-pilier-vigie.yaml"} {
		if b, err := os.ReadFile(filepath.Join("..", "..", "examples", "demo", "sites", "demo", "sectors", p)); err == nil {
			f.Add(b)
		}
	}
	f.Add([]byte("name: x\nroutes:\n  - name: a\n    grade: 6a\n"))
	f.Add([]byte("- a\n- b\n"))
	topo := f.TempDir()
	dir := filepath.Join(topo, "sectors")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.Fatal(err)
	}
	path := filepath.Join(dir, "x.yaml")
	sys, _ := grade.Get("french")
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := LoadSectorData(topo, path, data, sys)
		if err != nil {
			return
		}
		e := SectorEdit{Name: s.Name, Description: s.Description}
		for i, r := range s.Routes {
			e.Routes = append(e.Routes, RouteEdit{Orig: i, Route: *r})
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := SectorYAML(path, e)
		if err != nil {
			return
		}
		if _, err := LoadSectorData(topo, path, out, sys); err != nil {
			t.Fatalf("sortie illisible : %v\n%s", err, out)
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
		out2, err := SectorYAML(path, e)
		if err != nil || !bytes.Equal(out, out2) {
			t.Fatalf("réécriture instable (%v) :\n%s\n---\n%s", err, out, out2)
		}
	})
}

// Non-régression (trouvée par FuzzSectorYAML) : une voie vide (« - » sans contenu) plantait le chargement.
func TestSectorVoieVide(t *testing.T) {
	topo := t.TempDir()
	for _, y := range []string{"name: x\nroutes:\n  -", "name: x\nroutes:\n  - null\n  - name: a\n"} {
		if _, err := LoadSectorData(topo, filepath.Join(topo, "sectors", "x.yaml"), []byte(y), nil); err == nil {
			t.Errorf("%q : erreur attendue", y)
		}
	}
}
