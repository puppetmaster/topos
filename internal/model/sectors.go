package model

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// TrashDir est le dossier (sous celui du topo) où atterrissent les secteurs
// supprimés depuis l'éditeur : rien n'est jamais détruit.
const TrashDir = ".corbeille"

// MaxSectorName borne le nom d'un nouveau secteur.
const MaxSectorName = 120

var topoKeyOrder = []string{"title", "subtitle", "date", "lang", "grading", "theme", "cover", "cover_title",
	"panorama", "location", "authors", "license", "intro", "pdf", "sectors"}

var numPrefixRe = regexp.MustCompile(`^\d+[-_]`)

// SectorSlug renvoie l'identifiant de secteur d'un nom de fichier (sans dossier) :
// le nom sans extension ni préfixe numérique « NN- ».
func SectorSlug(file string) string {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	return Slugify(numPrefixRe.ReplaceAllString(base, ""))
}

// SectorFileRel normalise une entrée de `sectors:` : un nom sans dossier
// désigne un fichier de sectors/.
func SectorFileRel(entry string) string {
	e := path.Clean(filepath.ToSlash(entry))
	if !strings.Contains(e, "/") {
		return "sectors/" + e
	}
	return e
}

// ValidSectorName vérifie le nom d'un nouveau secteur et renvoie son nom nettoyé.
func ValidSectorName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("le nom du secteur est vide")
	}
	if len([]rune(name)) > MaxSectorName {
		return "", fmt.Errorf("nom trop long (%d caractères au plus)", MaxSectorName)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("le nom contient un caractère de contrôle")
		}
	}
	if s := Slugify(name); s == "" || !ValidSlug(s) {
		return "", errors.New("nom de secteur invalide : il doit contenir au moins une lettre ou un chiffre")
	}
	return name, nil
}

// SectorTemplate renvoie le YAML d'un nouveau secteur. Avec example, il
// contient une photo et une voie d'exemple (à remplacer) ; sans, un secteur
// vide, valide tel quel pour l'aperçu.
func SectorTemplate(name string, example bool) string {
	q, err := yaml.Marshal(name)
	if err != nil {
		q = []byte(strconv.Quote(name))
	}
	n := strings.TrimSpace(string(q))
	if !example {
		return "name: " + n + "\ndescription: |\n  Description du secteur (Markdown).\nroutes: []\n"
	}
	return fmt.Sprintf(`name: %s
description: |
  Description du secteur (Markdown).
photos:
  - id: main
    file: ../images/photo.jpg
routes:
  - num: "1"
    name: Première voie
    grade: 5a
    description: Description courte.
    openers: [Nom Prénom]
    line:
      photo: main
      points: [[0.30, 0.95], [0.32, 0.60], [0.33, 0.20]]
`, n)
}

// CreateSector crée sectors/NN-slug.yaml dans le dossier du topo (NN : plus grand
// numéro existant + 1) et renvoie son chemin relatif (« sectors/NN-slug.yaml »).
// Refuse un nom dont l'identifiant existe déjà. Le fichier est écrit par safefs
// (aucun lien suivi). Ne touche pas à `sectors:` de topo.yaml : voir SaveTopoOrder.
func CreateSector(topoDir, name string, example bool) (string, error) {
	name, err := ValidSectorName(name)
	if err != nil {
		return "", err
	}
	slug := Slugify(name)
	existing, _ := filepath.Glob(filepath.Join(topoDir, "sectors", "*.y*ml"))
	maxNum := 0
	for _, f := range existing {
		b := filepath.Base(f)
		if SectorSlug(b) == slug {
			return "", fmt.Errorf("un secteur « %s » existe déjà (%s)", slug, b)
		}
		if m := numPrefixRe.FindString(b); m != "" {
			if n, err := strconv.Atoi(m[:len(m)-1]); err == nil && n > maxNum {
				maxNum = n
			}
		}
	}
	rel := path.Join("sectors", fmt.Sprintf("%02d-%s.yaml", maxNum+1, slug))
	root, err := safefs.OpenDir(topoDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	if _, err := root.Lstat(rel); err == nil {
		return "", fmt.Errorf("%s existe déjà", rel)
	}
	if err := safefs.WriteFile(root, rel, []byte(SectorTemplate(name, example)), 0o644); err != nil {
		return "", err
	}
	return rel, nil
}

// TrashSector déplace le fichier secteur rel (et son .bak) dans <topo>/.corbeille/
// sous un nom daté ; rien n'est supprimé. Renvoie le chemin relatif du fichier
// dans la corbeille.
func TrashSector(topoDir, rel string) (string, error) {
	rel = path.Clean(filepath.ToSlash(rel))
	if ext := strings.ToLower(path.Ext(rel)); ext != ".yaml" && ext != ".yml" {
		return "", fmt.Errorf("%s n'est pas un fichier YAML", rel)
	}
	root, err := os.OpenRoot(topoDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // pas d'écriture en attente
	if err := safefs.CheckNoSymlinks(root, rel); err != nil {
		return "", err
	}
	st, err := root.Lstat(rel)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s n'est pas un fichier", rel)
	}
	if err := safefs.MkdirAll(root, TrashDir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	base := path.Base(rel)
	name := stamp + "-" + base
	for n := 2; ; n++ {
		if _, err := root.Lstat(path.Join(TrashDir, name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if n > 1000 {
			return "", errors.New("aucun nom libre dans la corbeille")
		}
		name = fmt.Sprintf("%s-%d-%s", stamp, n, base)
	}
	dst := path.Join(TrashDir, name)
	if err := root.Rename(rel, dst); err != nil {
		return "", err
	}
	if _, err := root.Lstat(rel + ".bak"); err == nil {
		_ = root.Rename(rel+".bak", dst+".bak") // la sauvegarde suit, si possible
	}
	return dst, nil
}

// SaveTopoOrder écrit `sectors:` de topo.yaml : files = chemins relatifs
// (« sectors/NN-x.yaml »), dans l'ordre voulu. L'arbre yaml.v3 est édité :
// commentaires, ordre des clés et champs inconnus sont conservés ; la forme des
// entrées existantes (nom seul ou chemin) aussi. Si modTimeNano != 0, topo.yaml
// doit avoir cette date de modification (sinon ErrConflict). Écriture atomique
// avec sauvegarde topo.yaml.bak. Renvoie la nouvelle date de modification (ns).
func SaveTopoOrder(topoDir string, files []string, modTimeNano int64) (int64, error) {
	p := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(p)()
	doc, err := readDoc(p, modTimeNano)
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	var rels []string
	for _, f := range files {
		r := SectorFileRel(f)
		if ext := strings.ToLower(path.Ext(r)); ext != ".yaml" && ext != ".yml" {
			return 0, invalidf("%q n'est pas un fichier YAML", f)
		}
		if _, err := safefs.Join(topoDir, r); err != nil {
			return 0, invalidf("%q : %v", f, err)
		}
		if seen[r] {
			return 0, invalidf("%q en double", f)
		}
		seen[r] = true
		rels = append(rels, r)
	}
	root := doc.Content[0]
	_, seq := mapGet(root, "sectors")
	old := map[string]*yaml.Node{}
	bare := true // forme des nouvelles entrées : nom seul si les existantes le sont
	if seq != nil && seq.Kind == yaml.SequenceNode {
		for i, c := range seq.Content {
			if c.Kind != yaml.ScalarNode {
				return 0, invalidf("sectors : entrée qui n'est pas un nom de fichier")
			}
			old[SectorFileRel(c.Value)] = c
			if i == 0 {
				bare = !strings.Contains(c.Value, "/")
			}
		}
	}
	var content []*yaml.Node
	for _, r := range rels {
		if n, ok := old[r]; ok {
			content = append(content, n)
			continue
		}
		v := r
		if bare && path.Dir(r) == "sectors" {
			v = path.Base(r)
		}
		content = append(content, scalarNode(v, "!!str"))
	}
	if seq == nil || seq.Kind != yaml.SequenceNode {
		seq = &yaml.Node{Kind: yaml.SequenceNode}
		mapSet(root, "sectors", seq, topoKeyOrder)
	} else if seq.Style&yaml.FlowStyle != 0 && len(content) == 0 {
		seq.Style = 0
	}
	seq.Content = content
	return writeDocValid(p, doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}
