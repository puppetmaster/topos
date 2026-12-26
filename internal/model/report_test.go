package model

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseReport(t *testing.T) {
	for in, want := range map[string]Report{
		"":                                    {},
		" topo@exemple.org ":                  {Email: "topo@exemple.org"},
		"a.b+topo@club.exemple.org":           {Email: "a.b+topo@club.exemple.org"},
		"https://github.com/moi/mon-topo":     {Issues: "https://github.com/moi/mon-topo/issues/new"},
		"https://github.com/moi/mon-topo.git": {Issues: "https://github.com/moi/mon-topo/issues/new"},
		"https://www.github.com/moi/t/issues/new/":  {Issues: "https://github.com/moi/t/issues/new"},
		"https://codeberg.org/moi/t/issues":         {Issues: "https://codeberg.org/moi/t/issues/new"},
		"https://github.com/moi":                    {Form: "https://github.com/moi"},
		"https://formulaire.exemple.org/f?id=1&x=2": {Form: "https://formulaire.exemple.org/f?id=1&x=2"},
	} {
		if got, err := ParseReport(in); err != nil || got != want {
			t.Errorf("%q : %+v, %v ; attendu %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"topo", "a@b", "a@b.org?bcc=x@y.org", "a%0Ab@c.org", "a@b.org, c@d.org", "javascript:alert(1)", "mailto:a@b.org",
		"ftp://x.org/", "https://", "https://moi:secret@x.org/", "https://x.org/a b", "https://x.org/" + strings.Repeat("a", MaxReport)} {
		if r, err := ParseReport(bad); err == nil {
			t.Errorf("%q accepté : %+v", bad, r)
		}
	}
}

// Le texte du message ne peut ni ajouter un destinataire, ni un paramètre.
func TestReportLink(t *testing.T) {
	const subject, body = "L'été & moi ? #1+1", "Secteur : Est\nVoie : 100 % « dalle »&bcc=x@y.org"
	mail := Report{Email: "a+b@c.org"}.Link(subject, body)
	u, err := url.Parse(mail)
	if err != nil || u.Scheme != "mailto" || u.Opaque != "a+b@c.org" || strings.Contains(u.RawQuery, "+") {
		t.Fatalf("lien e-mail %q : %v", mail, err)
	}
	if q := u.Query(); len(q) != 2 || q.Get("subject") != subject || q.Get("body") != strings.ReplaceAll(body, "\n", "\r\n") {
		t.Errorf("message : %v", q)
	}
	u, err = url.Parse(Report{Issues: "https://github.com/a/b/issues/new"}.Link(subject, body))
	if err != nil || u.Host != "github.com" || u.Query().Get("title") != subject || u.Query().Get("body") != body {
		t.Errorf("ticket : %v %v", u, err)
	}
	if got := (Report{Form: "https://f.org/?a=1"}).Link(subject, body); got != "https://f.org/?a=1" {
		t.Errorf("formulaire : %q", got)
	}
	if got := (Report{}).Link(subject, body); got != "" {
		t.Errorf("sans destination : %q", got)
	}
}

// Enregistrer un signalement écrit la clé et relève le format ; vide, elle est retirée.
func TestSaveTopoReport(t *testing.T) {
	dir := demoCopy(t)
	save := func(v string) string {
		t.Helper()
		tp, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		e := TopoEdit{Title: tp.Title, Subtitle: tp.Subtitle, Date: tp.Date, Lang: tp.Lang, Grading: tp.Grading, License: tp.License,
			CoverTitle: true, Report: &v}
		if _, err := SaveTopo(dir, e, 0); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "topo.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if s := save("topo@exemple.org"); !strings.Contains(s, "report: topo@exemple.org") || !strings.Contains(s, "format: 9") {
		t.Errorf("clé ou format absent :\n%s", s)
	}
	if s := save(""); strings.Contains(s, "report:") {
		t.Errorf("clé non retirée :\n%s", s)
	}
}
