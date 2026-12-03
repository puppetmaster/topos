package editor

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Workflow de publication automatique : YAML valide, valeurs à leur place, clé d'hôte de
// GitHub épinglée, secret jamais affiché. TOPO_WORKFLOW_SAMPLE=<fichier> l'écrit (pour
// actionlint : task ci:publication:check).
func TestWorkflowRender(t *testing.T) {
	b, err := renderWorkflow(workflowData{Title: "Topo du Beaunois", File: ".github/workflows/topo-site-beaunois.yml", Secret: "TOPO_SITE_KEY_BEAUNOIS",
		TopoPath: "data/topos/beaunois", SiteRepo: "moi/beaunois-site", PagesBranch: "gh-pages", DataBranch: "main", ToposRef: "v0.9.1",
		BuildFlag: "-site-pdf", HostKey: githubHostKey})
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		On struct {
			Push struct{ Branches []string }
		} `yaml:"on"`
		Jobs map[string]struct {
			Steps []struct {
				Name, Run string
				With      map[string]any
			}
		}
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatalf("YAML : %v\n%s", err, b)
	}
	if len(wf.On.Push.Branches) != 1 || wf.On.Push.Branches[0] != "main" {
		t.Errorf("déclencheur : %+v", wf.On)
	}
	s := string(b)
	for _, want := range []string{"ref: v0.9.1", "check data/topos/beaunois", "build data/topos/beaunois -site-pdf", "git@github.com:moi/beaunois-site.git",
		"${{ secrets.TOPO_SITE_KEY_BEAUNOIS }}", "StrictHostKeyChecking=yes", githubHostKey} {
		if !strings.Contains(s, want) {
			t.Errorf("absent du workflow : %q", want)
		}
	}
	if strings.Contains(s, "echo \"$SITE_KEY") || strings.Contains(s, "set -x") {
		t.Error("le secret pourrait être affiché")
	}
	if p := os.Getenv("TOPO_WORKFLOW_SAMPLE"); p != "" {
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
