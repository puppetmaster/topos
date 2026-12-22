package editor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
)

// Dépôts existants : la liste ne garde que ceux où le compte peut écrire ; le site se
// règle sur un dépôt public existant (jamais privé, absent ou en lecture seule).
func TestPublishExistingRepos(t *testing.T) {
	repos := map[string]map[string]any{}
	add := func(n string, priv, push bool) {
		repos[n] = map[string]any{"name": n, "full_name": "grimpeur/" + n, "private": priv,
			"owner": map[string]string{"login": "grimpeur"}, "permissions": map[string]bool{"push": push}}
	}
	add("site", false, true)
	add("donnees", true, true)
	add("lecture", false, false)
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /user/repos", func(w http.ResponseWriter, r *http.Request) {
		var out []any
		for _, n := range []string{"site", "donnees", "lecture"} {
			out = append(out, repos[n])
		}
		js(w, 200, out)
	})
	mux.HandleFunc("GET /repos/grimpeur/{n}", func(w http.ResponseWriter, r *http.Request) {
		if x, ok := repos[r.PathValue("n")]; ok {
			js(w, 200, x)
			return
		}
		js(w, 404, map[string]string{"message": "Not Found"})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	s, dir := newTestServer(t)
	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	s.gh.cfg = &GitHubOptions{ClientID: "cid", Store: store, Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()}}
	if err := store.Save(github.Account{Login: "grimpeur", Token: "jeton"}); err != nil {
		t.Fatal(err)
	}

	var list struct{ Repos []struct{ Repo string } }
	histJSON(t, s, "GET", "/api/forge/repos", "", &list)
	if len(list.Repos) != 2 || list.Repos[0].Repo != "grimpeur/site" || list.Repos[1].Repo != "grimpeur/donnees" {
		t.Fatalf("dépôts où écrire : %+v", list.Repos)
	}

	for body, want := range map[string]string{
		`{"repo":"grimpeur/donnees"}`: "privé",
		`{"repo":"grimpeur/lecture"}`: "ne peut pas écrire",
		`{"repo":"grimpeur/absent"}`:  "n'existe pas",
		`{"repo":"site"}`:             "compte/nom",
	} {
		w := do(s, "POST", "/api/publish/site", nil, body)
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s : %d %s", body, w.Code, w.Body)
		}
	}
	if w := do(s, "POST", "/api/publish/site", nil, `{"repo":"grimpeur/site"}`); w.Code != 200 {
		t.Fatalf("site : %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "topo.yaml"))
	if !strings.Contains(string(b), "https://github.com/grimpeur/site.git") || strings.Contains(string(b), "branch:") {
		t.Errorf("topo.yaml : %s", b)
	}
}

func TestFixOfDataRepo(t *testing.T) {
	if fixOf(history.ErrUnrelated) != fixDataRepo || fixOf(&history.NoBranchError{Branch: "main", Branches: []string{"master"}}) != fixDataRepo {
		t.Error("dépôt de données sans lien : remède")
	}
	if f := fixOf(&history.NoBranchError{Branch: "essai", Branches: []string{"main"}, Related: []string{"main"}}); f != fixBranch {
		t.Errorf("même topo, autre branche : %q", f)
	}
}
