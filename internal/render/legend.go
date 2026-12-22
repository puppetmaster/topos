package render

import (
	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/picto"
)

// Entrées de la légende propres aux voies, à côté des annotations (model.AnnotPicto…) :
// grande voie (halo, HaloLegendType), projet (tracé en pointillés), voie fermée.
const (
	LegendProject = "project"
	LegendClosed  = "closed"
)

// Legend rassemble les symboles dessinés dans tout un document (topo, ou un site seul)
// pour une légende unique, au lieu d'une par photo : types de relais des voies et des
// annotations, grande voie, projet, voie fermée, pictogrammes, chemins, zones.
type Legend struct {
	belays map[string]bool
	marks  map[string]bool // HaloLegendType, LegendProject, LegendClosed
	annots []AnnotLegendItem
}

// Add note une entrée de voie : un type de relais (kind model.AnnotBelay, id son type),
// ou HaloLegendType, LegendProject, LegendClosed (id vide).
func (l *Legend) Add(kind, id string) {
	if l.belays == nil {
		l.belays, l.marks = map[string]bool{}, map[string]bool{}
	}
	if kind == model.AnnotBelay {
		if belay.Drawn(id) {
			l.belays[id] = true
		}
		return
	}
	l.marks[kind] = true
}

// AddAnnots note les entrées de légende des annotations d'une image (AnnotLegend).
func (l *Legend) AddAnnots(items []AnnotLegendItem) {
	for _, it := range items {
		if it.Kind == model.AnnotBelay {
			l.Add(model.AnnotBelay, it.Belay)
			continue
		}
		l.annots = append(l.annots, it)
	}
}

// Items renvoie la légende : relais (ordre canonique, même symbole pour une voie et une
// annotation), grande voie, projet, voie fermée, pictogrammes (ordre canonique), chemins
// et zones, chacun une fois. Les précisions propres à une image (Detail) n'y sont pas.
func (l *Legend) Items(lang string) []AnnotLegendItem {
	fr := lang == "fr"
	var out []AnnotLegendItem
	for _, id := range belay.IDs() {
		if l.belays[id] {
			out = append(out, AnnotLegendItem{Kind: model.AnnotBelay, Belay: id, Label: belay.Label(id, lang)})
		}
	}
	if l.marks[HaloLegendType] {
		out = append(out, AnnotLegendItem{Kind: HaloLegendType, Label: HaloLegendLabel(lang)})
	}
	if l.marks[LegendProject] {
		out = append(out, AnnotLegendItem{Kind: LegendProject, Label: map[bool]string{true: "Projet", false: "Project"}[fr]})
	}
	if l.marks[LegendClosed] {
		out = append(out, AnnotLegendItem{Kind: LegendClosed, Label: map[bool]string{true: "Voie fermée", false: "Closed route"}[fr]})
	}
	pictos := map[string]bool{}
	for _, it := range l.annots {
		if it.Kind == model.AnnotPicto {
			pictos[it.Picto] = true
		}
	}
	for _, id := range picto.IDs() {
		if pictos[id] {
			out = append(out, AnnotLegendItem{Kind: model.AnnotPicto, Picto: id, Label: picto.Label(id, lang)})
		}
	}
	seen := map[string]bool{}
	for _, kind := range []string{model.AnnotPath, model.AnnotZone} {
		for _, it := range l.annots {
			if it.Kind != kind {
				continue
			}
			k := it.Kind + "\x00" + it.Style + "\x00" + it.Color + "\x00" + it.Fill + "\x00" + it.Label
			if seen[k] {
				continue
			}
			seen[k] = true
			it.Detail = ""
			out = append(out, it)
		}
	}
	return out
}

// AddLines note ce que montrent les tracés lvs d'une photo à l'habillage overlay :
// relais et grande voie en habillage complet, projet et voie fermée dès que les tracés
// sont dessinés. halo : le thème dessine le halo des grandes voies.
func (l *Legend) AddLines(lvs []LineView, overlay string, halo bool) {
	if overlay != model.OverlayFull && overlay != model.OverlayLines {
		return
	}
	for _, lv := range lvs {
		if lv.Route == nil {
			continue
		}
		if lv.Route.Status == "closed" {
			l.Add(LegendClosed, "")
		} else if lv.Route.IsProject() && lv.Dotted {
			l.Add(LegendProject, "")
		}
		if overlay != model.OverlayFull {
			continue
		}
		for _, r := range lv.Relays {
			l.Add(model.AnnotBelay, r.Type)
		}
	}
	if overlay == model.OverlayFull && halo && HasPitchHalo(lvs) {
		l.Add(HaloLegendType, "")
	}
}

// TopoLegend renvoie la légende unique du topo de rc (tous ses sites ; un site seul pour
// son PDF, model.Topo.ForSite) : ce que dessinent les photos de ses secteurs et les
// annotations des photos et des panoramas.
func TopoLegend(rc *Context) []AnnotLegendItem {
	var l Legend
	t := rc.Topo
	halo := rc.Theme.Pitches.Halo.Visible()
	if t.Panorama != nil {
		l.AddAnnots(AnnotLegend(AnnotLayout(t.Panorama.Annotations, 1), t.Lang))
	}
	for _, st := range t.Sites {
		if st.Panorama != nil {
			l.AddAnnots(AnnotLegend(AnnotLayout(st.Panorama.Annotations, 1), t.Lang))
		}
		for _, s := range st.Sectors {
			for i := range s.Photos {
				p := &s.Photos[i]
				l.AddLines(Lines(rc, s, p), s.EffOverlay(p), halo)
				l.AddAnnots(AnnotLegend(AnnotLayout(p.Annotations, p.Aspect()), t.Lang))
			}
		}
	}
	return l.Items(t.Lang)
}
