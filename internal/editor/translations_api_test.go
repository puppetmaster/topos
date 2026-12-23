package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

func trServer(t *testing.T) (*Server, string) {
	files := twoSiteFiles()
	files["topo.yaml"] = "format: 5\ntitle: T\nlang: fr\nlangs: [en]\nintro: intro.md\n"
	files["intro.md"] = "Bonjour.\n"
	files["sites/a/site.yaml"] = "name: Alpha\ndescription: Falaise calcaire.\n"
	files["sites/a/i18n/en.yaml"] = "lang: en\ntexts:\n  X: X in English\n"
	return sitesServer(t, files)
}

type trView struct {
	Main      string
	Langs     []string
	Available []string
	Groups    []struct {
		Key, Title, Site string
		Entries          []struct {
			Text, Translation, From string
			Name, Review            bool
		}
	}
	Files []struct {
		Key, Translation string
		Exists, Stale    bool
	}
	Stats struct{ Total, Done, Review int }
}

func (v trView) entry(group, text string) (tr string, review bool, ok bool) {
	for _, g := range v.Groups {
		if g.Key != group {
			continue
		}
		for _, e := range g.Entries {
			if e.Text == text {
				return e.Translation, e.Review, true
			}
		}
	}
	return "", false, false
}

func TestAPITranslations(t *testing.T) {
	s, dir := trServer(t)
	var v trView
	getJSON(t, s, "/api/translations", 200, &v)
	if v.Main != "fr" || strings.Join(v.Langs, ",") != "en" || strings.Join(v.Available, ",") != "en" {
		t.Errorf("langues : %+v", v)
	}
	v = trView{}
	getJSON(t, s, "/api/translations?lang=en", 200, &v)
	if tr, _, ok := v.entry("sector/a/x", "X"); !ok || tr != "X in English" {
		t.Errorf("secteur X : %q %v", tr, ok)
	}
	if _, _, ok := v.entry("site/a", "Falaise calcaire."); !ok {
		t.Error("description du site absente")
	}
	if len(v.Files) != 1 || v.Files[0].Key != "intro" || v.Files[0].Exists {
		t.Errorf("fichiers : %+v", v.Files)
	}
	total := v.Stats.Total
	// une traduction écrite
	post(t, s, "/api/translations", `{"lang":"en","site":"a","text":"Falaise calcaire.","translation":"Limestone crag."}`, 200)
	b, _ := os.ReadFile(filepath.Join(dir, "sites/a/i18n/en.yaml"))
	if !strings.Contains(string(b), "Falaise calcaire.: Limestone crag.") {
		t.Errorf("fichier de traduction :\n%s", b)
	}
	// l'introduction traduite, puis retirée
	post(t, s, "/api/translations/file", `{"lang":"en","text":"Hello.\n"}`, 200)
	v = trView{}
	getJSON(t, s, "/api/translations?lang=en", 200, &v)
	if !v.Files[0].Exists || v.Files[0].Stale || v.Files[0].Translation != "Hello.\n" || v.Stats.Total != total || v.Stats.Done < 2 {
		t.Errorf("introduction traduite : %+v %+v", v.Files, v.Stats)
	}
	post(t, s, "/api/translations/file", `{"lang":"en","text":""}`, 200)
	if _, err := os.Stat(filepath.Join(dir, "intro.en.md")); !os.IsNotExist(err) {
		t.Errorf("intro.en.md non retiré : %v", err)
	}
	// langues refusées : la principale, une langue sans catalogue
	post(t, s, "/api/translations", `{"lang":"fr","text":"T","translation":"x"}`, 400)
	post(t, s, "/api/translations", `{"lang":"de","text":"T","translation":"x"}`, 400)
	getJSON(t, s, "/api/translations?lang=fr", 400, nil)
}

// Un texte modifié dans l'éditeur emporte sa traduction, marquée à revoir ; annuler la rend à jour.
func TestAPITranslationsFollowEdits(t *testing.T) {
	s, dir := trServer(t)
	p := filepath.Join(dir, "sites/a/sectors/01-x.yaml")
	save := func(name string) {
		post(t, s, "/api/site/a/sector/x", `{"mtime":"`+mtStr(t, p)+`","name":"`+name+`","description":"","routes":[`+routePost("1", "V", "")+`]}`, 200)
	}
	save("X nord")
	var v trView
	v = trView{}
	getJSON(t, s, "/api/translations?lang=en", 200, &v)
	if tr, review, ok := v.entry("sector/a/x", "X nord"); !ok || tr != "X in English" || !review {
		t.Errorf("après modification : %q %v %v", tr, review, ok)
	}
	if v.Stats.Review != 1 {
		t.Errorf("à revoir : %+v", v.Stats)
	}
	save("X")
	v = trView{}
	getJSON(t, s, "/api/translations?lang=en", 200, &v)
	if tr, review, _ := v.entry("sector/a/x", "X"); tr != "X in English" || review {
		t.Errorf("après retour : %q %v", tr, review)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites/a/i18n/en.yaml"))
	if string(b) != "lang: en\ntexts:\n  X: X in English\n" {
		t.Errorf("fichier après retour :\n%s", b)
	}
}

// PDF complet dans une autre langue publiée : le topo traduit, construit à la demande, servi par l'API.
func TestAPILangPDF(t *testing.T) {
	s, _ := trServer(t)
	var title string
	s.renderPDF = func(_ context.Context, rc *render.Context) error {
		title = rc.Topo.Sites[0].Sectors[0].Name
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, rc.Topo.FileBase()+".pdf", []byte("%PDF-1.7 en"), 0o644)
	}
	m := post(t, s, "/api/pdf", `{"lang":"en"}`, 200)
	url, _ := m["url"].(string)
	if !strings.HasPrefix(url, "/api/pdf/en?v=") || title != "X in English" {
		t.Fatalf("réponse %v, secteur rendu %q", m, title)
	}
	w := do(s, "GET", url, nil, "")
	if w.Code != 200 || w.Body.String() != "%PDF-1.7 en" || !strings.Contains(w.Header().Get("Content-Disposition"), `.en.pdf"`) {
		t.Fatalf("service : %d %s %v", w.Code, w.Body, w.Header())
	}
	post(t, s, "/api/pdf", `{"lang":"de"}`, 400)
	if w := do(s, "GET", "/api/pdf/de", nil, ""); w.Code != 404 {
		t.Errorf("langue non publiée : %d", w.Code)
	}
}

// Catalogue gettext depuis l'éditeur : téléchargé, traduit, réimporté ; une langue non publiée est refusée.
func TestAPITranslationsPO(t *testing.T) {
	s, dir := trServer(t)
	w := do(s, "GET", "/api/translations/po?lang=en", nil, "")
	po := w.Body.String()
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), `.en.po"`) || !strings.Contains(po, "msgid \"Falaise calcaire.\"\nmsgstr \"\"\n") {
		t.Fatalf("export : %d %v\n%s", w.Code, w.Header(), po)
	}
	po = strings.Replace(po, "msgid \"Falaise calcaire.\"\nmsgstr \"\"", "msgid \"Falaise calcaire.\"\nmsgstr \"Limestone crag.\"", 1)
	body, _ := json.Marshal(map[string]string{"lang": "en", "po": po})
	m := post(t, s, "/api/translations/po", string(body), 200)
	if m["written"] != float64(1) {
		t.Errorf("import : %v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sites", "a", "i18n", "en.yaml")); !strings.Contains(string(b), "Falaise calcaire.: Limestone crag.") {
		t.Errorf("en.yaml :\n%s", b)
	}
	if w := do(s, "GET", "/api/translations/po?lang=de", nil, ""); w.Code != 400 {
		t.Errorf("langue non publiée : %d", w.Code)
	}
	post(t, s, "/api/translations/po", `{"lang":"en","po":"msgid \"x\nmsgstr \"y\"\n"}`, 400)
}
