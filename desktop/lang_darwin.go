package main

import (
	"os/exec"
	"strings"
)

// osLangs : les langues préférées de macOS (AppleLanguages, de la plus à la moins voulue).
func osLangs() []string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return nil
	}
	var langs []string
	for _, f := range strings.FieldsFunc(string(out), func(r rune) bool { return strings.ContainsRune("(),\n\" ", r) }) {
		langs = append(langs, f)
	}
	return langs
}
