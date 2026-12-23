package hosting

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/puppetmaster/topos/internal/auth"
	"github.com/puppetmaster/topos/internal/store/pgstore"
)

// Recherche dans tous les espaces du compte (topos, sites, secteurs, voies) sur la
// projection documents.meta (docs/hebergement.md § 1) : chaque mot doit apparaître,
// sans tenir compte des majuscules ni des accents.

// Hit : un résultat.
type Hit struct {
	Space, SpaceName string
	Kind, Title      string
	URL              string
	Routes           []pgstore.MetaRoute // secteur : les voies qui correspondent
}

var numPrefix = regexp.MustCompile(`^[0-9]+-`)

// editorPath : page de l'éditeur d'un document (vide : aucune).
func editorPath(p, kind string) string {
	parts := strings.Split(p, "/")
	base := strings.TrimSuffix(parts[len(parts)-1], ".yaml")
	switch {
	case kind == "topo" && p == "topo.yaml":
		return "/edit"
	case kind == "topo" && len(parts) == 3:
		return "/edit/topo/" + parts[1]
	case kind == "site" && len(parts) == 3:
		return "/edit/site/" + parts[1]
	case kind == "sector" && len(parts) == 4 && parts[0] == "sites":
		return "/edit/site/" + parts[1] + "/" + numPrefix.ReplaceAllString(base, "")
	case kind == "sector" && len(parts) == 2:
		return "/edit/" + numPrefix.ReplaceAllString(base, "")
	}
	return ""
}

// Search : au plus 100 résultats pour la requête q, dans les espaces lisibles par u.
func (h *Host) Search(ctx context.Context, u auth.User, q string) ([]Hit, error) {
	words := strings.Fields(pgstore.Fold(q))
	if len(words) == 0 {
		return nil, nil
	}
	if len(words) > 8 {
		words = words[:8]
	}
	pats := make([]string, len(words))
	for i, w := range words {
		w = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w)
		pats[i] = "%" + w + "%"
	}
	rows, err := h.cfg.Pool.Query(ctx, `SELECT w.slug, w.name, d.path, d.meta FROM documents d JOIN workspaces w ON w.id = d.workspace_id
		WHERE ($1 OR EXISTS (SELECT 1 FROM memberships m WHERE m.workspace_id = w.id AND m.user_id = $2))
		  AND d.meta ? 'kind' AND d.path NOT LIKE '.trash/%' AND d.path NOT LIKE '%/.trash/%'
		  AND d.meta->>'text' LIKE ALL($3)
		ORDER BY w.name, d.path LIMIT 100`, u.ServiceAdmin, u.ID, pats)
	if err != nil {
		return nil, err
	}
	type row struct {
		slug, name, path string
		meta             []byte
	}
	rs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.slug, &x.name, &x.path, &x.meta)
	})
	if err != nil {
		return nil, err
	}
	var hits []Hit
	for _, x := range rs {
		var m pgstore.Meta
		if json.Unmarshal(x.meta, &m) != nil {
			continue
		}
		hit := Hit{Space: x.slug, SpaceName: x.name, Kind: m.Kind, Title: m.Title}
		if ep := editorPath(x.path, m.Kind); ep != "" {
			hit.URL = h.origin(x.slug) + ep
		}
		for _, r := range m.Routes {
			t := pgstore.Fold(r.Num + " " + r.Name + " " + r.Grade)
			all := true
			for _, w := range words {
				all = all && strings.Contains(t, w)
			}
			if all {
				hit.Routes = append(hit.Routes, r)
			}
		}
		hits = append(hits, hit)
	}
	return hits, nil
}

func (h *Host) search(w http.ResponseWriter, r *http.Request) {
	u, err := h.user(r)
	if err != nil {
		http.Redirect(w, r, h.origin("")+"/connexion?suite="+h.origin("")+"/recherche", http.StatusSeeOther)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 200 {
		q = q[:200]
	}
	hits, err := h.Search(r.Context(), u, q)
	if err != nil {
		http.Error(w, i18n.R(r, "erreur interne"), http.StatusInternalServerError)
		return
	}
	h.page(w, r, 200, i18n.K("Recherche"), tplSearch, map[string]any{"User": u, "Q": q, "Hits": hits, "Searched": q != ""})
}
