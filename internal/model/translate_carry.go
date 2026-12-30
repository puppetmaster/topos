package model

import (
	"maps"
	"slices"
	"strconv"
)

// Report des traductions quand un texte d'origine change (éditeur) : on compare les textes d'un topo ou d'un site
// avant et après un enregistrement, emplacement par emplacement (TextSlots). Un texte modifié a disparu de son
// emplacement pendant qu'un autre y apparaissait : sa traduction suit le nouveau texte, marquée à revoir
// (MoveTranslations).

// TextSlots : les textes de topo.yaml à traduire (ceux de TopoTexts), par emplacement (« title », « author/1 »…).
func (t *Topo) TextSlots() map[string]string {
	m := map[string]string{}
	m["title"], m["subtitle"] = t.Title, t.Subtitle
	for i, a := range t.Authors {
		m["author/"+strconv.Itoa(i)] = a.Role
	}
	coverSlots(m, "cover/", t.CoverDesign)
	if !t.siteIsTopo() {
		panoramaSlots(m, "pano/", t.Panorama)
	}
	return m
}

// TextSlots : les textes d'un site à traduire (ceux de SiteTexts), par emplacement.
func (st *Site) TextSlots() map[string]string {
	m := map[string]string{"name": st.Name, "warning": st.Warning, "description": st.Description, "approach": st.Approach}
	for _, p := range st.Pages {
		m["page/"+p.Slug] = p.Title
	}
	coverSlots(m, "cover/", st.CoverDesign)
	panoramaSlots(m, "pano/", st.Panorama)
	for _, s := range st.Sectors {
		k := "sector/" + s.Slug + "/"
		m[k+"name"], m[k+"warning"], m[k+"description"], m[k+"approach"] = s.Name, s.Warning, s.Description, s.Approach
		for _, p := range s.Photos {
			m[k+"photo/"+p.ID] = p.Caption
			annotationSlots(m, k+"photo/"+p.ID+"/", p.Annotations)
			for i, it := range p.Schema {
				if it.Text != "" {
					m[k+"photo/"+p.ID+"/schema/"+strconv.Itoa(i)] = it.Text
				}
			}
		}
		for i, il := range s.Illustrations {
			m[k+"ill/"+strconv.Itoa(i)] = il.Caption
		}
		for i, r := range s.Routes {
			rk := k + "route/" + strconv.Itoa(i) + "/"
			m[rk+"name"], m[rk+"warning"], m[rk+"description"] = r.Name, r.Warning, r.Description
			for j, p := range r.Pitches {
				pk := rk + "pitch/" + strconv.Itoa(j) + "/"
				m[pk+"name"], m[pk+"description"] = p.Name, p.Description
			}
			if ch := r.Choice; ch != nil {
				m[rk+"choice/why"], m[rk+"choice/crux"], m[rk+"choice/tips"] = ch.Why, ch.Crux, ch.Tips
			}
		}
	}
	return m
}

func coverSlots(m map[string]string, k string, d *CoverDesign) {
	if d == nil {
		return
	}
	for i, tx := range d.Texts {
		m[k+strconv.Itoa(i)] = tx.Text
	}
}

func panoramaSlots(m map[string]string, k string, p *Panorama) {
	if p == nil {
		return
	}
	m[k+"caption"] = p.Caption
	annotationSlots(m, k, p.Annotations)
}

func annotationSlots(m map[string]string, k string, as []Annotation) {
	for i, a := range as {
		m[k+"annot/"+strconv.Itoa(i)] = a.Text
	}
}

// TextChange : un texte d'origine remplacé par un autre (Old -> New). Keep : Old reste employé ailleurs.
type TextChange struct {
	Old, New string
	Keep     bool
}

// ChangedTexts : les textes modifiés entre deux états (TextSlots avant et après). Un emplacement compte quand son
// texte, non vide, est remplacé par un texte non vide qui n'existait nulle part avant : un ajout, une suppression,
// une permutation (voies renumérotées) ne déplacent aucune traduction. Chaque texte d'origine ne change qu'une fois.
func ChangedTexts(before, after map[string]string) []TextChange {
	had, has := map[string]bool{}, map[string]bool{}
	for _, v := range before {
		had[v] = true
	}
	for _, v := range after {
		has[v] = true
	}
	var out []TextChange
	done := map[string]bool{}
	for _, k := range slices.Sorted(maps.Keys(before)) {
		o, n := before[k], after[k]
		if o == "" || n == "" || o == n || had[n] || done[o] {
			continue
		}
		done[o] = true
		out = append(out, TextChange{Old: o, New: n, Keep: has[o]})
	}
	return out
}
