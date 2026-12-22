package model

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// Un secteur neuf n'a pas de description : un texte factice partirait tel quel dans le PDF et la page web.
func TestSectorTemplateNoPlaceholderDescription(t *testing.T) {
	for _, example := range []bool{false, true} {
		var s struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if err := yaml.Unmarshal([]byte(SectorTemplate("Mur d'essai : bas", example)), &s); err != nil {
			t.Fatal(err)
		}
		if s.Name != "Mur d'essai : bas" || s.Description != "" {
			t.Errorf("example=%v : nom %q, description %q", example, s.Name, s.Description)
		}
	}
}
