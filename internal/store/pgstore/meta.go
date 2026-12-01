package pgstore

import (
	"context"
	"encoding/json"
	"path"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
)

// Projection des documents (colonne documents.meta, docs/hebergement.md § 1) : un
// résumé du topo, du site ou du secteur, recalculé à chaque écriture, pour chercher
// dans tous les espaces sans relire les YAML. Text : les mots cherchables, en
// minuscules et sans accents (voir Fold).

// Meta : résumé d'un document.
type Meta struct {
	Kind   string      `json:"kind,omitempty"` // topo | site | sector
	Title  string      `json:"title,omitempty"`
	Lat    *float64    `json:"lat,omitempty"`
	Lon    *float64    `json:"lon,omitempty"`
	Routes []MetaRoute `json:"routes,omitempty"`
	Text   string      `json:"text,omitempty"`
}

// MetaRoute : une voie d'un secteur.
type MetaRoute struct {
	Num   string `json:"num"`
	Name  string `json:"name,omitempty"`
	Grade string `json:"grade,omitempty"`
}

// Fold : texte en minuscules, sans accents ni ponctuation (comparaison de recherche).
func Fold(s string) string {
	var b strings.Builder
	space := false
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue // accent
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+':
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(unicode.ToLower(r))
		default:
			space = true
		}
	}
	return b.String()
}

// kindOf : nature d'un document d'après son chemin (vide : rien à résumer).
func kindOf(p string) string {
	switch {
	case path.Ext(p) != ".yaml":
		return ""
	case p == "topo.yaml" || (strings.HasPrefix(p, "topos/") && strings.HasSuffix(p, "/topo.yaml") && strings.Count(p, "/") == 2):
		return "topo"
	case strings.HasPrefix(p, "sites/") && strings.HasSuffix(p, "/site.yaml") && strings.Count(p, "/") == 2:
		return "site"
	case strings.Contains("/"+p, "/sectors/"):
		return "sector"
	}
	return ""
}

// metaOf : résumé du document p (nil : rien à résumer, ou YAML illisible).
func metaOf(p string, data []byte) []byte {
	kind := kindOf(p)
	if kind == "" {
		return nil
	}
	var d struct {
		Title    string `yaml:"title"`
		Subtitle string `yaml:"subtitle"`
		Name     string `yaml:"name"`
		Location *struct {
			Lat *float64 `yaml:"lat"`
			Lon *float64 `yaml:"lon"`
		} `yaml:"location"`
		Routes []struct {
			Num   any    `yaml:"num"`
			Name  string `yaml:"name"`
			Grade string `yaml:"grade"`
		} `yaml:"routes"`
	}
	if yaml.Unmarshal(data, &d) != nil {
		return nil
	}
	m := Meta{Kind: kind, Title: d.Name}
	words := []string{d.Name}
	switch kind {
	case "topo":
		m.Title = d.Title
		words = []string{d.Title, d.Subtitle}
	case "site":
		if d.Location != nil {
			m.Lat, m.Lon = d.Location.Lat, d.Location.Lon
		}
	case "sector":
		for _, r := range d.Routes {
			num := strings.TrimSpace(strings.Trim(strings.TrimSpace(anyString(r.Num)), `"`))
			m.Routes = append(m.Routes, MetaRoute{Num: num, Name: r.Name, Grade: r.Grade})
			words = append(words, r.Name, r.Grade)
		}
	}
	m.Text = Fold(strings.Join(words, " "))
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return b
}

func anyString(v any) string {
	if v == nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Reindex recalcule le résumé de tous les documents (après une mise à jour du schéma
// ou de metaOf). Renvoie le nombre de documents résumés.
func Reindex(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, `SELECT workspace_id::text, path, data FROM documents WHERE data IS NOT NULL AND path LIKE '%.yaml'`)
	if err != nil {
		return 0, err
	}
	type doc struct {
		ws, p string
		data  []byte
	}
	docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (doc, error) {
		var d doc
		return d, r.Scan(&d.ws, &d.p, &d.data)
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range docs {
		m := metaOf(d.p, d.data)
		if m == nil {
			continue
		}
		if _, err := pool.Exec(ctx, `UPDATE documents SET meta = $3 WHERE workspace_id = $1 AND path = $2`, d.ws, d.p, m); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
