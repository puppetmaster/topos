package imgproc

import (
	"runtime"
	"strings"
	"testing"
)

func TestParseMeminfo(t *testing.T) {
	in := "MemTotal:        3880000 kB\nMemFree:          88000 kB\nMemAvailable:    1029000 kB\nbad line\nSwapTotal: x kB\n"
	total, avail := parseMeminfo(strings.NewReader(in))
	if total != 3880000<<10 || avail != 1029000<<10 {
		t.Errorf("parseMeminfo = %d, %d", total, avail)
	}
	if total, avail := parseMeminfo(strings.NewReader("")); total != 0 || avail != 0 {
		t.Errorf("vide : %d, %d", total, avail)
	}
}

func TestBudgetFor(t *testing.T) {
	for _, c := range []struct {
		env, avail, want int64
	}{
		{0, 0, BudgetBytes},            // mémoire inconnue : plafond
		{0, 1 << 30, 512 << 20},        // téléphone : moitié du disponible
		{0, 100 << 20, MinBudgetBytes}, // plancher
		{0, 16 << 30, BudgetBytes},     // grosse machine : plafond
		{300, 16 << 30, 300 << 20},     // variable d'environnement prioritaire
		{4000, 0, 4000 << 20},          // même au-dessus du plafond
	} {
		if got := budgetFor(c.env, c.avail); got != c.want {
			t.Errorf("budgetFor(%d, %d) = %d, attendu %d", c.env, c.avail, got, c.want)
		}
	}
}

func TestWorkersEnv(t *testing.T) {
	t.Setenv(EnvWorkers, "2")
	if got := Workers(0); got != 2 {
		t.Errorf("Workers(0) avec %s=2 : %d", EnvWorkers, got)
	}
	if got := Workers(5); got != 5 {
		t.Errorf("Workers(5) explicite : %d", got)
	}
	t.Setenv(EnvWorkers, "99")
	if got := Workers(0); got != MaxWorkers {
		t.Errorf("Workers(0) avec %s=99 : %d", EnvWorkers, got)
	}
	t.Setenv(EnvWorkers, "abc")
	if got, want := Workers(0), max(1, min(runtime.NumCPU(), MaxWorkers)); got != want {
		t.Errorf("Workers(0) avec valeur invalide : %d, attendu %d", got, want)
	}
}

func TestMemoryLimit(t *testing.T) {
	l := MemoryLimit()
	if l < MinMemoryLimit || l > MaxMemoryLimit {
		t.Errorf("MemoryLimit = %d hors de [%d, %d]", l, MinMemoryLimit, MaxMemoryLimit)
	}
}
