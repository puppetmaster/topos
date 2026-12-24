package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// croquis translations : export dans un fichier (langue déduite : la seule publiée en plus), import d'une
// traduction changée ; refus d'un topo sans autre langue et d'une bibliothèque.
func TestTranslationsCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "topo")
	for n, c := range map[string]string{
		"topo.yaml":                   "format: 5\ntitle: Falaises\nlang: fr\nlangs: [en]\n",
		"i18n/en.yaml":                "lang: en\ntexts:\n  Falaises: Cliffs\n",
		"sites/alpha/site.yaml":       "name: Alpha\ndescription: Belle falaise.\n",
		"sites/alpha/sectors/01.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	po := filepath.Join(t.TempDir(), "f.po")
	if err := cmdTranslations([]string{"export", dir, "-o", po}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(po)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "msgctxt \"topo\"\nmsgid \"Falaises\"\nmsgstr \"Cliffs\"\n") || !strings.Contains(s, "msgid \"Belle falaise.\"\nmsgstr \"\"\n") {
		t.Fatalf("export :\n%s", s)
	}
	s = strings.Replace(s, "msgid \"Belle falaise.\"\nmsgstr \"\"", "msgid \"Belle falaise.\"\nmsgstr \"Nice crag.\"", 1)
	if err := os.WriteFile(po, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdTranslations([]string{"import", po, dir}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "sites", "alpha", "i18n", "en.yaml")); !strings.Contains(string(got), "Belle falaise.: Nice crag.") {
		t.Errorf("en.yaml du site :\n%s", got)
	}
	if err := cmdTranslations([]string{"export", dir, "-lang", "de", "-o", po}); err == nil {
		t.Error("langue non publiée acceptée")
	}
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: Falaises\nlang: fr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdTranslations([]string{"export", dir, "-o", po}); err == nil || !strings.Contains(err.Error(), "aucune autre langue") {
		t.Errorf("topo monolingue : %v", err)
	}
	if err := cmdTranslations([]string{"rename"}); err == nil {
		t.Error("sous-commande inconnue acceptée")
	}
}

// TestTranslationsExportNoClobber : un catalogue déjà là n'est jamais écrasé sans --force ; avec --force il
// est remplacé en entier.
func TestTranslationsExportNoClobber(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "topo")
	for n, c := range map[string]string{
		"topo.yaml":                   "format: 5\ntitle: Falaises\nlang: fr\nlangs: [en]\n",
		"sites/alpha/site.yaml":       "name: Alpha\ndescription: Belle falaise.\n",
		"sites/alpha/sectors/01.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	po := filepath.Join(t.TempDir(), "f.po")
	if err := os.WriteFile(po, []byte("traduction en cours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := cmdTranslations([]string{"export", dir, "-o", po})
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("fichier existant écrasé sans --force : %v", err)
	}
	if b, _ := os.ReadFile(po); string(b) != "traduction en cours\n" {
		t.Errorf("fichier modifié malgré le refus : %q", b)
	}
	if err := cmdTranslations([]string{"export", dir, "-o", po, "--force"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(po); !strings.Contains(string(b), "msgid \"Belle falaise.\"") {
		t.Errorf("--force : fichier non remplacé :\n%s", b)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(po), ".croquis-po-*")); len(left) != 0 {
		t.Errorf("temporaire laissé : %v", left)
	}
}
