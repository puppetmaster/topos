package model

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidSiteURL(t *testing.T) {
	for _, ok := range []string{"https://topo.example.org", "https://topo.example.org/", "http://moi.github.io/mon-topo/"} {
		if err := ValidSiteURL(ok); err != nil {
			t.Errorf("%q : %v", ok, err)
		}
	}
	for _, bad := range []string{"topo.example.org", "ftp://x.org/", "https://", "https://a@x.org/", "https://x.org/?a=1", "https://x.org/?",
		"https://x.org/#a", "https://x.org/a b", "javascript:alert(1)", "https://x.org/" + strings.Repeat("a", 500)} {
		if ValidSiteURL(bad) == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

// SiteURL : `url:` d'abord, sinon l'adresse GitHub Pages devinée de `publish:` ; toujours terminée par « / ».
func TestSiteURL(t *testing.T) {
	gh := &Publish{Git: "https://github.com/moi/mon-topo.git"}
	for _, c := range []struct {
		topo Topo
		want string
	}{
		{Topo{}, ""},
		{Topo{URL: "https://topo.example.org"}, "https://topo.example.org/"},
		{Topo{Publish: gh}, "https://moi.github.io/mon-topo/"},
		{Topo{URL: "https://topo.example.org/", Publish: gh}, "https://topo.example.org/"},
		{Topo{URL: "pas une adresse", Publish: gh}, ""},
	} {
		if got := c.topo.SiteURL(); got != c.want {
			t.Errorf("%+v : %q, attendu %q", c.topo.URL, got, c.want)
		}
	}
}

// L'adresse du site fait passer topo.yaml au format 6 ; une adresse invalide est refusée ; vide, la clé part.
func TestSaveTopoURL(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	u := "https://topo.example.org/"
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, URL: &u}, 0); err != nil {
		t.Fatal(err)
	}
	b := read(t, filepath.Join(dir, "topo.yaml"))
	if !strings.HasPrefix(b, "format: 6\n") || !strings.Contains(b, "url: https://topo.example.org/\n") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	tp, err := Load(dir)
	if err != nil || tp.URL != u {
		t.Fatalf("relu : %v %q", err, tp.URL)
	}
	if issues := tp.Check(); len(issues) != 0 {
		t.Errorf("check : %v", issues)
	}
	bad := "topo.example.org"
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, URL: &bad}, 0); err == nil {
		t.Error("adresse sans https:// acceptée")
	}
	empty := ""
	if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, URL: &empty}, 0); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(dir, "topo.yaml")); strings.Contains(b, "url:") {
		t.Errorf("adresse vide : clé restée\n%s", b)
	}
}
