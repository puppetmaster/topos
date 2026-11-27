package editor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Publication depuis l'éditeur : réglages écrits dans topo.yaml (adresse avec jeton
// refusée), site construit puis poussé sur la branche d'un dépôt nu local ; une
// publication sans réglages est refusée.
func TestPublishAPI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	s, dir := newTestServer(t)
	if w := do(s, "POST", "/api/publish", nil, `{}`); w.Code != 400 {
		t.Fatalf("publication sans réglages : %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/publish/config", nil, `{"git":"https://u:ghp_x@github.com/a/b.git"}`); w.Code == 200 {
		t.Fatal("adresse avec jeton acceptée")
	}
	remote := filepath.Join(t.TempDir(), "site.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	var info struct {
		Config struct {
			Git, Branch string
			PDF         bool
		}
		TopoMTime string `json:"topo_mtime"`
	}
	histJSON(t, s, "POST", "/api/publish/config", `{"git":"`+remote+`","branch":"pages"}`, &info)
	if info.Config.Git != remote || info.Config.Branch != "pages" || info.TopoMTime == "" {
		t.Fatalf("réglages : %+v", info)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); !strings.HasPrefix(string(b), "title: T\n") || !strings.Contains(string(b), "branch: pages") {
		t.Errorf("topo.yaml : %s", b)
	}

	if w := do(s, "POST", "/api/publish", nil, `{}`); w.Code != 202 {
		t.Fatalf("publication : %d %s", w.Code, w.Body)
	}
	var st struct {
		Job struct {
			State, Error string
			Result       struct{ Files int }
		}
	}
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		histJSON(t, s, "GET", "/api/publish", "", &st)
		if st.Job.State != "running" {
			break
		}
	}
	if st.Job.State != "done" || st.Job.Result.Files == 0 {
		t.Fatalf("publication : %+v", st.Job)
	}
	out, err := exec.Command("git", "-C", remote, "ls-tree", "--name-only", "pages").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "index.html") || !strings.Contains(string(out), ".nojekyll") {
		t.Errorf("branche publiée : %v %s", err, out)
	}

	// réglages retirés
	histJSON(t, s, "POST", "/api/publish/config", `{"git":""}`, nil)
	if b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); strings.Contains(string(b), "publish") {
		t.Errorf("réglages non retirés : %s", b)
	}
}
