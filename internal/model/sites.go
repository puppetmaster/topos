package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Plafonds des champs d'un site.
const (
	MaxSiteName        = 120
	MaxSiteApproach    = 300
	MaxSiteDescription = 64 << 10
)

var siteKeyOrder = []string{"name", "draft", "warning", "description", "approach", "location", "parking", "foot", "trail", "panorama", "thumb", "cover", "cover_design", "poster", "pages", "sectors"}

// SiteEdit est l'état éditable de site.yaml : tous les champs sont toujours
// fournis ; une valeur vide retire la clé. `sectors:` n'est pas touché (voir
// SaveSiteOrder).
type SiteEdit struct {
	Name, Description, Approach string
	// Warning : nil = ne pas toucher à `warning` ; chaîne vide = retirer la clé.
	Warning *string
	// Draft : nil = ne pas toucher ; vrai = `draft: true` (site en construction) ; faux = clé retirée.
	Draft *bool
	// Location : nil retire la clé.
	Location *Location
	// Parking, Foot : accès au site. ParkingSet / FootSet vrai = valeur fournie
	// (nil retire la clé) ; faux = clé `parking:` / `foot:` non touchée.
	Parking, Foot       *Location
	ParkingSet, FootSet bool
	// Trail : sentier d'approche ; nil = ne pas toucher, vide = clé retirée.
	Trail *Trail
	// Panorama : nil retire la clé ; une légende sans image est refusée.
	// L'image est relative au dossier du site.
	Panorama *Panorama
	// Thumb : vignette du site, relative au dossier du site. Nil = ne pas toucher ;
	// vide = clé retirée (vignette automatique : première photo des secteurs).
	Thumb *string
	// Cover : couverture du PDF du site seul, relative au dossier du site. Nil = ne pas
	// toucher ; vide = clé retirée (la vignette, ou une mosaïque de photos).
	Cover *string
	// CoverDesign : couverture composée. Nil = ne pas toucher ; vide = clé retirée.
	CoverDesign *CoverDesign
	// Poster : affiche du site. PosterSet vrai = valeur fournie (nil retire la clé) ; faux = clé non touchée.
	Poster    *Poster
	PosterSet bool
}

func (e *SiteEdit) validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return i18n.New("le nom du site est obligatoire")
	}
	if err := e.CoverDesign.Validate(); err != nil {
		return err
	}
	if err := oneLineField("nom du site", e.Name, MaxSiteName); err != nil {
		return err
	}
	if err := oneLineField("accès", e.Approach, MaxSiteApproach); err != nil {
		return err
	}
	if len(e.Description) > MaxSiteDescription || !utf8.ValidString(e.Description) || strings.ContainsRune(e.Description, 0) {
		return i18n.Errorf("description : texte invalide ou trop long (%d Ko au plus)", MaxSiteDescription>>10)
	}
	if e.Warning != nil {
		if err := ValidWarning(strings.TrimSpace(*e.Warning)); err != nil {
			return i18n.Errorf("avertissement : %w", err)
		}
	}
	if err := checkGeo(e.Location, e.Parking, e.Foot); err != nil {
		return err
	}
	if e.Trail != nil {
		if err := e.Trail.Validate(); err != nil {
			return err
		}
	}
	if err := e.Poster.Validate(); err != nil {
		return err
	}
	if e.Panorama != nil {
		if err := oneLineField("légende du panorama", e.Panorama.Caption, MaxCaptionLen); err != nil {
			return err
		}
		if e.Panorama.Image == "" && strings.TrimSpace(e.Panorama.Caption) != "" {
			return i18n.New("panorama : une légende exige une image")
		}
	}
	return nil
}

func applySite(topoDir, siteDir string, root *yaml.Node, e SiteEdit) error {
	setStr(root, "name", strings.TrimSpace(e.Name), false, siteKeyOrder)
	desc := strings.TrimRight(strings.ReplaceAll(e.Description, "\r\n", "\n"), " \n\t")
	if strings.Contains(desc, "\n") {
		desc += "\n" // texte sur plusieurs lignes : bloc littéral, terminé par un saut de ligne
	}
	setStr(root, "description", desc, true, siteKeyOrder)
	setStr(root, "approach", strings.TrimSpace(e.Approach), true, siteKeyOrder)
	if e.Warning != nil {
		setStr(root, "warning", strings.TrimSpace(*e.Warning), true, siteKeyOrder)
	}
	if e.Draft != nil {
		if *e.Draft {
			setScalar(root, "draft", "true", "!!bool", siteKeyOrder)
		} else {
			mapDel(root, "draft")
		}
	}
	setGeo(root, "location", e.Location, siteKeyOrder)
	if e.ParkingSet {
		setGeo(root, "parking", e.Parking, siteKeyOrder)
	}
	if e.FootSet {
		setGeo(root, "foot", e.Foot, siteKeyOrder)
	}
	if e.Trail != nil {
		setTrail(root, *e.Trail)
	}
	if e.Thumb != nil {
		th := strings.TrimSpace(*e.Thumb)
		cur := ""
		if _, n := mapGet(root, "thumb"); n != nil {
			cur = n.Value
		}
		if th != "" && th != cur { // une image n'est contrôlée que si elle change
			if err := checkImageFileIn(topoDir, siteDir, "thumb", th); err != nil {
				return err
			}
		}
		setStr(root, "thumb", th, true, siteKeyOrder)
	}
	if e.Cover != nil {
		cv := strings.TrimSpace(*e.Cover)
		cur := ""
		if _, n := mapGet(root, "cover"); n != nil {
			cur = n.Value
		}
		if cv != "" && cv != cur { // une image n'est contrôlée que si elle change
			if err := checkImageFileIn(topoDir, siteDir, "cover", cv); err != nil {
				return err
			}
		}
		setStr(root, "cover", cv, true, siteKeyOrder)
	}
	if e.CoverDesign != nil {
		if err := e.CoverDesign.checkNewImages(root, topoDir, siteDir); err != nil {
			return err
		}
		if err := setCoverDesign(root, e.CoverDesign, siteKeyOrder); err != nil {
			return err
		}
	}
	if e.PosterSet {
		if p := e.Poster; p != nil && strings.TrimSpace(p.Image) != "" {
			cur := ""
			if _, old := mapGet(root, "poster"); old != nil && old.Kind == yaml.MappingNode {
				if _, n := mapGet(old, "image"); n != nil {
					cur = n.Value
				}
			}
			if img := strings.TrimSpace(p.Image); img != cur { // une image n'est contrôlée que si elle change
				if err := checkImageFileIn(topoDir, siteDir, "poster.image", img); err != nil {
					return err
				}
			}
		}
		setPoster(root, e.Poster)
	}
	if e.Panorama == nil || strings.TrimSpace(e.Panorama.Image) == "" {
		mapDel(root, "panorama")
		return nil
	}
	img := strings.TrimSpace(e.Panorama.Image)
	cur := ""
	_, old := mapGet(root, "panorama")
	if old != nil && old.Kind == yaml.MappingNode {
		if _, n := mapGet(old, "image"); n != nil {
			cur = n.Value
		}
	}
	if cur != img { // une image n'est contrôlée que si elle change
		if err := checkImageFileIn(topoDir, siteDir, "panorama.image", img); err != nil {
			return err
		}
	}
	pm := subMap(root, "panorama", siteKeyOrder)
	setStr(pm, "image", img, false, []string{"image", "caption"})
	setStr(pm, "caption", strings.TrimSpace(e.Panorama.Caption), true, []string{"image", "caption"})
	if e.Panorama.Annotations != nil { // nil : annotations non touchées
		if err := setAnnotations(pm, e.Panorama.Annotations, []string{"image", "caption", "annotations"}); err != nil {
			return invalid(i18n.Errorf("panorama : %w", err))
		}
	}
	return nil
}

// SaveSite réécrit site.yaml à partir de e (arbre yaml.v3 : commentaires, ordre
// des clés, `sectors:` et champs inconnus conservés ; valeur inchangée non
// réécrite). Refuse un site implicite (ses métadonnées sont dans topo.yaml :
// SaveTopo). Si modTimeNano != 0, le fichier doit avoir cette date de
// modification (sinon ErrConflict). Écriture atomique avec .bak. Renvoie la
// nouvelle date de modification (ns).
func SaveSite(topoDir string, st *Site, e SiteEdit, modTimeNano int64) (int64, error) {
	if st.Implicit {
		return 0, invalidf("le site implicite d'un topo hérité n'a pas de site.yaml (convertissez le topo avec « croquis migrate »)")
	}
	defer LockSector(st.Path)()
	doc, base, err := readDoc(st.Path, modTimeNano)
	if err != nil {
		return 0, err
	}
	if err := e.validate(); err != nil {
		return 0, invalid(err)
	}
	before, err := encodeDoc(doc, func([]byte) error { return nil })
	if err != nil {
		return 0, err
	}
	if err := applySite(topoDir, st.Dir, doc.Content[0], e); err != nil {
		return 0, invalid(err)
	}
	after, err := encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Site{}) })
	if err != nil {
		return 0, err
	}
	if string(before) == string(after) {
		return base, nil // date du contenu lu
	}
	return writeBytes(st.Path, after, base)
}

// SiteYAML calcule en mémoire le site.yaml qu'écrirait SaveSite (aperçu d'un
// brouillon : rien n'est écrit, pas de contrôle de conflit).
func SiteYAML(topoDir string, st *Site, e SiteEdit) ([]byte, error) {
	if st.Implicit {
		return nil, invalidf("site implicite : pas de site.yaml")
	}
	doc, _, err := readDoc(st.Path, 0)
	if err != nil {
		return nil, err
	}
	if err := e.validate(); err != nil {
		return nil, invalid(err)
	}
	if err := applySite(topoDir, st.Dir, doc.Content[0], e); err != nil {
		return nil, invalid(err)
	}
	return encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Site{}) })
}

// ValidSiteName vérifie le nom d'un nouveau site et renvoie son nom nettoyé et
// son identifiant (nom de dossier).
func ValidSiteName(name string) (clean, slug string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", i18n.New("le nom du site est vide")
	}
	if len([]rune(name)) > MaxSiteName {
		return "", "", i18n.Errorf("nom trop long (%d caractères au plus)", MaxSiteName)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", "", i18n.New("le nom contient un caractère de contrôle")
		}
	}
	slug = Slugify(name)
	if !ValidSlug(slug) {
		return "", "", i18n.New("nom de site invalide : il doit contenir au moins une lettre ou un chiffre")
	}
	if ReservedSiteSlug(slug) {
		return "", "", i18n.Errorf("nom de site réservé (%q désigne un dossier du site généré)", slug)
	}
	return name, slug, nil
}

// SiteTemplate renvoie le YAML d'un nouveau site (sans secteur : CreateSite
// écrit aussi un premier secteur et `sectors:` n'est pas nécessaire).
func SiteTemplate(name string) string {
	q, err := yaml.Marshal(name)
	n := strings.TrimSpace(string(q))
	if err != nil {
		n = fmt.Sprintf("%q", name)
	}
	return "name: " + n + "\n"
}

// CreateSite crée sites/<slug>/site.yaml (slug = identifiant du nom) et un
// premier secteur (firstSector, « Premier secteur » si vide). Refuse un nom
// dont le dossier existe déjà, ou un topo hérité (sectors/ à la racine :
// « croquis migrate » d'abord). Ne touche pas à `sites:` de topo.yaml : voir
// SaveSiteListOrder. Renvoie le slug du site et le chemin relatif du secteur
// (à topoDir). Si la création du secteur échoue, le site n'est pas laissé en
// place.
func CreateSite(topoDir, name, firstSector string, example bool) (slug, sectorRel string, err error) {
	name, slug, err = ValidSiteName(name)
	if err != nil {
		return "", "", err
	}
	if firstSector = strings.TrimSpace(firstSector); firstSector == "" {
		firstSector = "Premier secteur"
	}
	if _, err := ValidSectorName(firstSector); err != nil {
		return "", "", err
	}
	if len(globYAML(topoDir, SectorsDir)) > 0 {
		return "", "", i18n.New("ce topo est au format hérité (sectors/ à la racine) : convertissez-le d'abord (croquis migrate)")
	}
	rel := path.Join(SitesDir, slug)
	root, err := safefs.OpenDir(topoDir)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	if _, err := root.Lstat(rel); err == nil {
		return "", "", i18n.Errorf("un site « %s » existe déjà (%s)", slug, rel)
	}
	if err := mount.WriteFile(root, path.Join(rel, SiteFile), []byte(SiteTemplate(name)), 0o644); err != nil {
		return "", "", err
	}
	sr, err := CreateSectorIn(filepath.Join(topoDir, SitesDir, slug), firstSector, example)
	if err != nil {
		_ = mount.RemoveAll(root, rel) // le site que nous venons de créer
		return "", "", err
	}
	return slug, path.Join(rel, sr), nil
}

// TrashSite déplace le dossier sites/<slug> tout entier (site.yaml, secteurs,
// images, sauvegardes) dans <topo>/.corbeille/<horodatage>-site-<slug> ; rien
// n'est supprimé. Les garde-fous (dernier site, site implicite) sont ceux de
// DeleteSite. Renvoie le chemin relatif du dossier dans la corbeille.
func TrashSite(topoDir, slug string) (string, error) {
	if !ValidSlug(slug) {
		return "", i18n.Errorf("identifiant de site %q invalide", slug)
	}
	rel := path.Join(SitesDir, slug)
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
	if !st.IsDir() {
		return "", i18n.Errorf("%s n'est pas un dossier", rel)
	}
	if err := mount.MkdirAll(root, TrashDir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	name := stamp + "-site-" + slug
	for n := 2; ; n++ {
		if _, err := root.Lstat(path.Join(TrashDir, name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if n > 1000 {
			return "", i18n.New("aucun nom libre dans la corbeille")
		}
		name = fmt.Sprintf("%s-site-%d-%s", stamp, n, slug)
	}
	dst := path.Join(TrashDir, name)
	if err := mount.Rename(root, rel, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// DeleteSite met le site slug à la corbeille (TrashSite) et le retire de
// `sites:` de topo.yaml s'il y figure (contrôle de conflit sur topoMTime si non
// nul ; retour arrière si le déplacement échoue). Refuse le dernier site et le
// site implicite d'un topo hérité. t est le topo chargé.
func DeleteSite(t *Topo, slug string, topoMTime int64) (string, error) {
	trashed, _, err := DeleteSiteAt(t, slug, topoMTime)
	return trashed, err
}

// DeleteSiteAt est DeleteSite et renvoie aussi la date de topo.yaml après l'opération
// (celle de l'écriture de `sites:` ; sinon celle du contenu chargé).
func DeleteSiteAt(t *Topo, slug string, topoMTime int64) (string, int64, error) {
	st := t.Site(slug)
	switch {
	case st == nil:
		return "", 0, invalidf("site %q inconnu", slug)
	case st.Implicit:
		return "", 0, invalidf("le site implicite d'un topo hérité ne peut pas être supprimé")
	case len(t.Sites) <= 1:
		return "", 0, invalidf("un topo doit garder au moins un site")
	}
	defer LockSector(st.Path)() // pas d'enregistrement du site pendant le déplacement
	var before []string
	topoM := t.MTime
	if len(t.SiteOrder) > 0 {
		before = append(before, t.SiteOrder...)
		var after []string
		for _, s := range before {
			if s != slug {
				after = append(after, s)
			}
		}
		mt, err := SaveSiteListOrder(t.Dir, after, topoMTime)
		if err != nil {
			return "", 0, err
		}
		topoM = mt
	}
	trashed, err := TrashSite(t.Dir, slug)
	if err != nil {
		if before != nil {
			_, _ = SaveSiteListOrder(t.Dir, before, 0) // retour arrière
		}
		return "", 0, err
	}
	return trashed, topoM, nil
}
