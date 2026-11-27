package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishValidate(t *testing.T) {
	for _, c := range []struct {
		git, branch string
		ok          bool
	}{
		{"https://github.com/moi/topo.git", "", true},
		{"git@github.com:moi/topo.git", "gh-pages", true},
		{"ssh://git@example.org:2222/moi/topo.git", "site/pages", true},
		{"/srv/git/topo.git", "", true},
		{"https://moi:ghp_secret@github.com/moi/topo.git", "", false},
		{"https://x-access-token@github.com/moi/topo.git", "", false},
		{"ssh://git:pw@example.org/topo.git", "", false},
		{"file:///etc", "", false},
		{"ext::sh -c touch% /tmp/x", "", false},
		{"--upload-pack=x", "", false},
		{"a@-oProxyCommand:x", "", false},
		{"git@github.com:-x", "", false},
		{"relatif/topo", "", false},
		{"https://github.com/moi/topo.git", "main", false},
		{"https://github.com/moi/topo.git", "MASTER", false},
		{"https://github.com/moi/topo.git", "refs/heads/x", false},
		{"https://github.com/moi/topo.git", "a..b", false},
		{"https://github.com/moi/topo.git", "-x", false},
		{"https://github.com/moi/topo.git", "x.lock", false},
	} {
		err := (&Publish{Git: c.git, Branch: c.branch}).Validate()
		if (err == nil) != c.ok {
			t.Errorf("%q %q : %v", c.git, c.branch, err)
		}
	}
}

func TestPagesURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/Puppetmaster/topos-pncc.git": "https://puppetmaster.github.io/topos-pncc/",
		"git@github.com:moi/topo":                        "https://moi.github.io/topo/",
		"https://github.com/moi/moi.github.io":           "https://moi.github.io/",
		"https://gitlab.com/moi/topo.git":                "",
		"/srv/git/topo.git":                              "",
	} {
		if got := (&Publish{Git: in}).PagesURL(); got != want {
			t.Errorf("%s : %q, attendu %q", in, got, want)
		}
	}
}

// La clé publish: est ajoutée, modifiée puis retirée sans toucher au reste du
// fichier (commentaires compris) ; une adresse avec jeton est refusée.
func TestSaveTopoPublish(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "topo.yaml")
	orig := "# mon topo\ntitle: T   # titre\ndate: 2025-01\n"
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveTopoPublish(dir, &Publish{Git: "https://github.com/moi/t.git", PDF: true}, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "# mon topo\ntitle: T # titre\n") || !strings.Contains(string(b), "\npublish: {") {
		t.Fatalf("après ajout :\n%s", b)
	}
	var tp Topo
	err := strictUnmarshal(b, &tp)
	if err != nil || tp.Publish == nil || tp.Publish.Git != "https://github.com/moi/t.git" || !tp.Publish.PDF || tp.Publish.BranchName() != "gh-pages" {
		t.Fatalf("relu : %+v %v", tp.Publish, err)
	}
	if _, err := SaveTopoPublish(dir, &Publish{Git: "https://tok@github.com/moi/t.git"}, 0); err == nil {
		t.Error("adresse avec jeton enregistrée")
	}
	if _, err := SaveTopoPublish(dir, nil, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "publish") {
		t.Errorf("après retrait :\n%s", b)
	}
}
