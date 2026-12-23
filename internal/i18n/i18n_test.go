package i18n

import (
	"errors"
	"io/fs"
	"net/http/httptest"
	"testing"
)

func TestT(t *testing.T) {
	if got := T("fr", "texte inconnu %d", 3); got != "texte inconnu 3" {
		t.Errorf("fr : %q", got)
	}
	if got := T("en", "texte inconnu"); got != "texte inconnu" {
		t.Errorf("clé absente : %q, le français attendu", got)
	}
	if got := T("en", "janvier"); got != "January" {
		t.Errorf("en : %q", got)
	}
}

func TestN(t *testing.T) {
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{{"fr", 0, "0 voie"}, {"fr", 1, "1 voie"}, {"fr", 2, "2 voies"}, {"de", 2, "2 voies"}} {
		if got := N(c.lang, c.n, "%d voie", "%d voies", c.n); got != c.want {
			t.Errorf("%s %d : %q, attendu %q", c.lang, c.n, got, c.want)
		}
	}
}

func TestPluralForm(t *testing.T) {
	if pluralForm("en", 0) != 1 || pluralForm("en", 1) != 0 || pluralForm("fr", 0) != 0 || pluralForm("fr", 2) != 1 {
		t.Error("règles du pluriel")
	}
}

func TestLocalize(t *testing.T) {
	base := errors.New("disque plein")
	e := Errorf("écriture de %s : %w", "topo.yaml", base)
	if !errors.Is(e, base) {
		t.Error("errors.Is ne voit pas la cause")
	}
	if e.Error() != "écriture de topo.yaml : disque plein" {
		t.Errorf("Error() : %q", e.Error())
	}
	if got := Localize(e, "fr"); got != e.Error() {
		t.Errorf("fr : %q", got)
	}
	inner := Errorf("janvier")
	if got := Localize(Errorf("février %v", inner), "en"); got != "février January" {
		t.Errorf("arguments traduits : %q", got)
	}
	wrapped := errors.Join(errors.New("x"), inner)
	if got := Localize(wrapped, "en"); got != "x\nJanuary" {
		t.Errorf("enveloppée : %q", got)
	}
}

func TestMatch(t *testing.T) {
	for in, want := range map[string]string{
		"en-GB,en;q=0.9,fr;q=0.8": "en",
		"de-DE,fr;q=0.5":          "fr",
		"de-DE":                   "",
		"en_US.UTF-8":             "en",
		"fr_FR.UTF-8@euro":        "fr",
		"de:en":                   "en",
		"fr;q=0.2,en;q=0.9":       "en",
		"":                        "",
	} {
		if got := Match(in); got != want {
			t.Errorf("Match(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestFromEnv(t *testing.T) {
	for _, v := range []string{"CROQUIS_LANG", "LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		t.Setenv(v, "")
	}
	if FromEnv() != "fr" {
		t.Error("défaut")
	}
	t.Setenv("LANG", "en_GB.UTF-8")
	if FromEnv() != "en" {
		t.Error("LANG")
	}
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	if FromEnv() != "fr" {
		t.Error("langue non gérée : français")
	}
	t.Setenv("CROQUIS_LANG", "en")
	if FromEnv() != "en" {
		t.Error("CROQUIS_LANG")
	}
}

func TestFromRequest(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	if FromRequest(r, "") != "fr" {
		t.Error("défaut")
	}
	r.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if FromRequest(r, "") != "en" {
		t.Error("Accept-Language")
	}
	r.Header.Set("Cookie", CookieName+"=fr")
	if FromRequest(r, "") != "fr" {
		t.Error("cookie")
	}
}

func TestFormat(t *testing.T) {
	if got := MonthYear("fr", "2026-01", false); got != "janvier 2026" {
		t.Error(got)
	}
	if got := MonthYear("fr", "2026-08", true); got != "Août 2026" {
		t.Error(got)
	}
	if got := MonthYear("en", "2026-01-15", false); got != "January 2026" {
		t.Error(got)
	}
	if got := MonthYear("en", "bientôt", false); got != "bientôt" {
		t.Error(got)
	}
	if Colon("fr") != " :" || Colon("en") != ":" || Decimal("fr", 2.50, 1) != "2,5" || Decimal("en", 2.0, 1) != "2" || Decimal("en", 0.25, 2) != "0.25" {
		t.Error("Decimal")
	}
}

func TestCatalogsParse(t *testing.T) {
	for _, l := range Langs()[1:] {
		ents, err := fs.ReadDir(files, "locales/"+l)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if _, err := parse("locales/" + l + "/" + e.Name()); err != nil {
				t.Error(err)
			}
		}
	}
	if Langs()[0] != "fr" || !Supported("en") || Supported("xx") {
		t.Error(Langs())
	}
}

func TestTranslateHTML(t *testing.T) {
	src := `<html lang="fr"><button data-t data-t-title title="Janvier">  janvier </button><p>mars</p><input data-t-placeholder placeholder="février">`
	if got := TranslateHTML(src, "fr"); got != src {
		t.Errorf("fr : %q", got)
	}
	want := `<html lang="en"><button data-t data-t-title title="Janvier">  January </button><p>mars</p><input data-t-placeholder placeholder="February">`
	if got := TranslateHTML(src, "en"); got != want {
		t.Errorf("en :\n%s\nattendu\n%s", got, want)
	}
	if k := HTMLKeys(src); len(k) != 3 || k[0] != "janvier" || k[1] != "Janvier" || k[2] != "février" {
		t.Errorf("HTMLKeys : %q", k)
	}
}
