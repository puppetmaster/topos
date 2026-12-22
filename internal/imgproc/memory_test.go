package imgproc

import (
	"bufio"
	"bytes"
	"image"
	"image/jpeg"
	"math"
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
	const none = math.MaxInt64 // sans GOMEMLIMIT
	for _, c := range []struct {
		env, avail, gc, want int64
	}{
		{0, 0, none, BudgetBytes},                // mémoire inconnue : plafond
		{0, 1 << 30, none, 256 << 20},            // téléphone : quart du disponible
		{0, 100 << 20, none, MinBudgetBytes},     // plancher
		{0, 16 << 30, none, BudgetBytes},         // grosse machine : plafond
		{300, 16 << 30, none, 300 << 20},         // variable d'environnement prioritaire
		{4000, 0, none, 4000 << 20},              // même au-dessus du plafond
		{0, 16 << 30, 256 << 20, MinBudgetBytes}, // GOMEMLIMIT de l'appli Android : sous la limite, marge comprise
		{0, 0, 512 << 20, 384 << 20},             // mémoire inconnue, limite du GC
		{0, 1 << 30, 1 << 30, 256 << 20},         // limite large : le quart du disponible reste plus petit
		{0, 16 << 30, 64 << 20, MinBudgetBytes},  // limite minuscule : le plancher (un calcul plus gros passe seul)
		{300, 16 << 30, 256 << 20, 300 << 20},    // variable d'environnement toujours prioritaire
	} {
		if got := budgetFor(c.env, c.avail, c.gc); got != c.want {
			t.Errorf("budgetFor(%d, %d, %d) = %d, attendu %d", c.env, c.avail, c.gc, got, c.want)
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

func TestJPEGProgressive(t *testing.T) {
	seg := func(code byte, n int) []byte { // segment de n octets de données
		return append([]byte{0xFF, code, byte((n + 2) >> 8), byte(n + 2)}, make([]byte, n)...)
	}
	soi := []byte{0xFF, 0xD8}
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	for name, c := range map[string]struct {
		in   []byte
		want bool
	}{
		"progressif après EXIF": {cat(soi, seg(0xE1, 65000), seg(0xDB, 64), seg(0xC2, 15)), true},
		"séquentiel":            {cat(soi, seg(0xE0, 14), seg(0xC0, 15), seg(0xC4, 20)), false},
		"bourrage FF":           {cat(soi, []byte{0xFF}, seg(0xC2, 15)), true},
		"DHT avant la trame":    {cat(soi, seg(0xC4, 20), seg(0xC2, 15)), true},
		"tronqué":               {cat(soi, seg(0xE1, 100))[:50], false},
		"PNG":                   {[]byte("\x89PNG\r\n\x1a\n"), false},
		"vide":                  {nil, false},
	} {
		if got := jpegProgressive(bufio.NewReader(bytes.NewReader(c.in))); got != c.want {
			t.Errorf("%s : %v, attendu %v", name, got, c.want)
		}
	}
	// le codec standard écrit des JPEG séquentiels
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 16, 16)), nil)
	if jpegProgressive(bufio.NewReader(&buf)) {
		t.Error("JPEG de image/jpeg vu progressif")
	}
}
