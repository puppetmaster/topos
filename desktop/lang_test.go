package main

import "testing"

func TestSystemLangEnv(t *testing.T) {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		t.Setenv(v, "")
	}
	t.Setenv("CROQUIS_LANG", "en")
	if got := systemLang(); got != "en" {
		t.Fatalf("CROQUIS_LANG=en : %q", got)
	}
	t.Setenv("CROQUIS_LANG", "")
	t.Setenv("LANG", "fr_FR.UTF-8")
	if got := systemLang(); got != "fr" {
		t.Fatalf("LANG=fr_FR : %q", got)
	}
	t.Setenv("LANG", "de_DE.UTF-8")
	if got := systemLang(); got != "fr" {
		t.Fatalf("langue non prise en charge : %q, attendu le français", got)
	}
}
