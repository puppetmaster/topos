package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestFlagErrorTranslated(t *testing.T) {
	for in, want := range map[string]string{
		"flag provided but not defined: -bogus":          "option inconnue : -bogus",
		"flag needs an argument: -o":                     "l'option -o demande une valeur",
		`invalid value "x" for flag -spine: parse error`: `valeur "x" invalide pour l'option -spine`,
	} {
		err, ok := flagError(errors.New(in))
		if !ok || !strings.Contains(err.Error(), want) {
			t.Errorf("%q → %v (ok=%v), attendu %q", in, err, ok, want)
		}
	}
	if _, ok := flagError(errors.New("autre")); ok {
		t.Error("erreur étrangère reconnue")
	}
}
