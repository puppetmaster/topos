package model

import (
	"cmp"
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Valeurs par défaut des champs de topo.yaml : une clé réglée à sa valeur par
// défaut est retirée du fichier plutôt qu'écrite.
const (
	DefaultLang        = "fr"
	DefaultGrading     = "french"
	DefaultPaper       = "a4"
	DefaultOrientation = "landscape"
)

// Plafonds des champs de la page « Topo » de l'éditeur.
const (
	MaxTitle       = 200
	MaxSubtitle    = 300
	MaxLicense     = 200
	MaxCaptionLen  = 500
	MaxCredits     = 30
	MaxCreditNames = 60
	MaxCreditText  = 120
	MaxIntroBytes  = 256 << 10
)

// Papers et Orientations : valeurs acceptées de pdf.paper et pdf.orientation.
var (
	Papers       = []string{"a4", "a5"}
	Orientations = []string{"landscape", "portrait"}
	Langs        = i18n.Langs() // langues des textes générés : celles des catalogues (internal/i18n/locales)
)

// CommonLicenses : licences proposées par l'éditeur (le champ reste libre).
var CommonLicenses = []string{"CC BY 4.0", "CC BY-SA 4.0", "CC BY-NC 4.0", "CC BY-NC-SA 4.0", "CC BY-ND 4.0", "CC BY-NC-ND 4.0"}

var ccRe = regexp.MustCompile(`(?i)^CC[ -]((?:BY|NC|SA|ND)(?:[- ](?:NC|SA|ND))*)[ -](\d\.\d)$`)

// LicenseURL renvoie l'adresse de la licence Creative Commons désignée par l, ou
// "" si l n'en est pas une (texte libre). Un seul endroit : le PDF, le site et
// l'éditeur l'utilisent.
func LicenseURL(l string) string {
	m := ccRe.FindStringSubmatch(strings.TrimSpace(l))
	if m == nil {
		return ""
	}
	return fmt.Sprintf("https://creativecommons.org/licenses/%s/%s/", strings.ToLower(strings.ReplaceAll(m[1], " ", "-")), m[2])
}

func inList(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// ValidDate : vide, AAAA-MM ou AAAA-MM-JJ (date de calendrier existante).
func ValidDate(s string) bool {
	switch len(s) {
	case 0:
		return true
	case 7:
		_, err := time.Parse("2006-01", s)
		return err == nil
	case 10:
		_, err := time.Parse("2006-01-02", s)
		return err == nil
	}
	return false
}

// ValidLang : vide (français) ou une langue gérée par les rendus.
func ValidLang(s string) bool { return s == "" || inList(Langs, s) }

// ValidPaper et ValidOrientation : vide (valeur par défaut) ou valeur connue.
func ValidPaper(s string) bool       { return s == "" || inList(Papers, s) }
func ValidOrientation(s string) bool { return s == "" || inList(Orientations, s) }

// CheckLocation vérifie des coordonnées WGS 84.
func CheckLocation(lat, lon float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return i18n.Errorf("latitude %v hors de [-90, 90]", lat)
	}
	if math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return i18n.Errorf("longitude %v hors de [-180, 180]", lon)
	}
	return nil
}

// IsRaster indique si name a l'extension d'une image que les rendus savent lire
// (JPEG, PNG, WebP ou GIF).
func IsRaster(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	}
	return false
}

// OpenerCount : un ouvreur et son nombre de voies.
type OpenerCount struct {
	Name  string
	Count int
}

// OpenerCounts renvoie les ouvreurs de toutes les voies avec leur nombre de
// voies, dans l'ordre de Openers (voies décroissantes puis nom) : c'est ce
// qu'agrègent le site et le PDF.
func (t *Topo) OpenerCounts() []OpenerCount {
	counts := map[string]int{}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	var out []OpenerCount
	for _, n := range t.Openers() {
		out = append(out, OpenerCount{Name: n, Count: counts[n]})
	}
	return out
}

// GradeImpact est le résultat d'un essai de changement de système de cotation.
type GradeImpact struct {
	Total      int      // cotations de voies et de longueurs non vides
	Unreadable int      // celles que le nouveau système ne sait pas lire
	Examples   []string // quelques-unes, « secteur · voie : cotation »
}

// GradeImpact compte, sans rien modifier, les cotations (voies et longueurs) que
// le système sys ne lirait pas.
func (t *Topo) GradeImpact(sys grade.System) GradeImpact {
	var gi GradeImpact
	check := func(sec *Sector, label, g string) {
		if strings.TrimSpace(g) == "" {
			return
		}
		gi.Total++
		if _, ok := sys.Parse(g); ok {
			return
		}
		gi.Unreadable++
		if len(gi.Examples) < 5 {
			gi.Examples = append(gi.Examples, fmt.Sprintf("%s · %s : %s", sec.Name, label, g))
		}
	}
	for _, s := range t.AllSectors() {
		for _, r := range s.Routes {
			label := strings.TrimSpace(r.Num + " " + r.Name)
			check(s, label, r.Grade)
			for i, p := range r.Pitches {
				check(s, fmt.Sprintf("%s (longueur %d)", label, i+1), p.Grade)
			}
		}
	}
	return gi
}

// TopoEdit est l'état éditable de topo.yaml (page « Topo » de l'éditeur) : tous
// les champs sont toujours fournis ; une valeur vide ou égale à la valeur par
// défaut retire la clé du YAML.
type TopoEdit struct {
	Title, Subtitle, Date, Lang, Grading string
	// Langs : langues publiées en plus de Lang (voir Topo.Langs). Nil = ne pas toucher ; vide = clé retirée.
	Langs *[]string
	Cover string
	// Banner : image de l'en-tête du site web. Nil = ne pas toucher ; vide = clé retirée.
	Banner *string
	// CoverTitle : superposer titre et auteurs à la couverture (défaut : oui, clé retirée).
	CoverTitle bool
	// CoverDesign : couverture composée. Nil = ne pas toucher ; vide = clé retirée.
	CoverDesign *CoverDesign
	// Panorama : nil retire la clé ; une légende sans image est refusée.
	Panorama *Panorama
	// MinFormat : format qu'exige ce qui est écrit ailleurs avec cette édition (panorama rangé dans site.yaml quand le
	// topo n'a qu'un site) ; 0 : rien à relever.
	MinFormat int
	// Location : nil retire la clé.
	Location *Location
	// Parking, Foot (format hérité : clés de topo.yaml). ParkingSet / FootSet vrai =
	// valeur fournie (nil retire la clé) ; faux = clé non touchée.
	Parking, Foot       *Location
	ParkingSet, FootSet bool
	// URL : adresse du site publié (voir Topo.URL). Nil = ne pas toucher ; vide = clé retirée.
	URL *string
	// Report : où signaler une erreur (voir Topo.Report). Nil = ne pas toucher ; vide = clé retirée.
	Report *string
	// Weather : météo sur le site (voir Topo.Weather). Nil = ne pas toucher ; faux = clé retirée.
	Weather *bool
	// Authors : liste complète des crédits.
	Authors        []CreditEdit
	License        string
	PDFPaper       string
	PDFOrientation string
	// PDFBooklet : fascicule des voies choisies (pdf.booklet) ; nil = ne pas toucher, faux = clé retirée.
	PDFBooklet *bool
	// Intro : texte de l'introduction (nil = ne pas toucher).
	Intro *IntroEdit
}

// CreditEdit est un rôle à écrire. Orig est sa position dans la liste chargée
// (-1 pour un rôle nouveau) : son nœud YAML (commentaires) est alors réutilisé.
type CreditEdit struct {
	Orig  int
	Role  string
	Names []string
}

// IntroEdit : le Markdown de l'introduction. ModTime, si non nul, est la date de
// modification du fichier d'introduction au chargement (conflit si elle a changé).
type IntroEdit struct {
	Text    string
	ModTime int64
}

func oneLineField(what, v string, max int) error {
	if utf8.RuneCountInString(v) > max {
		return i18n.Errorf("%s : %d caractères au plus", what, max)
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return i18n.Errorf("%s : une seule ligne, sans caractère de contrôle", what)
		}
	}
	return nil
}

// checkImageFile vérifie une image référencée par topo.yaml : extension JPEG ou
// PNG, fichier ordinaire du dossier du topo (liens compris), plafonds de pixels.
func checkImageFile(topoDir, what, rel string) error {
	return checkImageFileIn(topoDir, topoDir, what, rel)
}

// checkImageFileIn est checkImageFile pour une référence relative à baseDir
// (le dossier du fichier YAML qui la contient, dans le topo).
func checkImageFileIn(topoDir, baseDir, what, rel string) error {
	if len(rel) > 512 || !IsRaster(rel) {
		return i18n.Errorf("%s : image JPEG, PNG, WebP ou GIF attendue", what)
	}
	abs, err := safefs.Resolve(topoDir, baseDir, rel)
	if err != nil {
		return fmt.Errorf("%s %q : %w", what, rel, err)
	}
	if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
		return i18n.Errorf("%s %q : fichier introuvable", what, rel)
	}
	if _, _, err := imgproc.ProbeFile(abs); err != nil {
		if errors.Is(err, imgproc.ErrTooLarge) {
			return fmt.Errorf("%s %q : %w", what, rel, err)
		}
		return i18n.Errorf("%s %q : image illisible", what, rel)
	}
	return nil
}

// validate vérifie les champs qui ne dépendent pas du disque.
func (e *TopoEdit) validate() error {
	if strings.TrimSpace(e.Title) == "" {
		return i18n.New("le titre est obligatoire")
	}
	if err := e.CoverDesign.Validate(); err != nil {
		return err
	}
	for _, f := range []struct {
		what, v string
		max     int
	}{{"titre", e.Title, MaxTitle}, {"sous-titre", e.Subtitle, MaxSubtitle}, {"licence", e.License, MaxLicense}} {
		if err := oneLineField(f.what, f.v, f.max); err != nil {
			return err
		}
	}
	if e.URL != nil {
		if u := strings.TrimSpace(*e.URL); u != "" {
			if err := ValidSiteURL(u); err != nil {
				return err
			}
		}
	}
	if e.Report != nil {
		if _, err := ParseReport(*e.Report); err != nil {
			return err
		}
	}
	if !ValidDate(e.Date) {
		return i18n.Errorf("date %q invalide (AAAA-MM ou AAAA-MM-JJ)", e.Date)
	}
	if !ValidLang(e.Lang) {
		return i18n.Errorf("langue %q inconnue (%s)", e.Lang, strings.Join(Langs, "|"))
	}
	if e.Langs != nil {
		main := cmp.Or(e.Lang, DefaultLang)
		seen := map[string]bool{}
		for _, l := range *e.Langs {
			switch {
			case !inList(Langs, l):
				return i18n.Errorf("langue %q inconnue (%s)", l, strings.Join(Langs, "|"))
			case l == main:
				return i18n.Errorf("langs : %s est déjà la langue principale (lang)", l)
			case seen[l]:
				return i18n.Errorf("langs : %s en double", l)
			}
			seen[l] = true
		}
	}
	if e.Grading != "" {
		if _, err := grade.Get(e.Grading); err != nil {
			return err
		}
	}
	if !ValidPaper(e.PDFPaper) {
		return i18n.Errorf("pdf.paper %q inconnu (%s)", e.PDFPaper, strings.Join(Papers, "|"))
	}
	if !ValidOrientation(e.PDFOrientation) {
		return i18n.Errorf("pdf.orientation %q inconnue (%s)", e.PDFOrientation, strings.Join(Orientations, "|"))
	}
	if err := checkGeo(e.Location, e.Parking, e.Foot); err != nil {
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
	if len(e.Authors) > MaxCredits {
		return i18n.Errorf("trop de rôles dans les crédits (%d au plus)", MaxCredits)
	}
	for i, c := range e.Authors {
		where := fmt.Sprintf("crédit %d", i+1)
		if strings.TrimSpace(c.Role) == "" {
			return i18n.Errorf("%s : le rôle est vide", where)
		}
		if err := oneLineField(where+" : rôle", c.Role, MaxCreditText); err != nil {
			return err
		}
		if len(c.Names) == 0 || len(c.Names) > MaxCreditNames {
			return i18n.Errorf("%s (%s) : entre 1 et %d noms", where, strings.TrimSpace(c.Role), MaxCreditNames)
		}
		for _, n := range c.Names {
			if strings.TrimSpace(n) == "" {
				return i18n.Errorf("%s (%s) : un nom est vide", where, strings.TrimSpace(c.Role))
			}
			if err := oneLineField(where+" : nom", n, MaxCreditText); err != nil {
				return err
			}
		}
	}
	return nil
}

// SaveTopoAt est SaveTopo et renvoie aussi la date de l'introduction après
// l'opération (celle de l'écriture ; 0 si elle n'a pas été touchée : le client garde alors la sienne).
func SaveTopoAt(topoDir string, e TopoEdit, modTimeNano int64) (int64, int64, error) {
	p := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(p)()
	doc, base, err := readDoc(p, modTimeNano)
	if err != nil {
		return 0, 0, err
	}
	if err := e.validate(); err != nil {
		return 0, 0, invalid(err)
	}
	valid := func(b []byte) error { return strictUnmarshal(b, &Topo{}) }
	before, err := encodeDoc(doc, func([]byte) error { return nil })
	if err != nil {
		return 0, 0, err
	}
	root := doc.Content[0]
	if err := applyTopo(topoDir, root, e); err != nil {
		return 0, 0, invalid(err)
	}
	iw, err := planIntro(topoDir, root, e.Intro)
	if err != nil {
		return 0, 0, invalid(err)
	}
	after, err := encodeDoc(doc, valid)
	if err != nil {
		return 0, 0, err
	}
	var oldIntro []byte
	var hadIntro bool
	if iw != nil && !iw.setKey {
		oldIntro, _ = os.ReadFile(iw.abs) // planIntro a vérifié que le fichier existe
		hadIntro = true
	}
	var introMT int64
	if iw != nil {
		var err error
		if introMT, err = writeBytes(iw.abs, iw.data, iw.base); err != nil {
			return 0, 0, err
		}
	}
	if bytes.Equal(before, after) && (iw == nil || !iw.setKey) {
		return base, introMT, nil // rien à changer dans topo.yaml : date du contenu lu
	}
	mt, err := writeBytes(p, after, base)
	if err != nil {
		// topo.yaml n'a pas changé : annule aussi l'écriture de l'introduction.
		if iw != nil {
			if iw.setKey {
				_ = mount.RemoveFile(iw.abs) // le fichier créé n'est référencé par rien
			} else if hadIntro {
				_, _ = writeBytes(iw.abs, oldIntro, 0)
			}
		}
		return 0, 0, err
	}
	return mt, introMT, nil
}

// SaveIntro écrit l'introduction seule (éditeur de pages) : in.ModTime est la date du fichier vue par
// l'éditeur (0 : pas de contrôle ; une autre date : ErrConflict). Un premier texte crée le fichier
// (intro.md…) et ajoute `intro:` à topo.yaml. Renvoie les dates de topo.yaml et de l'introduction.
func SaveIntro(topoDir string, in IntroEdit) (int64, int64, error) {
	p := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(p)()
	doc, base, err := readDoc(p, 0)
	if err != nil {
		return 0, 0, err
	}
	root := doc.Content[0]
	iw, err := planIntro(topoDir, root, &in)
	if err != nil {
		return 0, 0, invalid(err)
	}
	if iw == nil { // inchangée (ou vide sans fichier) : dates actuelles
		mt := in.ModTime
		if _, n := mapGet(root, "intro"); n != nil && n.Kind == yaml.ScalarNode {
			if abs, err := safefs.Resolve(topoDir, topoDir, strings.TrimSpace(n.Value)); err == nil {
				if st, err := os.Stat(abs); err == nil {
					mt = st.ModTime().UnixNano()
				}
			}
		}
		return base, mt, nil
	}
	introMT, err := writeBytes(iw.abs, iw.data, iw.base)
	if err != nil {
		return 0, 0, err
	}
	if !iw.setKey {
		return base, introMT, nil
	}
	after, err := encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
	if err == nil {
		var mt int64
		if mt, err = writeBytes(p, after, base); err == nil {
			return mt, introMT, nil
		}
	}
	_ = mount.RemoveFile(iw.abs) // topo.yaml non modifié : le fichier créé n'est référencé par rien
	return 0, 0, err
}

// TopoYAML calcule en mémoire le topo.yaml qu'écrirait SaveTopo pour e (sans
// contrôle de conflit, rien n'est écrit) et, si l'introduction change, son
// nouveau texte (nil sinon).
func TopoYAML(topoDir string, e TopoEdit) ([]byte, *string, error) {
	doc, _, err := readDoc(filepath.Join(topoDir, "topo.yaml"), 0)
	if err != nil {
		return nil, nil, err
	}
	if err := e.validate(); err != nil {
		return nil, nil, invalid(err)
	}
	root := doc.Content[0]
	if err := applyTopo(topoDir, root, e); err != nil {
		return nil, nil, invalid(err)
	}
	iw, err := planIntro(topoDir, root, e.Intro)
	if err != nil {
		return nil, nil, invalid(err)
	}
	after, err := encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
	if err != nil {
		return nil, nil, err
	}
	var intro *string
	if iw != nil {
		t := string(iw.data)
		intro = &t
	}
	return after, intro, nil
}

// setDefaulted écrit une chaîne dont la valeur par défaut est def : vide ou égale
// à def retire la clé ; une valeur effective inchangée laisse le nœud intact.
func setDefaulted(m *yaml.Node, key, val, def string) {
	val = strings.TrimSpace(val)
	if val == "" {
		val = def
	}
	cur := def
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.ScalarNode && n.Value != "" {
		cur = n.Value
	}
	if val == cur {
		return
	}
	if val == def {
		mapDel(m, key)
		return
	}
	setStr(m, key, val, false, topoKeyOrder)
}

// subMap renvoie le sous-dictionnaire key de m, créé (ou remplacé s'il n'est pas
// un dictionnaire) si besoin.
func subMap(m *yaml.Node, key string, order []string) *yaml.Node {
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.MappingNode {
		return n
	}
	n := &yaml.Node{Kind: yaml.MappingNode}
	mapSet(m, key, n, order)
	return n
}

// checkGeo valide la position, le parking et le pied (nil : absent).
func checkGeo(locs ...*Location) error {
	names := []string{"position", "parking", "pied de la falaise"}
	for i, l := range locs {
		if l == nil {
			continue
		}
		if err := CheckLocation(l.Lat, l.Lon); err != nil {
			if i == 0 {
				return err
			}
			return fmt.Errorf("%s : %w", names[i], err)
		}
	}
	return nil
}

// setGeo écrit la clé key (`lat`/`lon`) ; l == nil la retire.
func setGeo(root *yaml.Node, key string, l *Location, order []string) {
	if l == nil {
		mapDel(root, key)
		return
	}
	lm := subMap(root, key, order)
	setCoord(lm, "lat", l.Lat)
	setCoord(lm, "lon", l.Lon)
}

func setCoord(m *yaml.Node, key string, v float64) {
	v = math.Round(v*1e6) / 1e6
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.ScalarNode {
		if cur, err := strconv.ParseFloat(n.Value, 64); err == nil && cur == v {
			return
		}
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	setScalar(m, key, s, "!!float", []string{"lat", "lon"})
}

func applyTopo(topoDir string, root *yaml.Node, e TopoEdit) error {
	setStr(root, "title", strings.TrimSpace(e.Title), false, topoKeyOrder)
	setStr(root, "subtitle", strings.TrimSpace(e.Subtitle), true, topoKeyOrder)
	setStr(root, "date", strings.TrimSpace(e.Date), true, topoKeyOrder)
	setDefaulted(root, "lang", e.Lang, DefaultLang)
	if e.Langs != nil {
		if len(*e.Langs) == 0 {
			mapDel(root, "langs")
		} else {
			seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, l := range *e.Langs {
				seq.Content = append(seq.Content, scalarNode(l, "!!str"))
			}
			mapSet(root, "langs", seq, topoKeyOrder)
			raiseFormat(root, FormatLangs)
		}
	}
	setDefaulted(root, "grading", strings.ToLower(e.Grading), DefaultGrading)
	setStr(root, "license", strings.TrimSpace(e.License), true, topoKeyOrder)
	if e.URL != nil {
		u := strings.TrimSpace(*e.URL)
		setStr(root, "url", u, true, topoKeyOrder)
		if u != "" {
			raiseFormat(root, FormatURL)
		}
	}
	if e.Report != nil {
		v := strings.TrimSpace(*e.Report)
		setStr(root, "report", v, true, topoKeyOrder)
		if v != "" {
			raiseFormat(root, FormatReport)
		}
	}
	if e.Weather != nil {
		if *e.Weather {
			mapSet(root, "weather", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}, topoKeyOrder)
			raiseFormat(root, FormatWeather)
		} else {
			mapDel(root, "weather")
		}
	}

	// Une image n'est contrôlée sur le disque que si elle change : un topo dont la
	// couverture est déjà fautive reste enregistrable.
	curStr := func(m *yaml.Node, key string) string {
		if _, n := mapGet(m, key); n != nil && n.Kind == yaml.ScalarNode {
			return n.Value
		}
		return ""
	}
	cover := strings.TrimSpace(e.Cover)
	if cover != "" && cover != curStr(root, "cover") {
		if err := checkImageFile(topoDir, "cover", cover); err != nil {
			return err
		}
	}
	setStr(root, "cover", cover, true, topoKeyOrder)
	if e.Banner != nil {
		banner := strings.TrimSpace(*e.Banner)
		if banner != "" && banner != curStr(root, "banner") {
			if err := checkImageFile(topoDir, "banner", banner); err != nil {
				return err
			}
		}
		setStr(root, "banner", banner, true, topoKeyOrder)
	}

	if e.CoverDesign != nil {
		if err := e.CoverDesign.checkNewImages(root, topoDir, topoDir); err != nil {
			return err
		}
		if err := setCoverDesign(root, e.CoverDesign, topoKeyOrder); err != nil {
			return err
		}
		if !e.CoverDesign.Empty() {
			raiseFormat(root, FormatCoverDesign)
		}
	}
	switch {
	case e.CoverTitle:
		mapDel(root, "cover_title")
	default:
		setBool(root, "cover_title", false)
	}

	if e.Panorama == nil || strings.TrimSpace(e.Panorama.Image) == "" {
		mapDel(root, "panorama")
	} else {
		img := strings.TrimSpace(e.Panorama.Image)
		_, old := mapGet(root, "panorama")
		if old == nil || old.Kind != yaml.MappingNode || curStr(old, "image") != img {
			if err := checkImageFile(topoDir, "panorama.image", img); err != nil {
				return err
			}
		}
		pm := subMap(root, "panorama", topoKeyOrder)
		setStr(pm, "image", img, false, []string{"image", "caption"})
		setStr(pm, "caption", strings.TrimSpace(e.Panorama.Caption), true, []string{"image", "caption"})
		if e.Panorama.Annotations != nil { // nil : annotations non touchées
			if err := setAnnotations(pm, e.Panorama.Annotations, []string{"image", "caption", "annotations"}); err != nil {
				return invalid(i18n.Errorf("panorama : %w", err))
			}
			if f := AnnotFormat(e.Panorama.Annotations); f > 1 {
				raiseFormat(root, f)
			}
		}
	}

	if e.MinFormat > 1 {
		raiseFormat(root, e.MinFormat)
	}

	setGeo(root, "location", e.Location, topoKeyOrder)
	if e.ParkingSet {
		setGeo(root, "parking", e.Parking, topoKeyOrder)
	}
	if e.FootSet {
		setGeo(root, "foot", e.Foot, topoKeyOrder)
	}

	pm := subMap(root, "pdf", topoKeyOrder)
	setDefaulted(pm, "paper", e.PDFPaper, DefaultPaper)
	setDefaulted(pm, "orientation", e.PDFOrientation, DefaultOrientation)
	if e.PDFBooklet != nil {
		if *e.PDFBooklet {
			setBool(pm, "booklet", true)
			raiseFormat(root, FormatChoice)
		} else {
			mapDel(pm, "booklet")
		}
	}
	if len(pm.Content) == 0 {
		mapDel(root, "pdf")
	}

	return applyCredits(root, e.Authors)
}

func setBool(m *yaml.Node, key string, v bool) {
	val := strconv.FormatBool(v)
	if _, n := mapGet(m, key); n != nil && n.Kind == yaml.ScalarNode {
		if n.Value != val {
			n.Value, n.Tag = val, "!!bool"
		}
		return
	}
	mapSet(m, key, scalarNode(val, "!!bool"), topoKeyOrder)
}

var creditKeyOrder = []string{"role", "names"}

// applyCredits écrit la liste authors ; chaque rôle existant réutilise son nœud.
func applyCredits(root *yaml.Node, list []CreditEdit) error {
	if len(list) == 0 {
		mapDel(root, "authors")
		return nil
	}
	_, seq := mapGet(root, "authors")
	if seq == nil || seq.Kind != yaml.SequenceNode {
		seq = &yaml.Node{Kind: yaml.SequenceNode}
		mapSet(root, "authors", seq, topoKeyOrder)
	}
	old := append([]*yaml.Node(nil), seq.Content...)
	flow := len(old) > 0 && old[0].Kind == yaml.MappingNode && old[0].Style&yaml.FlowStyle != 0
	used := map[int]bool{}
	var content []*yaml.Node
	for i, c := range list {
		var n *yaml.Node
		if c.Orig >= 0 {
			if c.Orig >= len(old) || used[c.Orig] || old[c.Orig].Kind != yaml.MappingNode {
				return i18n.Errorf("crédit %d : référence d'origine %d invalide", i+1, c.Orig)
			}
			used[c.Orig] = true
			n = old[c.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
			if flow {
				n.Style = yaml.FlowStyle
			}
		}
		setStr(n, "role", strings.TrimSpace(c.Role), false, creditKeyOrder)
		setStrList(n, "names", c.Names, creditKeyOrder)
		content = append(content, n)
	}
	seq.Content = content
	return nil
}

// introWrite : écriture du fichier d'introduction décidée par planIntro.
type introWrite struct {
	abs    string
	data   []byte
	setKey bool  // le fichier est nouveau et `intro:` a été ajouté à topo.yaml
	base   int64 // date attendue du fichier existant (0 : pas de contrôle)
}

// FreeIntroName renvoie un nom libre pour un nouveau fichier d'introduction :
// intro.md, puis intro-2.md…
func FreeIntroName(topoDir string) (string, error) {
	for n := 1; n < 1000; n++ {
		name := "intro.md"
		if n > 1 {
			name = fmt.Sprintf("intro-%d.md", n)
		}
		if _, err := os.Lstat(filepath.Join(topoDir, name)); errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
	}
	return "", i18n.New("aucun nom libre pour le fichier d'introduction")
}

// planIntro contrôle l'écriture de l'introduction et renvoie ce qu'il faut
// écrire (nil : rien). Ajoute `intro:` au YAML pour un fichier nouveau.
func planIntro(topoDir string, root *yaml.Node, in *IntroEdit) (*introWrite, error) {
	if in == nil {
		return nil, nil
	}
	if len(in.Text) > MaxIntroBytes {
		return nil, i18n.Errorf("introduction trop longue (%d Ko au plus)", MaxIntroBytes>>10)
	}
	if !utf8.ValidString(in.Text) || strings.ContainsRune(in.Text, 0) {
		return nil, i18n.New("introduction : texte invalide")
	}
	text := strings.ReplaceAll(in.Text, "\r\n", "\n")
	if strings.TrimSpace(text) != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	rel := ""
	if _, n := mapGet(root, "intro"); n != nil && n.Kind == yaml.ScalarNode {
		rel = strings.TrimSpace(n.Value)
	}
	exists := rel != ""
	if !exists {
		if strings.TrimSpace(text) == "" {
			return nil, nil // rien à créer
		}
		var err error
		if rel, err = FreeIntroName(topoDir); err != nil {
			return nil, err
		}
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".md", ".markdown", ".txt":
	default:
		return nil, i18n.Errorf("intro %q : un fichier .md est attendu", rel)
	}
	abs, err := safefs.Resolve(topoDir, topoDir, rel)
	if err != nil {
		return nil, i18n.Errorf("intro %q : %w", rel, err)
	}
	iw := &introWrite{abs: abs, data: []byte(text), setKey: !exists, base: in.ModTime}
	st, err := os.Lstat(abs)
	switch {
	case err == nil && st.Mode()&os.ModeSymlink != 0:
		return nil, i18n.Errorf("intro %q est un lien symbolique : l'éditeur ne l'écrit pas (modifiez le fichier cible à la main)", rel)
	case err == nil && !st.Mode().IsRegular():
		return nil, i18n.Errorf("intro %q n'est pas un fichier", rel)
	case err == nil:
		if !exists {
			return nil, i18n.Errorf("%s existe déjà", rel)
		}
		if in.ModTime != 0 && st.ModTime().UnixNano() != in.ModTime {
			return nil, ErrConflict
		}
		if old, err := os.ReadFile(abs); err == nil && bytes.Equal(old, iw.data) {
			return nil, nil // inchangée
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	case exists:
		return nil, i18n.Errorf("intro %q introuvable", rel)
	}
	if !exists {
		mapSet(root, "intro", scalarNode(rel, "!!str"), topoKeyOrder)
	}
	return iw, nil
}

// legacyGeoKeys liste les clés géographiques (location, parking, foot) présentes
// dans topo.yaml, qui n'ont leur place que dans le format hérité.
func legacyGeoKeys(t *Topo) []string {
	var ks []string
	if t.LegacyLocation != nil {
		ks = append(ks, "location")
	}
	if t.LegacyParking != nil {
		ks = append(ks, "parking")
	}
	if t.LegacyFoot != nil {
		ks = append(ks, "foot")
	}
	return ks
}
