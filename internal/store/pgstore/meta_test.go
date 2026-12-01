package pgstore

import (
	"encoding/json"
	"testing"
)

func TestMeta(t *testing.T) {
	if got := Fold("  Première   MARCHE, 6b+ !"); got != "premiere marche 6b+" {
		t.Errorf("Fold : %q", got)
	}
	for p, want := range map[string]string{
		"topo.yaml": "topo", "topos/t1/topo.yaml": "topo", "sites/a/site.yaml": "site",
		"sites/a/sectors/01-x.yaml": "sector", "sectors/01-x.yaml": "sector",
		"sites/a/pages/x.md": "", "library.yaml": "", "sites/a/images/p.jpg": "", "topos/t1/x/topo.yaml": "",
	} {
		if got := kindOf(p); got != want {
			t.Errorf("kindOf(%s) = %q (attendu %q)", p, got, want)
		}
	}
	var m Meta
	b := metaOf("sites/a/sectors/01-x.yaml", []byte("name: Mur d'échauffement\nroutes:\n  - {num: \"1\", name: Première marche, grade: 4c}\n  - {num: 2, name: Petit fil, grade: 5a}\n"))
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.Kind != "sector" || m.Title != "Mur d'échauffement" || len(m.Routes) != 2 || m.Routes[1].Num != "2" || m.Routes[0].Num != "1" {
		t.Errorf("secteur : %+v", m)
	}
	if m.Text != "mur d echauffement premiere marche 4c petit fil 5a" {
		t.Errorf("texte : %q", m.Text)
	}
	b = metaOf("sites/a/site.yaml", []byte("name: Falaise\nlocation: {lat: 45.1, lon: 5.2}\n"))
	_ = json.Unmarshal(b, &m)
	if m.Kind != "site" || m.Lat == nil || *m.Lat != 45.1 {
		t.Errorf("site : %+v", m)
	}
	if metaOf("sites/a/site.yaml", []byte("name: [oups\n")) != nil {
		t.Error("YAML illisible résumé")
	}
}
