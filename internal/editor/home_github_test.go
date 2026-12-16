package editor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/github"
)

// Connexion GitHub depuis l'accueil (assistant « Ouvrir depuis GitHub ») jusqu'au compte
// rangé : la fin de la connexion arrêtait l'application (journal de l'accueil absent).
func TestHomeGitHubLoginCompletes(t *testing.T) {
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/device/code", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]any{"device_code": "dev", "user_code": "WXYZ-0002", "verification_uri": "https://github.com/login/device", "expires_in": 600, "interval": 1})
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]string{"access_token": "gho_accueil"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]string{"login": "grimpeur"})
	})
	fake := httptest.NewServer(mux)
	defer fake.Close()

	store := &github.Store{Path: filepath.Join(t.TempDir(), "github.json")}
	h := HomeHandler(HomeOptions{GitHub: &GitHubOptions{ClientID: "cid", Store: store,
		Client: &github.Client{Web: fake.URL, API: fake.URL, HTTP: fake.Client()}}})
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if method != http.MethodGet {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(HomeHeader, "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("POST", "/action/github/login", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), "WXYZ-0002") {
		t.Fatalf("connexion commencée : %d %s", w.Code, w.Body)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if a, _ := store.Load(); a != nil && a.Login == "grimpeur" {
			// le compte est rangé avant le message du journal : laisser la fin s'exécuter
			time.Sleep(200 * time.Millisecond)
			if w := call("GET", "/action/github", ""); !strings.Contains(w.Body.String(), "grimpeur") {
				t.Fatalf("compte : %s", w.Body)
			}
			return
		}
	}
	t.Fatal("compte jamais rangé")
}
