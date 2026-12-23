package main

import "golang.org/x/sys/windows"

// osLangs : les langues d'affichage préférées de l'utilisateur Windows (« en-US »…).
func osLangs() []string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
