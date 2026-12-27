package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestPlanMontage : la vue d'ensemble assemblée ne pose que les photos de sous-secteur libres (ou déjà placées dans
// elle) ; un secteur qui a une vraie vue d'ensemble, ou aucune photo de sous-secteur, n'en a pas.
func TestPlanMontage(t *testing.T) {
	zoomIn := func(of string) *Zoom { return &Zoom{Of: of, Rect: [4]float64{0, 0, 0.5, 1}} }
	cases := []struct {
		name    string
		photos  []Photo
		sources []string
		has     bool // vue déjà assemblée
		err     string
		needs   bool
	}{
		{name: "aucune photo", err: "aucune photo de sous-secteur"},
		{name: "vraie vue d'ensemble", photos: []Photo{{ID: "large"}, {ID: "g", Part: "Gauche"}}, err: "déjà une vue d'ensemble"},
		{name: "sous-secteurs libres", photos: []Photo{{ID: "g", Part: "Gauche"}, {ID: "d", Part: "Droite"}},
			sources: []string{"g", "d"}, needs: true},
		{name: "déjà assemblée", photos: []Photo{{ID: "s-ensemble"}, {ID: "g", Part: "Gauche", Zoom: zoomIn("s-ensemble")},
			{ID: "d", Part: "Droite", Zoom: zoomIn("s-ensemble")}}, sources: []string{"g", "d"}, has: true},
		{name: "nouvelle photo à placer", photos: []Photo{{ID: "s-ensemble"}, {ID: "g", Part: "Gauche", Zoom: zoomIn("s-ensemble")},
			{ID: "n", Part: "Nouveau"}}, sources: []string{"g", "n"}, has: true, needs: true},
		// une photo zoomée dans une autre photo (pas la vue assemblée) n'est pas posée
		{name: "zoom ailleurs", photos: []Photo{{ID: "g", Part: "Gauche"}, {ID: "z", Part: "Gauche", Zoom: zoomIn("g")}},
			sources: []string{"g"}, needs: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &Sector{Slug: "s", Photos: c.photos}
			pl, err := s.PlanMontage()
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("erreur %v, attendu « %s »", err, c.err)
				}
				if s.NeedsMontage() {
					t.Error("NeedsMontage vrai sans plan possible")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if pl.ID != "s-ensemble" || (pl.Existing != nil) != c.has {
				t.Errorf("plan %q, existante %v", pl.ID, pl.Existing != nil)
			}
			var got []string
			for _, p := range pl.Sources {
				got = append(got, p.ID)
			}
			if strings.Join(got, ",") != strings.Join(c.sources, ",") {
				t.Errorf("photos posées %v, attendu %v", got, c.sources)
			}
			if s.NeedsMontage() != c.needs {
				t.Errorf("NeedsMontage = %v", !c.needs)
			}
		})
	}
}

// TestApplyMontage : la vue assemblée est ajoutée en tête des photos, chaque photo posée reçoit son cadre ; une
// seconde fois, seul le fichier change. Cadre invalide ou photo inconnue : refusé, fichier intact.
func TestApplyMontage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	src := "name: S\nphotos:\n  - id: g\n    file: ../images/g.jpg\n    part: Gauche\n  - id: d\n    file: ../images/d.jpg\n    part: Droite\nroutes:\n  - num: \"1\"\n    name: V\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := func() int64 {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return st.ModTime().UnixNano()
	}
	read := func() []Photo {
		var s struct {
			Photos []Photo `yaml:"photos"`
		}
		b, _ := os.ReadFile(path)
		if err := yaml.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		return s.Photos
	}
	rects := map[string][4]float64{"g": {0, 0, 0.5, 1}, "d": {0.5, 0, 0.5, 1}}

	for _, bad := range []map[string][4]float64{{"g": {0.8, 0, 0.5, 1}}, {"x": {0, 0, 0.5, 1}}} {
		if _, err := ApplyMontage(path, "s-ensemble", "../images/s-ensemble.jpg", bad, mt()); err == nil {
			t.Errorf("%v accepté", bad)
		}
	}
	if b, _ := os.ReadFile(path); string(b) != src {
		t.Fatalf("fichier modifié par un refus :\n%s", b)
	}

	if _, err := ApplyMontage(path, "s-ensemble", "../images/s-ensemble.jpg", rects, mt()); err != nil {
		t.Fatal(err)
	}
	ps := read()
	if len(ps) != 3 || ps[0].ID != "s-ensemble" || ps[0].File != "../images/s-ensemble.jpg" {
		t.Fatalf("vue assemblée pas en tête : %+v", ps)
	}
	for _, p := range ps[1:] {
		if p.Zoom == nil || p.Zoom.Of != "s-ensemble" || p.Zoom.Rect != rects[p.ID] || p.Part == "" {
			t.Errorf("photo %s : %+v", p.ID, p)
		}
	}

	// refaite : même vue, nouveau fichier, rien d'ajouté
	if _, err := ApplyMontage(path, "s-ensemble", "../images/s-ensemble-2.jpg", rects, mt()); err != nil {
		t.Fatal(err)
	}
	if ps := read(); len(ps) != 3 || ps[0].File != "../images/s-ensemble-2.jpg" {
		t.Errorf("seconde fois : %+v", ps)
	}

	// date périmée : refusé (le fichier a changé depuis sa lecture)
	if _, err := ApplyMontage(path, "s-ensemble", "../images/x.jpg", rects, 1); err == nil {
		t.Error("date périmée acceptée")
	}
}
