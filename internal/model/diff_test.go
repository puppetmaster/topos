package model

import (
	"strings"
	"testing"
)

func TestDiffSector(t *testing.T) {
	old := `name: S
description: Rocher compact.
photos:
  - { id: main, file: ../images/a.jpg }
routes:
  - num: "1"
    name: Alpha
    grade: 6a
    line: { photo: main, points: [[0.1, 0.9], [0.1, 0.2]] }
  - num: "2"
    name: Bêta
    grade: 5c
  - num: "3"
    name: Gamma
    grade: 7a
  - num: "4"
    name: Delta
    grade: 6b
`
	new := `name: S
description: Rocher très compact.
photos:
  - id: main
    file: ../images/a.jpg
    annotations:
      - { kind: picto, picto: interdit, at: [0.5, 0.5] }
routes:
  - num: "1"
    name: Alpha
    grade: 6a+
    line: { photo: main, points: [[0.1, 0.9], [0.12, 0.2]], label: [0.1, 0.95] }
  - num: "2"
    name: Bêta
    grade: 5c
  - num: "5"
    name: Gamma
    grade: 7a
  - num: "6"
    name: Epsilon
    grade: 4c
`
	d, err := DiffSector([]byte(old), []byte(new))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(d.Fields, ",") != "description" || len(d.Annotations) != 1 || len(d.Photos) != 0 {
		t.Errorf("champs %v, annotations %v, photos %v", d.Fields, d.Annotations, d.Photos)
	}
	if len(d.Added) != 1 || d.Added[0].Name != "Epsilon" || len(d.Removed) != 1 || d.Removed[0].Name != "Delta" {
		t.Errorf("ajouts %+v, suppressions %+v", d.Added, d.Removed)
	}
	if len(d.Renumbered) != 1 || d.Renumbered[0].From != "3" || d.Renumbered[0].To != "5" {
		t.Errorf("renumérotations %+v", d.Renumbered)
	}
	if len(d.Changed) != 1 || d.Changed[0].Num != "1" || strings.Join(d.Changed[0].What, "|") != "cotation 6a → 6a+|tracé|étiquettes" {
		t.Errorf("modifications %+v", d.Changed)
	}
	if got := d.Summary(); got != "1 voie ajoutée, 1 voie modifiée, 1 voie supprimée, 1 voie renumérotée, description, annotations" {
		t.Errorf("résumé : %q", got)
	}
	created, _ := DiffSector(nil, []byte(new))
	if len(created.Added) != 4 || created.Fields[0] != "nom" {
		t.Errorf("secteur créé : %+v", created)
	}
	same, _ := DiffSector([]byte(old), []byte(old))
	if !same.Empty() || same.Summary() != "aucun changement de contenu" {
		t.Errorf("identiques : %+v", same)
	}
	if _, err := DiffSector([]byte("routes: [:"), nil); err == nil {
		t.Error("YAML invalide accepté")
	}
}

// Les champs que le diff ne nommait pas (abréviation, mise en page PDF, légendes, ordre des photos…) sont relevés ;
// à défaut, « autres changements » : jamais « aucun changement » pour un contenu qui a changé.
func TestDiffSectorOtherFields(t *testing.T) {
	base := `name: S
photos:
  - { id: a, file: ../images/a.jpg }
  - { id: b, file: ../images/b.jpg }
routes: []
`
	for name, c := range map[string]struct{ new, want string }{
		"abréviation":   {strings.Replace(base, "name: S\n", "name: S\nabbr: Pil\n", 1), "abréviation"},
		"mise en page":  {strings.Replace(base, "name: S\n", "name: S\npdf_layout: wide\n", 1), "mise en page PDF"},
		"photos du PDF": {strings.Replace(base, "name: S\n", "name: S\npdf_photos: row\n", 1), "photos du PDF"},
		"sauts":         {strings.Replace(base, "routes: []", "page_breaks: [\"3\"]\nroutes: []", 1), "sauts de page"},
		"ordre":         {"name: S\nphotos:\n  - { id: b, file: ../images/b.jpg }\n  - { id: a, file: ../images/a.jpg }\nroutes: []\n", "ordre des photos"},
		"légende":       {strings.Replace(base, "{ id: a, file: ../images/a.jpg }", "{ id: a, file: ../images/a.jpg, caption: Vue }", 1), ""},
	} {
		d, err := DiffSector([]byte(base), []byte(c.new))
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if d.Empty() {
			t.Errorf("%s : aucun changement relevé", name)
			continue
		}
		if c.want != "" && !strings.Contains(strings.Join(d.Fields, ","), c.want) {
			t.Errorf("%s : champs %v, attendu %q", name, d.Fields, c.want)
		}
	}
	if same, _ := DiffSector([]byte(base), []byte(base+"# commentaire\n")); !same.Empty() {
		t.Errorf("commentaire seul : %+v", same)
	}
}
