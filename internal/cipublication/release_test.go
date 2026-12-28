package cipublication

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scripts/release-version.sh : une version n'est proposée que si la poussée vient de l'ajouter au CHANGELOG, qu'elle
// n'est pas étiquetée et que rien n'attend sous « Non publié ».
func TestReleaseVersion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git introuvable")
	}
	script, err := filepath.Abs(filepath.Join(root, "scripts/release-version.sh"))
	if err != nil {
		t.Fatal(err)
	}
	const (
		old     = "# Journal\n\n## [Non publié]\n\n### Corrigé\n- Un bug.\n\n## [1.2.0] - 2026-01-01\n- Avant.\n"
		release = "# Journal\n\n## [Non publié]\n\n## [1.2.1] - 2026-01-02\n\n### Corrigé\n- Un bug.\n\n## [1.2.0] - 2026-01-01\n- Avant.\n"
	)
	tests := []struct {
		name, event, before, after, tag string
		want                            string
		fail                            bool
	}{
		{name: "nouvelle version", event: "push", before: old, after: release, want: "v1.2.1"},
		{name: "simple ajout au journal", event: "push", before: release, after: strings.Replace(release, "- Avant.", "- Avant, corrigé.", 1)},
		{name: "déjà étiquetée", event: "push", before: old, after: release, tag: "v1.2.1"},
		{name: "changements non publiés", event: "push", before: old, after: strings.Replace(release, "## [1.2.1]", "- Oublié.\n\n## [1.2.1]", 1), fail: true},
		{name: "à la main", event: "workflow_dispatch", before: release, after: release + "\n", want: "v1.2.1"},
		{name: "à la main, déjà étiquetée", event: "workflow_dispatch", before: release, after: release + "\n", tag: "v1.2.1", fail: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
				cmd.Dir = dir
				b, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v : %v\n%s", args, err, b)
				}
				return strings.TrimSpace(string(b))
			}
			commit := func(s string) string {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
				git("add", "CHANGELOG.md")
				git("commit", "-qm", "journal")
				return git("rev-parse", "HEAD")
			}
			git("init", "-q")
			git("remote", "add", "origin", dir) // le dépôt est son propre distant : ls-remote y lit ses tags
			before := commit(tt.before)
			commit(tt.after)
			if tt.tag != "" {
				git("tag", "-a", tt.tag, "-m", tt.tag)
			}
			out := filepath.Join(dir, "output")
			cmd := exec.Command("bash", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GITHUB_EVENT_NAME="+tt.event, "BEFORE="+before, "GITHUB_OUTPUT="+out)
			b, err := cmd.CombinedOutput()
			if (err != nil) != tt.fail {
				t.Fatalf("erreur %v, échec attendu : %v\n%s", err, tt.fail, b)
			}
			if tt.fail {
				return
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if want := "version=" + tt.want + "\n"; string(got) != want {
				t.Errorf("sortie %q, %q attendu\n%s", got, want, b)
			}
		})
	}
}

// Le job qui publie passe toujours par l'environnement « publication », dont le délai ou l'approbation est vérifié avant lui.
func TestReleaseNeedsApproval(t *testing.T) {
	raw := read(t, ".github/workflows/release.yml")
	for _, want := range []string{"environment: publication", "needs: version", `.type == "wait_timer"`, `.type == "required_reviewers"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("release.yml : %q absent", want)
		}
	}
	if strings.Count(raw, "contents: write") != 1 {
		t.Error("release.yml : un seul job, celui qui attend l'accord, peut écrire dans le dépôt")
	}
}
