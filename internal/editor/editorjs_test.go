package editor

import (
	"os/exec"
	"testing"
)

// TestEditorJS exécute avec node les tests de logique des scripts de page de l'éditeur (testdata/jsenv.js les charge
// dans un bac à sable, sans navigateur) : enregistrement automatique (autosave_test.js), état d'un secteur
// (sector_state_test.js), petites fonctions (helpers_test.js).
func TestEditorJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : logique de l'éditeur non vérifiée")
	}
	for _, f := range []string{"autosave_test.js", "sector_state_test.js", "helpers_test.js"} {
		t.Run(f, func(t *testing.T) {
			cmd := exec.Command(node, "testdata/"+f)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}
