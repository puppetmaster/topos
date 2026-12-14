package editor

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// API des conflits : la liste montre le fichier modifié des deux côtés, puis le choix « theirs »
// fusionne et envoie ; un choix invalide est refusé.
func TestDataResolveAPI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	s, dir := newTestServer(t)
	s.gh.cfg = &GitHubOptions{ClientID: "x", Store: &github.Store{Path: filepath.Join(t.TempDir(), "g.json")}, Client: github.New()}
	bare := filepath.Join(t.TempDir(), "d.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	repo, err := history.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = repo.SetRemote(bare)
	if _, err := s.syncData(t.Context(), func(string) {}); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	run := func(d string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", d, "-c", "user.name=x", "-c", "user.email=x@x"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if out, err := exec.Command("git", "clone", "-q", bare, other).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(other, "topo.yaml"), []byte("title: Ailleurs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(other, "commit", "-qam", "ailleurs")
	run(other, "push", "-q", "origin", "main")
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: Ici\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.syncData(t.Context(), func(string) {}); err == nil {
		t.Fatal("conflit attendu")
	}
	var c struct{ Files []history.ConflictFile }
	histJSON(t, s, "GET", "/api/github/data/conflicts", "", &c)
	if len(c.Files) != 1 || c.Files[0].Path != "topo.yaml" || !strings.Contains(c.Files[0].Mine, "Ici") || !strings.Contains(c.Files[0].Theirs, "Ailleurs") {
		t.Fatalf("conflits : %+v", c.Files)
	}
	if w := do(s, "POST", "/api/github/data/resolve", nil, `{"choices":{"topo.yaml":"les deux"}}`); w.Code != 400 {
		t.Errorf("choix invalide : %d", w.Code)
	}
	w := do(s, "POST", "/api/github/data/resolve", nil, `{"choices":{"topo.yaml":"theirs"}}`)
	var res struct{ Result history.SyncResult }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Result.Pushed == 0 {
		t.Fatalf("résolution : %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.Contains(string(b), "Ailleurs") {
		t.Errorf("topo.yaml : %s", b)
	}
}
