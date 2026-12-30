package theme

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// « 1955 » est un nom qui se lit aussi comme un nombre : avec ou sans guillemets, c'est le style, dans topo.yaml comme
// en base d'un thème local.
func TestVariant1955Name(t *testing.T) {
	for _, y := range []string{"theme: 1955\n", "theme: \"1955\"\n"} {
		var d struct {
			Theme string `yaml:"theme"`
		}
		dec := yaml.NewDecoder(strings.NewReader(y))
		dec.KnownFields(true)
		if err := dec.Decode(&d); err != nil || !IsVariant(d.Theme) {
			t.Errorf("%q : %q (%v)", y, d.Theme, err)
		}
	}
	for _, y := range []string{"base: 1955\n", "base: \"1955\"\n"} {
		th, err := FromYAML([]byte(y))
		if err != nil || !th.Look.Schema || th.Routes.Font == "" {
			t.Errorf("%q : %+v (%v)", y, th, err)
		}
	}
}
