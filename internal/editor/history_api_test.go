package editor

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func histJSON(t *testing.T, s *Server, method, url, body string, out any) {
	t.Helper()
	w := do(s, method, url, nil, body)
	if w.Code != 200 {
		t.Fatalf("%s %s : %d %s", method, url, w.Code, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}

// Historique d'un topo autonome : activation, modifications non versionnées et leur
// diff lisible, version explicite, journal du secteur avec résumés, retour arrière.
func TestHistoryAPI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	s, dir := newTestServer(t)
	sector := filepath.Join(dir, "sectors", "01-a.yaml")
	orig, _ := os.ReadFile(sector)

	var st histStatus
	histJSON(t, s, "GET", "/api/history/status", "", &st)
	if st.Enabled || !st.CanInit {
		t.Fatalf("avant activation : %+v", st)
	}
	histJSON(t, s, "POST", "/api/history/init", "{}", &st)
	if !st.Enabled || st.Last == nil || st.Last.Subject != "Première version" || len(st.Changes) != 0 {
		t.Fatalf("après activation : %+v", st)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".gitignore")); err != nil || !strings.Contains(string(b), ".corbeille/") {
		t.Errorf(".gitignore : %q %v", b, err)
	}

	// une voie modifiée, une ajoutée
	if err := os.WriteFile(sector, []byte("name: A\nroutes:\n  - num: \"1\"\n    name: V\n    grade: 6a\n  - num: \"2\"\n    name: W\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	histJSON(t, s, "GET", "/api/history/status", "", &st)
	if len(st.Changes) != 1 || st.Changes[0].Path != "sectors/01-a.yaml" || st.Changes[0].State != "M" {
		t.Fatalf("modifications : %+v", st.Changes)
	}
	var diff struct{ Summary string }
	histJSON(t, s, "GET", "/api/history/diff?path=sectors/01-a.yaml", "", &diff)
	if diff.Summary != "1 voie ajoutée, 1 voie modifiée" {
		t.Errorf("diff non versionné : %q", diff.Summary)
	}

	histJSON(t, s, "POST", "/api/history/version", `{"message":"Cotation de V, voie W"}`, nil)
	var log struct {
		Versions []struct {
			Hash, Subject, Summary string
		}
	}
	histJSON(t, s, "GET", "/api/history/log?path=sectors/01-a.yaml", "", &log)
	if len(log.Versions) != 2 || log.Versions[0].Subject != "Cotation de V, voie W" || log.Versions[0].Summary != "1 voie ajoutée, 1 voie modifiée" {
		t.Fatalf("journal : %+v", log.Versions)
	}

	// retour à la première version : fichier rétabli et retour versionné
	first := log.Versions[1].Hash
	histJSON(t, s, "POST", "/api/history/restore", `{"hash":"`+first+`","path":"sectors/01-a.yaml"}`, nil)
	if b, _ := os.ReadFile(sector); string(b) != string(orig) {
		t.Errorf("après retour : %q", b)
	}
	histJSON(t, s, "GET", "/api/history/status", "", &st)
	if len(st.Changes) != 0 || st.Last == nil || !strings.HasPrefix(st.Last.Subject, "Retour à la version du") {
		t.Errorf("après retour : %+v", st)
	}

	// retour à la dernière version quand le secteur a changé depuis : l'état actuel est versionné d'abord
	histJSON(t, s, "GET", "/api/history/log?path=sectors/01-a.yaml", "", &log)
	n, last := len(log.Versions), log.Versions[0].Hash
	if err := os.WriteFile(sector, []byte("name: A\nroutes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	histJSON(t, s, "POST", "/api/history/restore", `{"hash":"`+last+`","path":"sectors/01-a.yaml"}`, nil)
	if b, _ := os.ReadFile(sector); string(b) != string(orig) {
		t.Errorf("après retour à la dernière version : %q", b)
	}
	histJSON(t, s, "GET", "/api/history/log?path=sectors/01-a.yaml", "", &log)
	if len(log.Versions) != n+2 {
		t.Errorf("retour à la dernière version : %d versions, attendu %d (état d'avant, puis retour)", len(log.Versions), n+2)
	}

	// garde-fous
	if w := do(s, "GET", "/api/history/log?path=../../etc/passwd", nil, ""); w.Code != 403 {
		t.Errorf("chemin hors espace : %d", w.Code)
	}
	if w := do(s, "POST", "/api/history/restore", nil, `{"hash":"0000000","path":"sectors/01-a.yaml"}`); w.Code != 404 {
		t.Errorf("version inconnue : %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/history/version", map[string]string{"Origin": "http://evil.example"}, `{}`); w.Code == 200 {
		t.Error("écriture d'une autre origine acceptée")
	}
}

// Version automatique : des modifications stables depuis le délai de calme sont versionnées
// avec un message qui nomme le secteur ; à l'arrêt, ce qui reste l'est aussi.
func TestAutoVersion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	s, dir := newTestServer(t)
	histJSON(t, s, "POST", "/api/history/init", "{}", nil)
	s.opts.AutoVersion = 200 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.autoVersionLoop(ctx); close(done) }()
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte("name: A\nroutes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var st histStatus
	for time.Now().Before(deadline) {
		st = s.historyStatus()
		if len(st.Changes) == 0 && st.Last != nil && st.Last.Subject != "Première version" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st.Last == nil || st.Last.Subject != "Modifications : A" {
		t.Fatalf("version automatique : %+v", st)
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cancel()
	<-done
	if st = s.historyStatus(); len(st.Changes) != 0 || st.Last.Subject != "Modifications : topo" {
		t.Errorf("à l'arrêt : %+v", st)
	}
}
