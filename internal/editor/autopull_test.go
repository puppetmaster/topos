package editor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Récupération automatique : une version faite ailleurs est fusionnée (rien n'est
// envoyé) et data.pull le dit ; une modification en cours la fait attendre ; un conflit
// ne change rien et est signalé.
func TestAutoPull(t *testing.T) {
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
	topoYAML := func(d string) string {
		b, _ := os.ReadFile(filepath.Join(d, "topo.yaml"))
		return string(b)
	}
	setTitle := func(d, title string) {
		t.Helper()
		y := topoYAML(d)
		i := strings.Index(y, "title:")
		j := strings.IndexByte(y[i:], '\n')
		if err := os.WriteFile(filepath.Join(d, "topo.yaml"), []byte(y[:i]+"title: "+title+y[i+j:]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pull := func() pullState {
		t.Helper()
		var d struct{ Pull *pullState }
		histJSON(t, s, "GET", "/api/github/data", "", &d)
		if d.Pull == nil {
			t.Fatal("data.pull absent")
		}
		return *d.Pull
	}
	setTitle(other, "Ailleurs")
	run(other, "commit", "-qam", "ailleurs")
	run(other, "push", "-q", "origin", "main")

	// modification en cours ici (autre fichier suivi) : la fusion attend
	sec := filepath.Join(dir, "sectors")
	entries, _ := os.ReadDir(sec)
	if len(entries) == 0 {
		t.Fatal("aucun secteur dans le topo de test")
	}
	secFile := filepath.Join(sec, entries[0].Name())
	orig, _ := os.ReadFile(secFile)
	if err := os.WriteFile(secFile, append(orig, []byte("# en cours\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s.autoPull(t.Context())
	if p := pull(); p.Phase != "" || p.Version.IsZero() || p.Latest.IsZero() {
		t.Fatalf("en cours, dates : %+v", p)
	}
	if p := pull(); p.Behind != 1 || p.Merged != 0 || p.Conflict || p.Error != "" || strings.Contains(topoYAML(dir), "Ailleurs") || !slices.Equal(p.By, []string{"x"}) {
		t.Fatalf("en cours : %+v", p)
	}
	// « Mettre à jour » : versionnée puis fusionnée, sans attendre
	if w := do(s, "POST", "/api/github/data/pull", nil, `{"save":true}`); w.Code != 202 {
		t.Fatalf("mise à jour : %d %s", w.Code, w.Body)
	}
	s.wg.Wait()
	if p := pull(); p.Merged != 1 || p.Behind != 0 || p.MergedAt == nil || p.Conflict || p.LastMerged != 1 || !slices.Equal(p.MergedBy, []string{"x"}) {
		t.Fatalf("fusion : %+v", p)
	}
	if !strings.Contains(topoYAML(dir), "title: Ailleurs") {
		t.Errorf("topo.yaml non fusionné : %s", topoYAML(dir))
	}
	if out, _ := exec.Command("git", "-C", bare, "log", "--format=%s", "main").Output(); strings.Count(string(out), "\n") != 2 {
		t.Errorf("la récupération a envoyé des versions :\n%s", out)
	}
	if p := pull(); p.Phase != "" || p.Version.IsZero() {
		t.Fatalf("après la fusion : %+v", p)
	}
	// rien de neuf : la date de la dernière fusion reste
	s.autoPull(t.Context())
	if p := pull(); p.Merged != 0 || p.MergedAt == nil || p.LastMerged != 1 || !slices.Equal(p.MergedBy, []string{"x"}) {
		t.Fatalf("rien de neuf : %+v", p)
	}

	// conflit : signalé, rien ne change
	if _, err := s.syncData(t.Context(), func(string) {}); err != nil {
		t.Fatal(err)
	}
	run(other, "pull", "-q")
	setTitle(other, "Ailleurs 2")
	run(other, "commit", "-qam", "ailleurs 2")
	run(other, "push", "-q", "origin", "main")
	setTitle(dir, "Ici")
	if _, err := s.versionAll(""); err != nil {
		t.Fatal(err)
	}
	s.autoPull(t.Context())
	if p := pull(); !p.Conflict || p.Merged != 0 {
		t.Fatalf("conflit : %+v", p)
	}
	if !strings.Contains(topoYAML(dir), "title: Ici") {
		t.Errorf("topo.yaml après conflit : %s", topoYAML(dir))
	}

	// dépôt injoignable : dit, avec la date de la version affichée
	_ = repo.SetRemote(bare + "-absent")
	s.autoPull(t.Context())
	if p := pull(); p.Error == "" || p.Phase != "" || p.Version.IsZero() || p.Auth {
		t.Fatalf("injoignable : %+v", p)
	}
	// compte déconnecté ou jeton refusé : l'échec vient de la connexion, la page propose de se reconnecter
	if !s.pullAuth(t.Context(), repo, fmt.Errorf("récupération : %w", history.ErrAccess)) {
		t.Error("accès refusé : se reconnecter attendu")
	}
	_ = repo.SetRemote("https://github.com/o/prive.git") // dépôt privé, aucun compte : GitHub le dit introuvable
	if !s.pullAuth(t.Context(), repo, errors.New("dépôt introuvable")) {
		t.Error("dépôt GitHub sans compte connecté : se reconnecter attendu")
	}
	if s.pullAuth(t.Context(), repo, fmt.Errorf("récupération : %w", history.ErrOffline)) {
		t.Error("réseau coupé : se reconnecter n'y changerait rien")
	}
	// reconnecté : la récupération repart aussitôt, le message d'échec s'en va
	_ = repo.SetRemote(bare)
	s.gh.setPull(pullState{Error: "accès refusé", Auth: true})
	s.accountConnected()
	s.wg.Wait()
	if p := pull(); p.Error != "" || p.Auth || p.Phase != "" || p.At.IsZero() {
		t.Fatalf("après la reconnexion : %+v", p)
	}
	// reconnecté pendant qu'une vérification partie sans le compte tourne encore (retour du navigateur) : elle échoue
	// après la connexion, et la suivante l'attend au lieu d'être oubliée
	s.gh.smu.Lock()
	s.accountConnected()
	time.Sleep(50 * time.Millisecond)
	s.gh.setPull(pullState{At: time.Now(), Error: "accès refusé", Auth: true})
	s.gh.smu.Unlock()
	s.wg.Wait()
	if p := pull(); p.Error != "" || p.Auth || p.Phase != "" || p.At.IsZero() {
		t.Fatalf("reconnexion pendant une vérification : %+v", p)
	}

	// envoi en cours (verrou pris) : la récupération passe son tour, une vérification annoncée est retirée
	s.gh.smu.Lock()
	c := &evClient{ch: make(chan string, 8)}
	s.pres.mu.Lock()
	s.pres.clients[c] = struct{}{}
	s.pres.mu.Unlock()
	s.setPhase(pullCheck, history.PullResult{})
	select { // les pages ouvertes de l'éditeur l'apprennent
	case m := <-c.ch:
		if m != `{"type":"data"}` {
			t.Errorf("annonce : %s", m)
		}
	default:
		t.Error("les pages de l'éditeur ne sont pas prévenues")
	}
	before := pull()
	s.autoPull(t.Context())
	s.gh.smu.Unlock()
	if after := pull(); after.At != before.At || after.Phase != "" {
		t.Error("récupération pendant un envoi")
	}
}
