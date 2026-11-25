package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const warnSector = `# en-tête
name: Ultime atome # nom
description: |
  Dernier secteur.
routes:
  - num: "1"
    name: Un
    grade: 6a
    description: Voie un. # reste
  - num: "2"
    name: Deux
    grade: 6b
    warning: Escalade interdite du 15/02 au 15/06.
`

func warnTree(t *testing.T) string {
	return tree(t, map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/a/site.yaml":         "name: Alpha # le site\nwarning: Falaise fermée.\n",
		"sites/a/sectors/01-x.yaml": warnSector,
		"sites/a/sectors/02-y.yaml": "name: Y\nwarning: Secteur interdit.\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
		"sites/a/images/c.jpg":      "",
	})
}

func TestWarningLoad(t *testing.T) {
	topo, err := Load(warnTree(t))
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	if st.Warning != "Falaise fermée." || st.Sectors[1].Warning != "Secteur interdit." || st.Sectors[0].Routes[1].Warning != "Escalade interdite du 15/02 au 15/06." {
		t.Fatalf("avertissements mal lus : %q %q %q", st.Warning, st.Sectors[1].Warning, st.Sectors[0].Routes[1].Warning)
	}
	if st.Sectors[0].Warning != "" || st.Sectors[0].Routes[0].Warning != "" {
		t.Error("avertissement inventé")
	}
}

func TestWarningLoadStrict(t *testing.T) {
	// un topo hérité (site implicite) n'a pas de warning de site : topo.yaml le refuse
	dir := tree(t, map[string]string{"topo.yaml": "title: T\nwarning: x\n", "sectors/01-a.yaml": sec("A")})
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "warning") {
		t.Fatalf("warning dans topo.yaml accepté : %v", err)
	}
	// une valeur qui n'est pas un texte est refusée
	dir = tree(t, map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": "name: A\nwarning: [a, b]\nroutes: []\n"})
	if _, err := Load(dir); err == nil {
		t.Fatal("warning en liste accepté")
	}
	// topo hérité : le site implicite n'a jamais de warning
	topo, err := Load(tree(t, map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": "name: A\nwarning: Secteur.\nroutes: []\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if !topo.Sites[0].Implicit || topo.Sites[0].Warning != "" || topo.Sites[0].Sectors[0].Warning != "Secteur." {
		t.Fatal("site implicite : warning de site inattendu")
	}
}

func TestValidWarning(t *testing.T) {
	long := strings.Repeat("é", MaxWarningLen)
	for _, ok := range []string{"", "Interdit.", long, "**Gras** et [lien](https://x.fr)"} {
		if err := ValidWarning(ok); err != nil {
			t.Errorf("%q refusé : %v", ok, err)
		}
	}
	for _, bad := range []string{long + "x", "deux\nlignes", "tab\tulation", "nul\x00", "bel\a", "\xff\xfe"} {
		if ValidWarning(bad) == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

func TestWarningCheck(t *testing.T) {
	long := strings.Repeat("a", MaxWarningLen+1)
	dir := tree(t, map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/a/site.yaml":         "name: A\nwarning: \"" + long + "\"\n",
		"sites/a/sectors/01-x.yaml": "name: X\nwarning: \"a\\nb\"\nroutes:\n  - { num: \"1\", name: V, grade: 6a, warning: \"" + long + "\" }\n  - { num: \"2\", name: W, grade: 6a, warning: Bon. }\n",
	})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, is := range topo.Check() {
		if !is.Warning && strings.Contains(is.Msg, "warning") {
			msgs = append(msgs, is.Where+" | "+is.Msg)
		}
	}
	if len(msgs) != 3 {
		t.Fatalf("%d erreurs : %q", len(msgs), msgs)
	}
	for i, w := range []string{"site.yaml | warning", "01-x.yaml | warning", `voie "1" | warning`} {
		if !strings.Contains(msgs[i], w) {
			t.Errorf("erreur %d = %q, attendu %q", i, msgs[i], w)
		}
	}
	if _, err := Load(warnTree(t)); err != nil {
		t.Fatal(err)
	}
	topo, _ = Load(warnTree(t))
	for _, is := range topo.Check() {
		if strings.Contains(is.Msg, "warning") {
			t.Errorf("faux positif : %s", is)
		}
	}
}

func TestSaveSectorWarning(t *testing.T) {
	p := filepath.Join(t.TempDir(), "01-x.yaml")
	if err := os.WriteFile(p, []byte(warnSector), 0o644); err != nil {
		t.Fatal(err)
	}
	// 1. enregistrement sans toucher au warning : fichier identique à l'octet près
	e := edit(t, p)
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != warnSector {
		t.Fatalf("fichier modifié :\n%s", b)
	}
	// 2. warning de secteur et de voie : commentaires conservés, clé placée après le nom / la cotation
	w, v := "Secteur interdit du 15/02 au 15/06 pour cause de nidification.", "Voie interdite."
	e.Warning = &w
	e.Routes[0].WarningText = &v
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	out := string(b)
	for _, want := range []string{"# en-tête", "# nom", "# reste", "name: Ultime atome # nom\nwarning: " + w + "\ndescription: |", "    grade: 6a\n    warning: Voie interdite.\n    description: Voie un."} {
		if !strings.Contains(out, want) {
			t.Errorf("manque %q dans :\n%s", want, out)
		}
	}
	topo, err := LoadSector(p, nil)
	if err != nil || topo.Warning != w || topo.Routes[0].Warning != v || topo.Routes[1].Warning != "Escalade interdite du 15/02 au 15/06." {
		t.Fatalf("relecture : %v %+v", err, topo)
	}
	// 3. champ absent (nil) = conservé, y compris celui d'une voie non touchée
	e = edit(t, p)
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(p); string(b2) != out {
		t.Fatalf("un enregistrement sans champ a modifié le fichier :\n%s", b2)
	}
	// 4. vide = retiré (secteur et voie)
	empty := "  "
	e.Warning, e.Routes[0].WarningText, e.Routes[1].WarningText = &empty, &empty, &empty
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b3, _ := os.ReadFile(p); string(b3) != warnSector[:strings.Index(warnSector, "    warning:")] {
		t.Fatalf("clés non retirées :\n%s", b3)
	}
	// 5. texte invalide : refusé (InvalidError), rien n'est écrit
	bad := "a\nb"
	e.Warning = &bad
	before, _ := os.ReadFile(p)
	if _, err := SaveSector(p, e, 0); err == nil || !strings.Contains(err.Error(), "warning") {
		t.Fatalf("warning à deux lignes accepté : %v", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("fichier modifié malgré le refus")
	}
	e.Warning = nil
	tooLong := strings.Repeat("x", MaxWarningLen+1)
	e.Routes[1].WarningText = &tooLong
	if _, err := SaveSector(p, e, 0); err == nil {
		t.Fatal("warning trop long accepté")
	}
}

func TestSaveSiteWarning(t *testing.T) {
	dir := warnTree(t)
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	base := SiteEdit{Name: st.Name, Description: st.Description, Approach: st.Approach}
	read := func() string { b, _ := os.ReadFile(st.Path); return string(b) }
	orig := read()
	// absent (nil) : conservé, fichier identique
	if _, err := SaveSite(dir, st, base, 0); err != nil {
		t.Fatal(err)
	}
	if read() != orig {
		t.Fatalf("site.yaml modifié :\n%s", read())
	}
	// remplacé : commentaire et ordre gardés
	w := "Fermé pour travaux jusqu'au 30/06."
	base.Warning = &w
	if _, err := SaveSite(dir, st, base, 0); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, "name: Alpha # le site\nwarning: Fermé pour travaux jusqu'au 30/06.\n") {
		t.Fatalf("site.yaml :\n%s", got)
	}
	// vide : retiré
	e := ""
	base.Warning = &e
	if _, err := SaveSite(dir, st, base, 0); err != nil {
		t.Fatal(err)
	}
	if got := read(); strings.Contains(got, "warning") || !strings.Contains(got, "# le site") {
		t.Fatalf("site.yaml :\n%s", got)
	}
	// invalide : refusé
	bad := "x\ny"
	base.Warning = &bad
	if _, err := SaveSite(dir, st, base, 0); err == nil {
		t.Fatal("warning à deux lignes accepté")
	}
	if _, err := SiteYAML(dir, st, base); err == nil {
		t.Fatal("aperçu : warning à deux lignes accepté")
	}
	ok := "Brouillon."
	base.Warning = &ok
	if b, err := SiteYAML(dir, st, base); err != nil || !strings.Contains(string(b), "warning: Brouillon.") {
		t.Fatalf("aperçu : %v %s", err, b)
	}
}
