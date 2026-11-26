// Package cipublication vérifie le modèle de workflow de publication automatique
// (docs/ci/publication.yml) et les scripts qu'il appelle. actionlint (voir
// `task ci:publication:check`) complète ces contrôles de cohérence propres au projet.
package cipublication

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const root = "../.."

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type workflow struct {
	On          map[string]any `yaml:"on"`
	Permissions map[string]string
	Concurrency struct {
		Group            string
		CancelInProgress bool `yaml:"cancel-in-progress"`
	}
	Jobs map[string]struct {
		TimeoutMinutes int `yaml:"timeout-minutes"`
		Permissions    map[string]string
		Steps          []struct {
			Name string
			Uses string
			Run  string
			Env  map[string]string
			With map[string]any
		}
	}
}

func loadWorkflow(t *testing.T) (workflow, string) {
	t.Helper()
	raw := read(t, "docs/ci/publication.yml")
	var w workflow
	if err := yaml.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf("YAML invalide : %v", err)
	}
	return w, raw
}

func TestWorkflowStructure(t *testing.T) {
	w, _ := loadWorkflow(t)
	for _, trig := range []string{"push", "workflow_dispatch", "repository_dispatch"} {
		if _, ok := w.On[trig]; !ok {
			t.Errorf("déclencheur %q absent", trig)
		}
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		t.Errorf("permissions globales : %v, attendu contents: read seul", w.Permissions)
	}
	if w.Concurrency.Group == "" || !w.Concurrency.CancelInProgress {
		t.Errorf("concurrency : groupe et cancel-in-progress: true requis, reçu %+v", w.Concurrency)
	}
	if len(w.Jobs) == 0 {
		t.Fatal("aucun job")
	}
	for name, j := range w.Jobs {
		if j.TimeoutMinutes <= 0 || j.TimeoutMinutes > 120 {
			t.Errorf("job %s : timeout-minutes %d hors de ]0 ; 120]", name, j.TimeoutMinutes)
		}
		for p, v := range j.Permissions {
			if v == "write" {
				t.Errorf("job %s : permission %s: write interdite", name, p)
			}
		}
	}
}

// Toute action est épinglée par SHA de commit complet, avec la version en commentaire.
func TestActionsPinned(t *testing.T) {
	_, raw := loadWorkflow(t)
	pinned := regexp.MustCompile(`^\s*(?:- )?uses: [\w./-]+@[0-9a-f]{40} # v\d+(\.\d+)*\s*$`)
	n := 0
	for _, line := range strings.Split(raw, "\n") {
		if !strings.Contains(line, "uses:") || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		n++
		if !pinned.MatchString(line) {
			t.Errorf("action non épinglée par SHA + commentaire de version : %q", strings.TrimSpace(line))
		}
	}
	if n == 0 {
		t.Error("aucune action trouvée")
	}
}

// Pas d'expression contrôlable de l'extérieur ni de secret directement dans un script :
// tout passe par env: (injection de commande, fuite dans les logs).
func TestNoUntrustedExpressionInRun(t *testing.T) {
	w, _ := loadWorkflow(t)
	bad := regexp.MustCompile(`\$\{\{[^}]*(secrets\.|inputs\.|github\.event|github\.head_ref|client_payload)[^}]*\}\}`)
	for name, j := range w.Jobs {
		for _, s := range j.Steps {
			if bad.MatchString(s.Run) {
				t.Errorf("job %s, étape %q : expression dangereuse dans run: (passer par env:)", name, s.Name)
			}
		}
	}
}

// Le jeton n'est exposé qu'aux étapes qui en ont besoin : jamais en env d'un job ou du workflow.
func TestSecretScope(t *testing.T) {
	_, raw := loadWorkflow(t)
	var top struct {
		Env  map[string]string
		Jobs map[string]struct{ Env map[string]string }
	}
	if err := yaml.Unmarshal([]byte(raw), &top); err != nil {
		t.Fatal(err)
	}
	check := func(where string, env map[string]string) {
		for k, v := range env {
			if strings.Contains(v, "secrets.") {
				t.Errorf("%s : %s expose un secret à toutes les étapes", where, k)
			}
		}
	}
	check("env global", top.Env)
	for n, j := range top.Jobs {
		check("job "+n, j.Env)
	}
}

// Version de Typst : source unique scripts/typst-release.env ; le workflow l'installe par le
// script et n'en code aucune autre ; la documentation la mentionne.
func TestTypstVersion(t *testing.T) {
	env := read(t, "scripts/typst-release.env")
	ver := regexp.MustCompile(`(?m)^TYPST_VERSION=(\d+\.\d+\.\d+)$`).FindStringSubmatch(env)
	sum := regexp.MustCompile(`(?m)^TYPST_LINUX_X86_64_SHA256=([0-9a-f]{64})$`).FindStringSubmatch(env)
	if ver == nil || sum == nil {
		t.Fatal("typst-release.env : TYPST_VERSION=X.Y.Z et TYPST_LINUX_X86_64_SHA256=<64 hex> attendus")
	}
	_, raw := loadWorkflow(t)
	if !strings.Contains(raw, "topos/scripts/install-typst.sh") {
		t.Error("le workflow doit installer Typst par scripts/install-typst.sh")
	}
	if regexp.MustCompile(`(?i)typst[ -@v]*\d+\.\d+\.\d+`).MatchString(raw) {
		t.Error("le workflow ne doit pas coder de version de Typst (source : typst-release.env)")
	}
	if !strings.Contains(read(t, "scripts/install-typst.sh"), "sha256sum --check") {
		t.Error("install-typst.sh doit vérifier la somme SHA-256")
	}
	if !strings.Contains(read(t, "README.md"), "Typst "+ver[1]) {
		t.Errorf("README : « Typst %s » doit y figurer (version attendue)", ver[1])
	}
	// Informatif : un typst local d'une autre version n'est pas une erreur.
	if out, err := exec.Command("typst", "--version").Output(); err == nil && !strings.HasPrefix(string(out), "typst "+ver[1]) {
		t.Logf("typst local : %s (version attendue du projet : %s)", strings.TrimSpace(string(out)), ver[1])
	}
}

// La logique de publication est partagée : le Taskfile et le workflow appellent le même script.
func TestSharedPublishScript(t *testing.T) {
	_, raw := loadWorkflow(t)
	if !strings.Contains(raw, "topos/scripts/publish-pages.sh") {
		t.Error("le workflow doit appeler scripts/publish-pages.sh")
	}
	if !strings.Contains(read(t, "Taskfile.yml"), "scripts/publish-pages.sh") {
		t.Error("le Taskfile doit appeler scripts/publish-pages.sh")
	}
	for _, s := range []string{"scripts/publish-pages.sh", "scripts/install-typst.sh"} {
		fi, err := os.Stat(filepath.Join(root, s))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode()&0o111 == 0 {
			t.Errorf("%s n'est pas exécutable", s)
		}
	}
}
