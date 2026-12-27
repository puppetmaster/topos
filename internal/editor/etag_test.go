package editor

import (
	"net/http"
	"testing"
)

// Un fichier de l'éditeur que le navigateur a déjà n'est pas renvoyé : 304, sans contenu.
func TestEditorAssetsETag(t *testing.T) {
	s, _ := newTestServer(t)
	for _, u := range []string{"/_edit/edit.js", "/_edit/edit.css", "/_edit/fonts/Kalam-Bold.woff2"} {
		w := do(s, "GET", u, nil, "")
		tag := w.Header().Get("ETag")
		if w.Code != http.StatusOK || tag == "" {
			t.Fatalf("%s : %d, ETag %q", u, w.Code, tag)
		}
		if w := do(s, "GET", u, map[string]string{"If-None-Match": tag}, ""); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
			t.Errorf("%s déjà connu : %d, %d octets", u, w.Code, w.Body.Len())
		}
		if w := do(s, "GET", u, map[string]string{"If-None-Match": `"ancienne"`}, ""); w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Errorf("%s modifié depuis : %d, %d octets", u, w.Code, w.Body.Len())
		}
	}
}
