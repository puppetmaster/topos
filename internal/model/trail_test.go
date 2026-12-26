package model

import (
	"math"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTrail(t *testing.T) {
	tr := Trail{{47, 4.7}, {47.001, 4.7}, {47.001, 4.702}}
	if err := tr.Validate(); err != nil {
		t.Fatal(err)
	}
	// 111,2 m vers le nord puis 151,7 m vers l'est
	if l := tr.Length(); math.Abs(l-262.9) > 0.5 {
		t.Errorf("longueur : %.1f m", l)
	}
	for _, bad := range []Trail{{{47, 4}}, {{47, 4}, {91, 4}}, make(Trail, MaxTrailPoints+1)} {
		if bad.Validate() == nil {
			t.Errorf("accepté : %d points", len(bad))
		}
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte("name: A # note\npanorama: { image: x.jpg }\n"), &n); err != nil {
		t.Fatal(err)
	}
	setTrail(n.Content[0], tr)
	out, _ := yaml.Marshal(&n)
	if !strings.Contains(string(out), "trail: [[47.00000, 4.70000], [47.00100, 4.70000], [47.00100, 4.70200]]\npanorama:") || !strings.Contains(string(out), "# note") {
		t.Errorf("écrit :\n%s", out)
	}
	var st Site
	if err := yaml.Unmarshal(out, &st); err != nil || len(st.Trail) != 3 || st.FormatNeeded() != FormatAccess {
		t.Errorf("relu : %v %+v", err, st.Trail)
	}
	setTrail(n.Content[0], nil)
	if out, _ = yaml.Marshal(&n); strings.Contains(string(out), "trail") {
		t.Errorf("non retiré :\n%s", out)
	}
	if (&Sector{Foot: &Location{}}).FormatNeeded() != FormatAccess {
		t.Error("foot d'un secteur : format 9 attendu")
	}
}

func TestSaveSectorFoot(t *testing.T) {
	src := "name: X\norientation: Sud\nroutes:\n  - { num: \"1\", name: A }\n"
	var root yaml.Node
	_ = yaml.Unmarshal([]byte(src), &root)
	e := SectorEdit{Name: "X", Foot: &Location{Lat: 47.1, Lon: 4.8}}
	if err := applySector(root.Content[0], e); err != nil {
		t.Fatal(err)
	}
	if out, _ := yaml.Marshal(&root); strings.Contains(string(out), "foot") {
		t.Error("écrit sans FootSet")
	}
	e.FootSet = true
	if err := applySector(root.Content[0], e); err != nil {
		t.Fatal(err)
	}
	if out, _ := yaml.Marshal(&root); !strings.Contains(string(out), "foot:\n    lat: 47.1\n    lon: 4.8\n") {
		t.Errorf("écrit :\n%s", out)
	}
	e.Foot.Lat = 91
	if applySector(root.Content[0], e) == nil {
		t.Error("latitude 91 acceptée")
	}
}
