package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func posterSite(t *testing.T, yaml string) (*Topo, *Site) {
	t.Helper()
	dir := t.TempDir()
	for p, c := range map[string]string{"topo.yaml": "format: 14\ntitle: T\n", "sites/a/site.yaml": yaml, "sites/a/sectors/01-mur.yaml": "name: Mur\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	top, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return top, top.Site("a")
}

// L'affiche s'écrit dans site.yaml en gardant le reste, se relit, et disparaît quand on la retire ; non fournie, elle reste.
func TestSavePoster(t *testing.T) {
	top, st := posterSite(t, "# mon site\nname: Alpha\nsectors: [01-mur.yaml]\n")
	if st.Poster != nil || top.PosterTopo("a") != nil {
		t.Fatal("affiche sans l'avoir demandée")
	}
	save := func(e SiteEdit) string {
		t.Helper()
		e.Name = "Alpha"
		if _, err := SaveSite(top.Dir, st, e, 0); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(st.Path)
		if err != nil {
			t.Fatal(err)
		}
		if top, err = Load(top.Dir); err != nil {
			t.Fatal(err)
		}
		st = top.Site("a")
		return string(b)
	}
	if y := save(SiteEdit{PosterSet: true, Poster: &Poster{}}); !strings.Contains(y, "poster: {}") || st.Poster == nil {
		t.Errorf("affiche sans réglage : %s", y)
	}
	y := save(SiteEdit{PosterSet: true, Poster: &Poster{Credit: "Marie", Style: Poster1955, Sectors: map[string][2]float64{"mur": {0.25, 1}}}})
	for _, want := range []string{"# mon site", "credit: Marie", `style: "1955"`, "mur: [0.25, 1.0]"} {
		if !strings.Contains(y, want) {
			t.Errorf("sans %q :\n%s", want, y)
		}
	}
	if p := st.Poster; p == nil || p.Sectors["mur"] != [2]float64{0.25, 1} || p.Style != Poster1955 {
		t.Errorf("relue : %+v", p)
	}
	if st.FormatNeeded() != FormatPoster {
		t.Errorf("format : %d", st.FormatNeeded())
	}
	if ts := top.PosterTopo("a"); ts == nil || !strings.HasSuffix(ts.FileBase(), "-a-affiche") {
		t.Errorf("topo de l'affiche : %+v", ts)
	}
	if y := save(SiteEdit{}); !strings.Contains(y, "poster:") {
		t.Errorf("affiche perdue par un enregistrement qui n'en parle pas :\n%s", y)
	}
	if y := save(SiteEdit{PosterSet: true}); strings.Contains(y, "poster") {
		t.Errorf("affiche non retirée :\n%s", y)
	}
}

func TestPosterValidate(t *testing.T) {
	for _, p := range []*Poster{{Style: "affreux"}, {Credit: "a\nb"}, {Sectors: map[string][2]float64{"mur": {1.2, 0}}}, {Sectors: map[string][2]float64{"../x": {0, 0}}}} {
		if p.Validate() == nil {
			t.Errorf("acceptée : %+v", p)
		}
	}
	if err := (*Poster)(nil).Validate(); err != nil {
		t.Error(err)
	}
}
