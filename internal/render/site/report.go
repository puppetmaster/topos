package site

import (
	"strings"

	"github.com/puppetmaster/topos/internal/model"
)

// setReports pose les liens « Signaler une erreur » de la page p (model.Topo.Report) : pied de page, et une par
// voie sur la page d'un secteur. Le message est déjà rempli : où est l'erreur, quelle édition du topo, quelle page.
func setReports(p *Page) {
	to, err := model.ParseReport(p.Topo.Report)
	if err != nil || to == (model.Report{}) {
		return
	}
	var where [][2]string
	if p.Site != nil && p.Multi {
		where = append(where, [2]string{p.Labels["site"], p.Site.Name})
	}
	if p.Sector != nil {
		where = append(where, [2]string{p.Labels["sector"], p.Sector.Name})
	}
	link := func(where [][2]string, anchor string) string {
		var names []string
		var b strings.Builder
		b.WriteString(p.Labels["report_body"] + "\n\n\n—\n")
		line := func(k, v string) { b.WriteString(k + p.Labels["colon"] + " " + v + "\n") }
		for i := len(where) - 1; i >= 0; i-- {
			names = append(names, where[i][1])
			line(where[i][0], where[i][1])
		}
		topo := p.Topo.Title
		if p.Date != "" {
			topo += " (" + p.Date + ")"
		}
		line(p.Labels["report_topo"], topo)
		if p.Share.URL != "" {
			line(p.Labels["report_page"], p.Share.URL+anchor)
		}
		if len(names) == 0 {
			names = []string{p.Topo.Title}
		}
		return to.Link(p.Labels["report"]+p.Labels["colon"]+" "+strings.Join(names, ", "), b.String())
	}
	p.ReportHref = link(where, "")
	if p.Sector == nil || p.Body != "sector" {
		return
	}
	for _, r := range p.Sector.Routes {
		name := r.Num
		if r.Name != "" {
			name = strings.TrimSpace(r.Num + " " + r.Name)
		}
		if r.Grade != "" {
			name += " (" + r.Grade + ")"
		}
		r.ReportHref = link(append(where[:len(where):len(where)], [2]string{p.Labels["report_route"], name}), "#"+r.ID)
	}
}
