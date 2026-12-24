package model

import (
	"strconv"
	"strings"
	"testing"
)

// Une voie qui porte le nom d'une voie neuve dans une autre langue que celle du topo (l'éditeur l'écrivait dans la
// langue de l'interface) est signalée ; le nom par défaut de la langue du topo, non.
func TestCheckForeignDefaultName(t *testing.T) {
	cases := []struct {
		lang, name string
		warn       bool
	}{
		{"fr", "New route", true},
		{"fr", "Nouvelle voie", false},
		{"en", "Nouvelle voie", true},
		{"en", "New route", false},
		{"fr", "La fissure", false},
	}
	for _, c := range cases {
		dir := tree(t, map[string]string{"topo.yaml": "format: 6\ntitle: T\nlang: " + c.lang + "\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: " + strconv.Quote(c.name) + ", grade: 6a }\n"})
		tp, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(issues(tp), "voie neuve"); got != c.warn {
			t.Errorf("topo %s, voie %q : avertissement %v (attendu %v)\n%s", c.lang, c.name, got, c.warn, issues(tp))
		}
	}
}
