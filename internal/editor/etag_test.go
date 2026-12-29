package editor

import (
	"net/http"
	"regexp"
	"strings"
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

// Les scripts et feuilles de style de la page portent leur empreinte : le navigateur les garde sans rien redemander. Sans
// empreinte, ou avec celle d'une autre version, ils sont vérifiés à chaque fois.
func TestEditorAssetsImmutable(t *testing.T) {
	s, _ := newTestServer(t)
	cache := func(u string, hdr map[string]string) string {
		w := do(s, "GET", u, hdr, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s : %d", u, w.Code)
		}
		return w.Header().Get("Cache-Control")
	}
	i18nURL := map[string]string{}
	for _, lang := range []string{"fr", "en"} {
		hdr := map[string]string{"Accept-Language": lang}
		page := do(s, "GET", "/edit", hdr, "").Body.String()
		urls := regexp.MustCompile(`(?:src|href)="(/_edit/[^"]+)"`).FindAllStringSubmatch(page, -1)
		if len(urls) < 40 {
			t.Fatalf("%d fichiers dans la page", len(urls))
		}
		for _, u := range urls {
			if cc := cache(u[1], hdr); !strings.Contains(cc, "immutable") {
				t.Errorf("%s : Cache-Control %q", u[1], cc)
			}
			if strings.Contains(u[1], "i18n.js") {
				i18nURL[lang] = u[1]
			}
		}
	}
	if i18nURL["fr"] == i18nURL["en"] {
		t.Error("i18n.js : même adresse en français et en anglais, le navigateur garderait la mauvaise langue")
	}
	for _, u := range []string{"/_edit/edit.js", "/_edit/edit.js?v=ancienne", "/_edit/i18n.js", "/_edit/i18n.js?v=ancienne"} {
		if cc := cache(u, nil); cc != "no-cache" {
			t.Errorf("%s : Cache-Control %q", u, cc)
		}
	}
}
