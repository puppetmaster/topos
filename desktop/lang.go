package main

import (
	"os"

	"github.com/puppetmaster/topos/internal/i18n"
)

// systemLang : la langue de l'interface. CROQUIS_LANG ou les variables de locale (LANG…)
// d'abord ; sans elles (application lancée depuis le Finder ou le menu Démarrer), la
// langue préférée du système (osLangs : macOS, Windows). Le français par défaut.
func systemLang() string {
	for _, v := range []string{"CROQUIS_LANG", "LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if os.Getenv(v) != "" {
			return i18n.FromEnv()
		}
	}
	for _, l := range osLangs() {
		if m := i18n.Match(l); m != "" {
			return m
		}
	}
	return i18n.Default
}
