package imgproc

import (
	"bufio"
	"io"
	"math"
	"os"
	"runtime"
	"runtime/debug"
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
	MinMemoryLimit = 256 << 20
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

// gcMargin : mémoire laissée au reste du programme sous la limite du GC.
const gcMargin = 128 << 20

// budgetFor : budget d'après $TOPO_IMG_BUDGET_MB, sinon le quart de la
// mémoire disponible, entre MinBudgetBytes et BudgetBytes (BudgetBytes si la
// mémoire est inconnue), et sans dépasser la limite du GC (gcLimit, celle de
// GOMEMLIMIT ; math.MaxInt64 sans limite) moins gcMargin. L'appli Android
// lance l'éditeur avec GOMEMLIMIT (256 Mo à 1 Go) : sans ce plafond, quatre
// réductions simultanées d'une photo de 6500×4349 (126 Mo chacune) montaient
// à 504 Mo sous une limite de 256 Mo, et Android tuait le processus.
func budgetFor(envMB, avail, gcLimit int64) int64 {
	if envMB > 0 {
		return envMB << 20
	}
	b := int64(BudgetBytes)
	if avail > 0 {
		b = min(max(avail/4, MinBudgetBytes), BudgetBytes)
	}
	if gcLimit > 0 && gcLimit < math.MaxInt64 {
		b = min(b, max(gcLimit-gcMargin, MinBudgetBytes))
	}
	return b
}

// Budget : budget mémoire des redimensionnements simultanés de ce processus.
func Budget() int64 { return memBudget.limit }

// MemoryLimit : limite conseillée au GC (debug.SetMemoryLimit) : le budget des
// images plus une marge pour le reste du programme (128 Mo), entre
// MinMemoryLimit et MaxMemoryLimit, et pas plus que la moitié de la mémoire
// totale. Une limite serrée coûte peu : les bitmaps décodés ne contiennent
// aucun pointeur, le GC ne les parcourt pas. Sans elle, le tas grossit jusqu'au
// double de la mémoire vivante avant chaque GC : sur un téléphone, ouvrir un
// secteur de 17 photos jamais calculées montait à 564 Mo, 404 Mo avec elle.
func MemoryLimit() int64 {
	l := min(max(Budget()+gcMargin, MinMemoryLimit), MaxMemoryLimit)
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
	return newBudget(budgetFor(envInt(EnvBudget), avail, debug.SetMemoryLimit(-1)))
}

// decodeBytesPerPixel : mémoire du décodage de src par pixel, mesurée sur des
// photos réelles : au plus 4 o (NRGBA d'un PNG, 1,5 o pour le YCbCr d'un JPEG),
// mais 7,5 o pour un JPEG progressif, dont le décodeur garde les coefficients
// DCT de toute l'image ; compté 8.
func decodeBytesPerPixel(src string) int64 {
	f, err := os.Open(src)
	if err != nil {
		return 4
	}
	defer f.Close() //nolint:errcheck // lecture seule
	if jpegProgressive(bufio.NewReader(f)) {
		return 8
	}
	return 4
}

// jpegProgressive parcourt les segments d'un JPEG jusqu'à son en-tête de trame
// (SOFn), sans rien décoder ; false pour tout autre format.
func jpegProgressive(r *bufio.Reader) bool {
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil || b[0] != 0xFF || b[1] != 0xD8 {
		return false
	}
	for {
		c, err := r.ReadByte()
		if err != nil || c != 0xFF {
			return false
		}
		for c == 0xFF { // octets de bourrage
			if c, err = r.ReadByte(); err != nil {
				return false
			}
		}
		switch {
		case c == 0xC2 || c == 0xC6 || c == 0xCA || c == 0xCE: // SOF progressif
			return true
		case c >= 0xC0 && c <= 0xCF && c != 0xC4 && c != 0xC8 && c != 0xCC: // autre SOF
			return false
		case c == 0xDA || c == 0xD9: // données ou fin avant toute trame
			return false
		case c == 0x01 || (c >= 0xD0 && c <= 0xD7): // marqueurs sans longueur
			continue
		}
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return false
		}
		n := int(b[0])<<8 | int(b[1])
		if n < 2 {
			return false
		}
		if _, err := r.Discard(n - 2); err != nil {
			return false
		}
	}
}
