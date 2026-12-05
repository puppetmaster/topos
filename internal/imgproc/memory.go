package imgproc

import (
	"bufio"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Réglages de la mémoire des images, par variables d'environnement. Sans eux,
// les limites suivent la mémoire de la machine : sur un téléphone (Termux,
// Android), le budget fixe de 1,28 Go dépassait la mémoire disponible et le
// système tuait le processus.
const (
	// EnvWorkers : nombre de redimensionnements parallèles (≥ 1).
	EnvWorkers = "TOPO_IMG_WORKERS"
	// EnvBudget : budget mémoire des redimensionnements simultanés, en Mo (≥ 1).
	EnvBudget = "TOPO_IMG_BUDGET_MB"

	// MinBudgetBytes : plancher du budget automatique. Un calcul plus gros que
	// le budget s'exécute quand même, seul : le plancher ne bloque rien.
	MinBudgetBytes = 128 << 20
	// MinMemoryLimit et MaxMemoryLimit encadrent la limite proposée au GC.
	MinMemoryLimit = 512 << 20
	MaxMemoryLimit = 2 << 30
)

// envInt lit un entier strictement positif ; 0 si absent ou invalide.
func envInt(name string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(name)), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// parseMeminfo lit MemTotal et MemAvailable (en octets) au format de
// /proc/meminfo ; 0 pour une valeur absente.
func parseMeminfo(r io.Reader) (total, avail int64) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total = kb << 10
		case "MemAvailable:":
			avail = kb << 10
		}
	}
	return total, avail
}

// systemMemory : mémoire totale et disponible (Linux, Android) ; 0, 0 ailleurs.
func systemMemory() (total, avail int64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close() //nolint:errcheck // lecture seule
	return parseMeminfo(f)
}

// budgetFor : budget d'après $TOPO_IMG_BUDGET_MB, sinon la moitié de la
// mémoire disponible, entre MinBudgetBytes et BudgetBytes (BudgetBytes si la
// mémoire est inconnue).
func budgetFor(envMB, avail int64) int64 {
	if envMB > 0 {
		return envMB << 20
	}
	if avail <= 0 {
		return BudgetBytes
	}
	return min(max(avail/2, MinBudgetBytes), BudgetBytes)
}

// Budget : budget mémoire des redimensionnements simultanés de ce processus.
func Budget() int64 { return memBudget.limit }

// MemoryLimit : limite conseillée au GC (debug.SetMemoryLimit) : le budget des
// images plus une marge pour le reste du programme, entre MinMemoryLimit et
// MaxMemoryLimit, et pas plus que la mémoire totale.
func MemoryLimit() int64 {
	l := min(max(Budget()+512<<20, MinMemoryLimit), MaxMemoryLimit)
	if total, _ := systemMemory(); total > 0 {
		l = min(l, max(total/2, MinMemoryLimit))
	}
	return l
}

// defaultWorkers : $TOPO_IMG_WORKERS, sinon le nombre de processeurs.
func defaultWorkers() int {
	if n := envInt(EnvWorkers); n > 0 {
		return int(min(n, MaxWorkers))
	}
	return runtime.NumCPU()
}

func newMemBudget() *budget {
	_, avail := systemMemory()
	return newBudget(budgetFor(envInt(EnvBudget), avail))
}
