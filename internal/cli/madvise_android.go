//go:build android

package cli

import (
	"os"
	"strings"
	"syscall"
)

// Sous Android (Termux), le runtime Go rend la mémoire libérée avec MADV_FREE :
// elle reste comptée dans la mémoire résidente de topo tant que le système n'en
// manque pas. Après le calcul de quelques photos, croquis serve semblait ainsi
// garder 150 à 200 Mo, que le téléphone attribue à Termux, à côté du navigateur
// qui affiche l'éditeur. Avec GODEBUG=madvdontneed=1, la mémoire rendue
// (imgproc.releaseSoon) quitte vraiment le processus.
//
// Ce réglage n'est lu qu'au lancement du runtime et //go:debug ne l'accepte
// pas : topo se relance donc une fois avec la variable posée. En cas d'échec,
// il continue tel quel.
func init() {
	const setting = "madvdontneed="
	godebug := os.Getenv("GODEBUG")
	if strings.Contains(godebug, setting) { // déjà relancé, ou choix de l'utilisateur
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if godebug != "" {
		godebug += ","
	}
	if os.Setenv("GODEBUG", godebug+setting+"1") != nil {
		return
	}
	_ = syscall.Exec(exe, os.Args, os.Environ()) // ne revient qu'en cas d'échec
	_ = os.Setenv("GODEBUG", strings.TrimSuffix(godebug, ","))
}
