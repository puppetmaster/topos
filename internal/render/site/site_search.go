package site

import (
	"regexp"
	"sort"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// GradeStep : une cotation proposée dans la fourchette de l'index des voies (de … à …).
type GradeStep struct {
	Label string
	Rank  int
}

// gradeSteps : les cotations des voies, une par rang, dans l'ordre ; les voies sans
// cotation lisible (rang 0) n'en donnent pas.
func gradeSteps(routes []*RouteView) []GradeStep {
	seen := map[int]bool{}
	var out []GradeStep
	for _, r := range routes {
		if r.Rank <= 0 || seen[r.Rank] || r.Grade == "?" {
			continue
		}
		seen[r.Rank] = true
		out = append(out, GradeStep{Label: r.Grade, Rank: r.Rank})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out
}

// mdMarks : balisage Markdown en ligne retiré du texte cherché ; la cible d'un lien part
// avec ses parenthèses, son texte reste.
var (
	mdLinkTarget = regexp.MustCompile(`\]\([^)]*\)`)
	mdMarks      = regexp.MustCompile("[*_`#>\\[\\]~]+")
	spaces       = regexp.MustCompile(`\s+`)
)

// searchText : ce que l'index des voies cherche en plus du nom, du numéro, du secteur, de la
// cotation et des ouvreurs : description, avertissement propre, noms et descriptions des
// longueurs (« dalle », « dévers », « réglette »…). Texte brut sur une ligne.
func searchText(r *model.Route) string {
	parts := []string{r.Description, render.WarningText(r.Warning)}
	for _, p := range r.Pitches {
		parts = append(parts, p.Name, p.Description)
	}
	s := strings.Join(parts, " ")
	s = mdLinkTarget.ReplaceAllString(s, "]")
	s = mdMarks.ReplaceAllString(s, " ")
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}
