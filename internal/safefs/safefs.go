// Package safefs regroupe les opérations de fichiers qui ne doivent jamais
// suivre un lien symbolique : un topo partagé (git, zip) peut contenir des
// liens qui pointent vers des fichiers de l'utilisateur.
//
// Les écritures passent par os.Root (les liens sortants sont refusés par le
// système) et par un fichier temporaire suivi d'un renommage : le renommage
// remplace un éventuel lien au lieu d'écrire dans sa cible. Les suppressions
// et créations de dossiers refusent tout composant de chemin qui est un lien.
package safefs

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// ErrSymlink : un composant du chemin est un lien symbolique.
var ErrSymlink = i18n.New("lien symbolique refusé")

// ErrEscape : le chemin demandé sort du dossier du topo.
var ErrEscape = i18n.New("chemin hors du dossier du topo")

// ErrReserved : nom de composant interdit (périphérique réservé de Windows,
// point ou espace final, caractère < > : " | ? *). Refusé sur toutes les plateformes : un topo partagé
// doit rester utilisable partout, et lire « CON » bloquerait sous Windows.
var ErrReserved = i18n.New("nom de fichier réservé ou invalide")

var reservedDevices = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}

// checkComponents refuse les composants de rel (séparateurs "/" ou "\\") qui sont
// des noms de périphériques Windows (CON, PRN, AUX, NUL, COM1–9, LPT1–9, avec
// n'importe quelle extension, sans tenir compte de la casse), qui se terminent
// par un point ou une espace, ou qui contiennent un caractère < > : " | ? *.
func checkComponents(rel string) error {
	for _, c := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if c == "." || c == ".." {
			continue
		}
		if strings.HasSuffix(c, ".") || strings.HasSuffix(c, " ") {
			return i18n.Errorf("%w : %q (point ou espace final)", ErrReserved, c)
		}
		// caractères interdits par Windows (« : » ouvrirait un flux NTFS caché : a.yaml:x)
		if i := strings.IndexAny(c, `<>:"|?*`); i >= 0 {
			return i18n.Errorf("%w : %q (caractère %q interdit)", ErrReserved, c, c[i])
		}
		stem, _, _ := strings.Cut(c, ".")
		stem = strings.ToUpper(strings.TrimRight(stem, " "))
		if reservedDevices[stem] || (len([]rune(stem)) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) &&
			strings.ContainsRune("123456789¹²³", []rune(stem)[3])) {
			return i18n.Errorf("%w : %q (périphérique Windows)", ErrReserved, c)
		}
	}
	return nil
}

// Join joint rel (séparateur "/" ou natif) à root et refuse tout chemin
// qui en sortirait : absolu, "..", octet nul, ou lien symbolique pointant
// à l'extérieur (le chemin réel doit rester dans le chemin réel de root).
// Le chemin résultant peut ne pas exister encore.
func Join(root, rel string) (string, error) {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.Contains(rel, "\\") {
		return "", ErrEscape
	}
	if err := checkComponents(rel); err != nil {
		return "", err
	}
	rel = filepath.FromSlash(rel)
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", ErrEscape
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrEscape
	}
	full := filepath.Join(root, clean)
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// Résout le plus long préfixe existant (les liens symboliques comptent).
	probe := full
	for {
		real, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !Within(rootReal, real) {
				return "", ErrEscape
			}
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", ErrEscape
		}
		probe = parent
	}
	return full, nil
}

// Within indique si p est root ou se trouve dessous (chemins déjà nettoyés).
func Within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// Resolve résout la référence ref d'un fichier du topo : ref est relative à
// baseDir (le dossier du fichier qui la contient) et le résultat doit rester
// dans topoDir, liens symboliques résolus compris. Renvoie le chemin absolu.
func Resolve(topoDir, baseDir, ref string) (string, error) {
	if ref == "" || strings.ContainsRune(ref, 0) || strings.Contains(ref, "\\") ||
		filepath.IsAbs(filepath.FromSlash(ref)) || filepath.VolumeName(ref) != "" {
		return "", ErrEscape
	}
	if err := checkComponents(ref); err != nil {
		return "", err
	}
	abs := filepath.Join(baseDir, filepath.FromSlash(ref))
	rel, err := filepath.Rel(topoDir, abs)
	if err != nil {
		return "", ErrEscape
	}
	if rel == "." {
		return abs, nil
	}
	return Join(topoDir, filepath.ToSlash(rel))
}

// local valide un nom relatif à un Root et le normalise en "/".
func local(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) {
		return "", ErrEscape
	}
	n := path.Clean(filepath.ToSlash(name))
	if n == "." {
		return ".", nil
	}
	if !filepath.IsLocal(filepath.FromSlash(n)) {
		return "", ErrEscape
	}
	return n, nil
}

// CheckNoSymlinks vérifie qu'aucun composant existant de name n'est un lien.
func CheckNoSymlinks(root *os.Root, name string) error {
	n, err := local(name)
	if err != nil || n == "." {
		return err
	}
	parts := strings.Split(n, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		st, err := root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%w : %s", ErrSymlink, filepath.Join(root.Name(), filepath.FromSlash(p)))
		}
	}
	return nil
}

// MkdirAll crée name (et ses parents) sous root, en refusant les liens.
func MkdirAll(root *os.Root, name string, perm fs.FileMode) error {
	if err := CheckNoSymlinks(root, name); err != nil {
		return err
	}
	n, err := local(name)
	if err != nil {
		return err
	}
	return root.MkdirAll(n, perm)
}

// RemoveAll supprime name sous root ; refuse si name ou l'un de ses
// composants est un lien symbolique. Un chemin absent n'est pas une erreur.
func RemoveAll(root *os.Root, name string) error {
	if err := CheckNoSymlinks(root, name); err != nil {
		return err
	}
	n, err := local(name)
	if err != nil {
		return err
	}
	if n == "." {
		return i18n.New("refus de supprimer la racine")
	}
	return root.RemoveAll(n)
}

func tmpName(dir string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return path.Join(dir, ".topo-"+hex.EncodeToString(b[:])+".tmp"), nil
}

// Writer écrit un fichier de façon atomique : les données vont dans un
// fichier temporaire du même dossier, renommé par Commit.
type Writer struct {
	root *os.Root
	f    *os.File
	tmp  string
	dst  string
	mode fs.FileMode
}

// Create prépare l'écriture de name sous root (dossiers parents créés, liens
// refusés). Le fichier final n'apparaît qu'au Commit ; Abort annule.
func Create(root *os.Root, name string, mode fs.FileMode) (*Writer, error) {
	n, err := local(name)
	if err != nil || n == "." {
		return nil, errors.Join(ErrEscape, err)
	}
	dir := path.Dir(n)
	if err := MkdirAll(root, dir, 0o755); err != nil {
		return nil, err
	}
	// le fichier final lui-même peut être un lien : le renommage le remplace.
	for range 10 {
		tmp, err := tmpName(dir)
		if err != nil {
			return nil, err
		}
		f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &Writer{root: root, f: f, tmp: tmp, dst: n, mode: mode}, nil
	}
	return nil, i18n.New("création du fichier temporaire impossible")
}

// Write implémente io.Writer.
func (w *Writer) Write(b []byte) (int, error) { return w.f.Write(b) }

// Abort ferme et supprime le fichier temporaire.
func (w *Writer) Abort() {
	if w.f != nil {
		_ = w.f.Close() // abandon : l'erreur n'a pas d'intérêt
		_ = w.root.Remove(w.tmp)
		w.f = nil
	}
}

// Commit synchronise, applique le mode puis renomme sur la destination.
func (w *Writer) Commit() error {
	_, err := w.commit(nil)
	return err
}

// CommitAt est Commit avec une date de modification posée sur le fichier
// temporaire avant le renommage : le fichier n'apparaît jamais sous une autre
// date. Renvoie la date (ns) du fichier écrit, telle que le système l'a retenue.
func (w *Writer) CommitAt(t time.Time) (int64, error) { return w.commit(&t) }

func (w *Writer) commit(at *time.Time) (int64, error) {
	if w.f == nil {
		return 0, i18n.New("écriture déjà terminée")
	}
	f := w.f
	w.f = nil
	fail := func(err error) (int64, error) {
		_ = f.Close() // l'erreur d'origine prime
		_ = w.root.Remove(w.tmp)
		return 0, err
	}
	// Mode posé par le descripteur (fchmod) et non par Root.Chmod : celui-ci
	// passe par fchmodat2, que le filtre seccomp d'Android interdit (processus
	// tué par SIGSYS, par exemple sous Termux).
	if err := f.Chmod(w.mode); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		_ = w.root.Remove(w.tmp)
		return 0, err
	}
	var mtime int64
	if at != nil {
		if err := w.root.Chtimes(w.tmp, *at, *at); err != nil {
			_ = w.root.Remove(w.tmp)
			return 0, err
		}
		st, err := w.root.Stat(w.tmp)
		if err != nil {
			_ = w.root.Remove(w.tmp)
			return 0, err
		}
		mtime = st.ModTime().UnixNano()
	}
	if err := w.root.Rename(w.tmp, w.dst); err != nil {
		_ = w.root.Remove(w.tmp)
		return 0, err
	}
	// Le renommage lui-même n'est durable qu'une fois le dossier synchronisé : sans cela,
	// une panne juste après peut ramener l'ancien contenu. Au mieux : certains systèmes de
	// fichiers refusent fsync sur un dossier, le fichier écrit reste valable.
	_ = syncDir(w.root, path.Dir(w.dst))
	return mtime, nil
}

// syncDir synchronise le dossier dir de root (entrées : renommages, créations). Sans
// effet sous Windows (un dossier ne s'y synchronise pas).
func syncDir(root *os.Root, dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// CopyFromAt est CopyFrom avec la date de modification t posée avant le renommage.
func CopyFromAt(root *os.Root, name string, r io.Reader, mode fs.FileMode, t time.Time) error {
	w, err := Create(root, name, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Abort()
		return err
	}
	_, err = w.CommitAt(t)
	return err
}

// Prune supprime sous root/dir tout ce qui n'est pas dans keep (chemins relatifs
// à root, avec "/"), sous-dossiers compris ; un lien est supprimé lui-même, jamais
// suivi. Un dossier dir absent n'est pas une erreur.
func Prune(root *os.Root, dir string, keep map[string]bool) error {
	if err := CheckNoSymlinks(root, dir); err != nil {
		return err
	}
	n, err := local(dir)
	if err != nil || n == "." {
		return errors.Join(ErrEscape, err)
	}
	d, err := root.Open(n)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	_ = d.Close() // lecture seule
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := path.Join(n, e.Name())
		if keep[p] {
			continue
		}
		if e.IsDir() { // un dossier dont une entrée est gardée reste
			sub := false
			for k := range keep {
				if strings.HasPrefix(k, p+"/") {
					sub = true
					break
				}
			}
			if sub {
				if err := Prune(root, p, keep); err != nil {
					return err
				}
				continue
			}
		}
		if err := root.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

// WriteFile écrit data dans name sous root, atomiquement et sans suivre de lien.
func WriteFile(root *os.Root, name string, data []byte, mode fs.FileMode) error {
	w, err := Create(root, name, mode)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return err
	}
	return w.Commit()
}

// CopyFrom écrit le contenu de r dans name sous root (atomique).
func CopyFrom(root *os.Root, name string, r io.Reader, mode fs.FileMode) error {
	w, err := Create(root, name, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Abort()
		return err
	}
	return w.Commit()
}

// Reserve réserve un nom libre dir/stem+ext (puis stem-2+ext, stem-3+ext…) en
// le créant avec O_EXCL : deux réservations concurrentes n'obtiennent jamais
// le même nom. Le fichier créé est vide ; l'appelant le remplace par un
// renommage (WriteFile) ou le supprime.
func Reserve(root *os.Root, dir, stem, ext string) (string, error) {
	if err := MkdirAll(root, dir, 0o755); err != nil {
		return "", err
	}
	name := stem + ext
	for n := 2; n < 10000; n++ {
		f, err := root.OpenFile(path.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			if err := f.Close(); err != nil {
				return "", err
			}
			return path.Join(dir, name), nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		name = fmt.Sprintf("%s-%d%s", stem, n, ext)
	}
	return "", i18n.New("aucun nom libre")
}

// CheckOutputDir vérifie qu'un dossier de sortie n'est pas détourné par un
// lien symbolique : le dernier composant de dir et tous ceux situés sous
// trusted (le dossier du topo) ne doivent pas être des liens. Les composants
// au-dessus de trusted (choisis par l'utilisateur) ne sont pas contrôlés.
func CheckOutputDir(trusted, dir string) error {
	dir = filepath.Clean(dir)
	var chain []string
	if rel, err := filepath.Rel(trusted, dir); err == nil && Within(trusted, dir) && rel != "." {
		cur := trusted
		for _, p := range strings.Split(rel, string(filepath.Separator)) {
			cur = filepath.Join(cur, p)
			chain = append(chain, cur)
		}
	} else {
		chain = []string{dir}
	}
	for _, p := range chain {
		st, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return i18n.Errorf("%w : %s (dossier de sortie)", ErrSymlink, p)
		}
		if !st.IsDir() {
			return i18n.Errorf("%s n'est pas un dossier", p)
		}
	}
	return nil
}

// OpenDir crée dir si besoin et l'ouvre comme racine ; refuse un lien en
// dernier composant.
func OpenDir(dir string) (*os.Root, error) {
	if st, err := os.Lstat(dir); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w : %s", ErrSymlink, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if st, err := os.Lstat(dir); err != nil || st.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w : %s", ErrSymlink, dir)
	}
	return os.OpenRoot(dir)
}

// Marker est le marqueur d'un dossier de sortie créé par topo : sans lui, un
// dossier non vide n'est jamais vidé (il peut contenir des fichiers de
// l'utilisateur, par exemple lorsque -o désigne un dossier existant).
//
// Le marqueur est posé À CÔTÉ du dossier (<parent>/.<nom>.topo-output), jamais
// dedans : le dossier du site est publié tel quel, il ne doit contenir aucun
// fichier caché (certains hébergeurs refusent les dotfiles, ce qui ferait échouer
// le précache hors ligne). Les sorties des versions antérieures, qui portaient un
// fichier .topo-output dans le dossier, restent reconnues.
const Marker = ".topo-output"

// MarkerPath est le chemin du marqueur de dir.
func MarkerPath(dir string) string {
	dir = filepath.Clean(dir)
	return filepath.Join(filepath.Dir(dir), "."+filepath.Base(dir)+Marker)
}

// ErrNotOwned : le dossier existe, n'est pas vide et n'a pas été créé par croquis.
var ErrNotOwned = i18n.New("dossier non vide qui n'a pas été créé par croquis")

func isRegular(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

// hasMarker : marqueur voisin, ou marqueur interne d'une version antérieure.
func hasMarker(dir string) bool {
	return isRegular(MarkerPath(dir)) || isRegular(filepath.Join(dir, Marker))
}

const markerText = "dossier géré par croquis : son contenu est recréé à chaque génération\n"

func writeMarker(dir string) error {
	parent := filepath.Dir(filepath.Clean(dir))
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	return WriteFile(root, filepath.Base(MarkerPath(dir)), []byte(markerText), 0o644)
}

// Adopt marque dir comme appartenant à topo s'il existe déjà (dossier de
// sortie créé par une version antérieure, ou dossier de cache propre à topo).
// Un lien ou un fichier est ignoré (ResetDir les refusera).
func Adopt(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return nil
	}
	if hasMarker(dir) {
		return nil
	}
	return writeMarker(dir)
}

// RemoveOutput supprime un dossier de sortie créé par topo et son marqueur.
func RemoveOutput(dir string) error {
	err := os.RemoveAll(dir)
	if e := os.Remove(MarkerPath(dir)); e != nil && !errors.Is(e, fs.ErrNotExist) && err == nil {
		err = e
	}
	return err
}

// ResetDir recrée dir vide et l'ouvre comme racine. Refuse un lien (dir
// lui-même ou un composant déjà présent sous dir), et refuse de vider un
// dossier non vide qui ne porte pas le marqueur de topo (ErrNotOwned) : rien
// de ce que topo n'a pas créé n'est supprimé. Le marqueur est posé à côté de
// dir (voir Marker) : le dossier recréé ne contient que ce que le rendu y écrit.
func ResetDir(dir string) (*os.Root, error) { return ResetDirKeep(dir) }

// ResetDirKeep est ResetDir en conservant les sous-dossiers keep (noms de premier
// niveau, ex. "images") : ils servent de cache d'une génération à la suivante
// (voir Prune). Un composant keep qui est un lien ou un fichier est supprimé.
func ResetDirKeep(dir string, keep ...string) (*os.Root, error) {
	st, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	case st.Mode()&fs.ModeSymlink != 0:
		return nil, fmt.Errorf("%w : %s", ErrSymlink, dir)
	case !st.IsDir():
		return nil, i18n.Errorf("%s n'est pas un dossier", dir)
	default:
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		if len(entries) > 0 && !hasMarker(dir) {
			return nil, i18n.Errorf("%w : %s contient déjà des fichiers ; topo ne supprime que ce qu'il a créé. Choisissez un dossier de sortie neuf ou vide (option -o)", ErrNotOwned, dir)
		}
		// os.RemoveAll ne suit pas les liens rencontrés dessous : il les supprime.
		if len(keep) == 0 {
			if err := os.RemoveAll(dir); err != nil {
				return nil, err
			}
		} else {
			for _, e := range entries {
				if slices.Contains(keep, e.Name()) {
					if st, err := os.Lstat(filepath.Join(dir, e.Name())); err == nil && st.IsDir() {
						continue
					}
				}
				if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
					return nil, err
				}
			}
		}
	}
	root, err := OpenDir(dir)
	if err != nil {
		return nil, err
	}
	if err := writeMarker(dir); err != nil {
		_ = root.Close() // l'erreur d'origine prime
		return nil, err
	}
	return root, nil
}
