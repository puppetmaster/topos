package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/testimg"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// F01 + F14 : le .bak est un lien vers un fichier extérieur ; l'enregistrement
// ne l'écrase pas, remplace le lien et garde le mode (0600) du secteur.
func TestSaveDoesNotFollowSymlinkedBak(t *testing.T) {
	p := writeSample(t)
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "bashrc")
	write(t, victim, "export SAFE=1\n")
	if err := os.Symlink(victim, p+".bak"); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveSector(p, edit(t, p), 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "export SAFE=1\n" {
		t.Fatalf("le fichier visé par le lien .bak a été écrasé : %q", b)
	}
	st, err := os.Lstat(p + ".bak")
	if err != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		t.Fatalf(".bak devrait être un fichier ordinaire (remplaçant le lien) : %v %v", st, err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode du .bak = %v ; attendu 0600 (celui du secteur)", st.Mode().Perm())
	}
	if b, _ := os.ReadFile(p + ".bak"); string(b) != sampleSector {
		t.Error("le .bak ne contient pas l'ancienne version")
	}
}

// F01 : le fichier secteur lui-même peut être un lien (même dossier) : il est remplacé, pas suivi.
func TestSaveReplacesSymlinkedSectorFile(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "other.yaml")
	write(t, victim, sampleSector)
	p := filepath.Join(dir, "01-x.yaml")
	if err := os.Symlink(victim, p); err != nil {
		t.Fatal(err)
	}
	e := edit(t, p)
	e.Name = "Renommé"
	if _, err := SaveSector(p, e, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != sampleSector {
		t.Error("la cible du lien a été modifiée")
	}
}

// F09 : enregistrements concurrents avec la même date de référence : un seul réussit.
func TestConcurrentSavesExactlyOneSucceeds(t *testing.T) {
	p := writeSample(t)
	st, _ := os.Stat(p)
	mt := st.ModTime().UnixNano()
	const n = 8
	var wg sync.WaitGroup
	res := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := edit(t, p)
			e.Name = "Auteur " + string(rune('A'+i))
			_, res[i] = SaveSector(p, e, mt)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range res {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrConflict):
			t.Errorf("erreur inattendue : %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("%d enregistrements ont réussi ; attendu exactement 1", ok)
	}
}

// La date de modification change à chaque écriture, même si l'horloge du système de fichiers est grossière.
func TestSaveAlwaysChangesMTime(t *testing.T) {
	p := writeSample(t)
	prev := int64(0)
	for i := range 5 {
		e := edit(t, p)
		e.Name = "Nom " + string(rune('A'+i)) // un changement réel à chaque écriture
		mt, err := SaveSector(p, e, 0)
		if err != nil {
			t.Fatal(err)
		}
		if mt <= prev {
			t.Fatalf("mtime %d pas supérieure à la précédente %d", mt, prev)
		}
		prev = mt
	}
}

// topoWith crée un topo minimal : mutate reçoit le dossier et renvoie le contenu de topo.yaml.
func topoWith(t *testing.T, topoYAML string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "topo")
	write(t, filepath.Join(dir, "topo.yaml"), topoYAML)
	write(t, filepath.Join(dir, "sectors", "01-a.yaml"), "name: A\nroutes: []\n")
	for n, c := range files {
		write(t, filepath.Join(dir, n), c)
	}
	return dir
}

// F04 : « ../ », chemins absolus et liens sortants sont refusés au chargement.
func TestLoadRefusesPathsOutsideTopo(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	write(t, secret, "SECRET")
	cases := map[string]string{
		"intro ../":        "title: T\nintro: ../../secret.txt\n",
		"intro absolu":     "title: T\nintro: " + secret + "\n",
		"cover ../":        "title: T\ncover: ../../x.jpg\n",
		"panorama ../":     "title: T\npanorama: { image: ../../x.jpg }\n",
		"sectors ../":      "title: T\nsectors: [../../evil.yaml]\n",
		"intro lien":       "title: T\nintro: lien.md\n",
		"sectors lien":     "title: T\nsectors: [sectors/lien.yaml]\n",
		"intro séparateur": "title: T\nintro: 'a\\..\\b'\n",
	}
	for name, yml := range cases {
		t.Run(name, func(t *testing.T) {
			dir := topoWith(t, yml, nil)
			_ = os.Symlink(secret, filepath.Join(dir, "lien.md"))
			_ = os.Symlink(secret, filepath.Join(dir, "sectors", "lien.yaml"))
			_, err := Load(dir)
			if err == nil {
				t.Fatal("Load aurait dû refuser la référence")
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Errorf("le message d'erreur révèle le contenu : %v", err)
			}
		})
	}
	// les images d'un secteur
	for name, sector := range map[string]string{
		"photo ../":     "name: A\nphotos:\n  - { id: main, file: ../../x.jpg }\nroutes: []\n",
		"photo lien":    "name: A\nphotos:\n  - { id: main, file: ../out.jpg }\nroutes: []\n",
		"référence ../": "name: A\nphotos:\n  - id: main\n    file: ../images/a.jpg\n    references:\n      - file: ../../../etc/x.png\nroutes: []\n",
		"illustration":  "name: A\nillustrations:\n  - { file: /etc/passwd }\nroutes: []\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := topoWith(t, "title: T\n", map[string]string{"sectors/01-a.yaml": sector})
			_ = os.Symlink(secret, filepath.Join(dir, "out.jpg"))
			if _, err := Load(dir); err == nil {
				t.Fatal("Load aurait dû refuser la référence")
			}
		})
	}
	// cas légitime : tout reste dans le topo
	dir := topoWith(t, "title: T\nintro: intro.md\n", map[string]string{
		"intro.md": "ok", "sectors/01-a.yaml": "name: A\nphotos:\n  - { id: main, file: ../images/a.jpg }\nroutes: []\n",
	})
	if _, err := Load(dir); err != nil {
		t.Errorf("topo légitime refusé : %v", err)
	}
}

// F05 : identifiants de photo et de secteur validés (erreur de check).
func TestCheckRejectsUnsafePhotoIDs(t *testing.T) {
	for _, id := range []string{"../../../../tmp/pwn", "a/b", "A", "-x", "x y", ".", strings.Repeat("a", 65), "é"} {
		dir := topoWith(t, "title: T\n", map[string]string{
			"sectors/01-a.yaml": "name: A\nphotos:\n  - { id: \"" + id + "\", file: ../images/a.jpg }\nroutes: []\n",
		})
		topo, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, is := range topo.Check() {
			if !is.Warning && strings.Contains(is.Msg, "invalide") && strings.Contains(is.Msg, "id") {
				found = true
			}
		}
		if !found {
			t.Errorf("id %q accepté par Check", id)
		}
	}
	for _, id := range []string{"main", "a1", "0", "photo_2-b", strings.Repeat("a", 64)} {
		if !ValidID(id) {
			t.Errorf("id %q refusé", id)
		}
	}
	if ValidSlug("") || ValidSlug("../x") || !ValidSlug("les-enfants-rois") {
		t.Error("ValidSlug incorrect")
	}
}

// F07 : une image qui déclare des dimensions démesurées est refusée dès le chargement.
func TestLoadRefusesHugeImage(t *testing.T) {
	dir := topoWith(t, "title: T\n", map[string]string{
		"sectors/01-a.yaml": "name: A\nphotos:\n  - { id: main, file: ../images/bomb.png }\nroutes: []\n",
	})
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "bomb.png"), testimg.BombPNG(20000, 20000), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if !errors.Is(err, imgproc.ErrTooLarge) {
		t.Fatalf("Load = %v ; attendu image trop grande", err)
	}
}

// topo.yaml ne doit pas pouvoir être un lien vers un fichier extérieur.
func TestLoadRejectsEscapingTopoYAML(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "topo")
	if err := os.MkdirAll(filepath.Join(dir, "sectors"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "secret.yaml")
	write(t, outside, "title: secret\n")
	if err := os.Symlink(outside, filepath.Join(dir, "topo.yaml")); err != nil {
		t.Skipf("symlink indisponible : %v", err)
	}
	_, err := Load(dir)
	if err == nil || !errors.Is(err, safefs.ErrEscape) {
		t.Fatalf("Load = %v ; ErrEscape attendu", err)
	}
}
