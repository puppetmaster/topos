package theme

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/fsstore"
	"github.com/puppetmaster/topos/internal/store/mount"
	"github.com/puppetmaster/topos/themes"
)

// Édition d'un thème local par l'éditeur (page « Apparence ») : jamais le thème
// embarqué, jamais un fichier hors du dossier du topo.

// Modes d'un thème vis-à-vis de l'éditeur.
const (
	ModeEmbedded = "embedded" // thème embarqué « default » : la première sauvegarde crée <topo>/theme/
	ModeLocal    = "local"    // dossier de thème dans le topo : theme.yaml est modifié sur place
	ModeExternal = "external" // lecture seule (thème externe, embarqué autre que default, lien symbolique)
)

// LocalDirName : dossier créé dans le topo par la première sauvegarde.
const LocalDirName = "theme"

// Target désigne où une modification du thème est écrite.
type Target struct {
	Mode   string
	Reason string // explication de la lecture seule (ModeExternal)
	Rel    string // dossier du thème relatif au topo, séparateur « / »
	File   string // chemin absolu de theme.yaml
}

// Resolve détermine le mode du thème `name` (valeur de topo.yaml) du topo topoDir.
func Resolve(topoDir, name string) Target {
	ext := func(reason string) Target { return Target{Mode: ModeExternal, Reason: reason} }
	if name == "" || name == "default" {
		return Target{Mode: ModeEmbedded, Rel: LocalDirName, File: filepath.Join(topoDir, LocalDirName, "theme.yaml")}
	}
	if sub, err := fs.Sub(themes.FS, name); err == nil {
		if _, err := fs.Stat(sub, "theme.yaml"); err == nil {
			return ext("le thème « " + name + " » est embarqué dans topo : il n'est pas modifiable")
		}
	}
	dir := name
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(topoDir, dir)
	}
	dir = filepath.Clean(dir)
	rel, err := filepath.Rel(topoDir, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ext("le thème « " + name + " » est situé hors du dossier du topo (thème externe)")
	}
	realDir, err1 := filepath.EvalSymlinks(dir)
	realBase, err2 := filepath.EvalSymlinks(topoDir)
	if err1 != nil || err2 != nil || !safefs.Within(realBase, realDir) {
		return ext("le thème « " + name + " » est situé hors du dossier du topo (thème externe)")
	}
	root, err := os.OpenRoot(topoDir)
	if err != nil {
		return ext(err.Error())
	}
	defer func() { _ = root.Close() }() // lecture seule
	if rel != "." {
		if err := safefs.CheckNoSymlinks(root, filepath.ToSlash(rel)); err != nil {
			return ext("le dossier du thème passe par un lien symbolique : modification refusée")
		}
	}
	file := filepath.Join(dir, "theme.yaml")
	if st, err := os.Lstat(file); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		return ext("theme.yaml est un lien symbolique : modification refusée")
	}
	return Target{Mode: ModeLocal, Rel: filepath.ToSlash(rel), File: file}
}

// newDefault charge le thème embarqué par défaut.
func newDefault() (*Theme, error) {
	def, err := fs.Sub(themes.FS, "default")
	if err != nil {
		return nil, err
	}
	t := &Theme{}
	if err := yaml.Unmarshal(mustRead(def, "theme.yaml"), t); err != nil {
		return nil, i18n.Errorf("theme.yaml embarqué : %w", err)
	}
	t.layers = []fs.FS{def}
	return t, nil
}

// Defaults renvoie les valeurs du thème embarqué.
func Defaults() (*Theme, error) {
	t, err := newDefault()
	if err != nil {
		return nil, err
	}
	return t, t.validate()
}

// FromYAML : thème embarqué + surcharge b (même lecture stricte que Load).
func FromYAML(b []byte) (*Theme, error) {
	t, err := newDefault()
	if err != nil {
		return nil, err
	}
	var hd struct {
		Base string `yaml:"base"`
	}
	_ = yaml.Unmarshal(b, &hd)
	if hd.Base != "" && hd.Base != "default" {
		if !IsVariant(hd.Base) {
			return nil, i18n.Errorf("thème : base %q inconnue (%s)", hd.Base, strings.Join(VariantNames(), ", "))
		}
		if err := t.addVariant(hd.Base); err != nil {
			return nil, err
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(t); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return t, t.validate()
}

// Overridden : clés présentes dans un theme.yaml local.
type Overridden struct {
	Colors []string `json:"colors"`
	Bands  []string `json:"bands"`
	Text   []string `json:"text"`
	Fonts  []string `json:"fonts"`
	Belay  []string `json:"belay"`
	// Routes : réglages de la liste des voies écrits (layout).
	Routes []string `json:"routes"`
	// Pitches : réglages des grandes voies écrits (labels).
	Pitches []string `json:"pitches"`
	// Lines : réglages du style des tracés écrits (width, dash, halo).
	Lines []string `json:"lines"`
	// PDF : réglages de l'allure du PDF écrits.
	PDF []string `json:"pdf"`
}

// EmptyOverridden : aucune surcharge (listes vides, jamais nulles en JSON).
func EmptyOverridden() Overridden {
	return Overridden{Colors: []string{}, Bands: []string{}, Text: []string{}, Fonts: []string{}, Belay: []string{}, Routes: []string{}, Pitches: []string{}, PDF: []string{}, Lines: []string{}}
}

// ReadOverriddenAt est ReadOverridden et renvoie la date de modification (ns) du
// contenu lu (relevée avant la lecture et vérifiée après) ; 0 si le fichier est absent.
func ReadOverriddenAt(file string) (Overridden, int64, error) {
	o := EmptyOverridden()
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return o, 0, nil // dossier absent
	}
	defer func() { _ = root.Close() }() // lecture seule
	b, mtime, err := model.ReadStableIn(root, filepath.Base(file))
	if err != nil {
		return o, 0, nil
	}
	var d struct {
		Fonts  map[string]any `yaml:"fonts"`
		Text   map[string]any `yaml:"text"`
		Colors map[string]any `yaml:"colors"`
		Belay  map[string]any `yaml:"belay"`
		Routes map[string]any `yaml:"routes"`
		Pitch  map[string]any `yaml:"pitches"`
		Lines  map[string]any `yaml:"lines"`
		PDF    map[string]any `yaml:"pdf"`
	}
	if err := yaml.Unmarshal(b, &d); err != nil {
		return o, mtime, err
	}
	keys := func(m map[string]any) []string {
		out := []string{}
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	o.Fonts, o.Text, o.Belay, o.Pitches, o.PDF, o.Lines = keys(d.Fonts), keys(d.Text), keys(d.Belay), keys(d.Pitch), keys(d.PDF), keys(d.Lines)
	o.Routes = keys(d.Routes)
	if bm, ok := d.Colors["bands"].(map[string]any); ok {
		o.Bands = keys(bm)
	}
	for _, k := range keys(d.Colors) {
		if k != "bands" {
			o.Colors = append(o.Colors, k)
		}
	}
	return o, mtime, nil
}

var colorKeys = []string{"text", "muted", "background", "accent", "badge"}

func bad(format string, a ...any) error { return &model.InvalidError{Err: i18n.Errorf(format, a...)} }

// checkOverrides valide et normalise ov ; families : polices acceptées.
func checkOverrides(ov *model.ThemeOverrides, families []string) error {
	for k, v := range ov.Colors {
		if !slices.Contains(colorKeys, k) {
			return bad("couleur inconnue %q", k)
		}
		if v == nil {
			continue
		}
		n := NormalizeHex(*v)
		if !colorRe.MatchString(n) {
			return bad("couleur %s invalide %q (attendu #rrggbb)", k, *v)
		}
		ov.Colors[k] = &n
	}
	for k, v := range ov.Bands {
		if !bandRe.MatchString(k) {
			return bad("nom de bande invalide %q", k)
		}
		if v == nil {
			continue
		}
		b := model.ThemeBand{BG: NormalizeHex(v.BG), Text: NormalizeHex(v.Text)}
		if !colorRe.MatchString(b.BG) {
			return bad("couleur de fond de la bande %s invalide %q (attendu #rrggbb)", k, v.BG)
		}
		if b.Text != "" && !colorRe.MatchString(b.Text) {
			return bad("couleur de texte de la bande %s invalide %q (attendu #rrggbb ou vide : automatique)", k, v.Text)
		}
		ov.Bands[k] = &b
	}
	for k, v := range ov.Text {
		if k != "grade" && k != "name" && k != "badge" {
			return bad("taille de texte inconnue %q", k)
		}
		if v != nil && !model.ValidTextScale(*v) {
			return bad("taille « %s » : %v hors de [%v, %v]", k, *v, model.MinTextScale, model.MaxTextScale)
		}
	}
	for k, v := range ov.Belay {
		if k != "default" {
			return bad("réglage de relais inconnu %q", k)
		}
		if v != nil && !belay.Valid(*v) {
			return bad("type de relais %q inconnu (%s)", *v, strings.Join(belay.IDs(), ", "))
		}
	}
	for k, v := range ov.Routes {
		if k != "layout" {
			return bad("réglage de la liste des voies inconnu %q", k)
		}
		if v != nil && !slices.Contains(RouteLayouts, *v) {
			return bad("disposition de la liste des voies %q inconnue (%s)", *v, strings.Join(RouteLayouts, ", "))
		}
	}
	for k := range ov.Pitches {
		if k != "labels" {
			return bad("réglage de grande voie inconnu %q", k)
		}
	}
	var ls model.LineStyle
	for k, v := range ov.Lines {
		if v == nil {
			continue
		}
		num, isNum := v.(float64)
		str, isStr := v.(string)
		switch {
		case k == "width" && isNum:
			num = math.Round(num*100) / 100
			ov.Lines[k], ls.Width = num, num
		case k == "dash" && isStr:
			ls.Dash = str
		case k == "halo" && isStr:
			str = strings.ToLower(str)
			ov.Lines[k], ls.Halo = str, str
		case k == "width" || k == "dash" || k == "halo":
			return bad("lines.%s : valeur de mauvais type", k)
		default:
			return bad("réglage des tracés inconnu %q", k)
		}
	}
	if err := ls.Validate(); err != nil {
		return bad("tracés : %v", err)
	}
	if ov.Base != nil && *ov.Base != "" && *ov.Base != "default" && !IsVariant(*ov.Base) {
		return bad("thème de base %q inconnu (%s)", *ov.Base, strings.Join(VariantNames(), ", "))
	}
	if ov.Base != nil && *ov.Base == "default" {
		e := ""
		ov.Base = &e
	}
	var p PDFStyle
	if def, err := Defaults(); err == nil {
		p = def.PDF
	}
	for k, v := range ov.PDF {
		if v == nil {
			continue
		}
		num, isNum := v.(float64)
		str, isStr := v.(string)
		switch k {
		case "scale", "margin", "corners", "illustration_corners":
			if !isNum {
				return bad("pdf.%s : nombre attendu", k)
			}
			num = math.Round(num*100) / 100
			ov.PDF[k] = num
			switch k {
			case "scale":
				p.Scale = num
			case "margin":
				p.Margin = num
			case "illustration_corners":
				p.IllustrationCorners = num
			default:
				p.Corners = num
			}
		case "titles", "footer":
			if !isStr {
				return bad("pdf.%s : texte attendu", k)
			}
			if k == "titles" {
				p.Titles = str
			} else {
				p.Footer = str
			}
		case "portrait":
			// liste de pages (PDFPortraits), sans doublon, dans l'ordre de PDFPortraits
			arr, ok := v.([]any)
			if !ok {
				return bad("pdf.portrait : liste attendue")
			}
			var got []string
			for _, it := range arr {
				x, ok := it.(string)
				if !ok || !slices.Contains(PDFPortraits, x) {
					return bad("pdf.portrait : %v inconnu (%s)", it, strings.Join(PDFPortraits, "|"))
				}
				got = append(got, x)
			}
			list := []string{}
			for _, x := range PDFPortraits {
				if slices.Contains(got, x) {
					list = append(list, x)
				}
			}
			ov.PDF[k] = list
			p.Portrait = list
		default:
			return bad("réglage PDF inconnu %q", k)
		}
	}
	if err := p.Validate(); err != nil {
		return bad("%v", strings.TrimPrefix(err.Error(), "thème : "))
	}
	for k, v := range ov.Fonts {
		if k != "title" && k != "body" {
			return bad("police inconnue %q", k)
		}
		if v != nil && !slices.Contains(families, *v) {
			return bad("police « %s » indisponible : choisissez parmi %s", *v, strings.Join(families, ", "))
		}
	}
	return nil
}

// SaveResult : dates de modification (ns) après l'enregistrement.
type SaveResult struct {
	TopoMTime, ThemeMTime int64
}

const newThemeHeader = "Thème local de ce topo : seules les valeurs modifiées par rapport au thème par défaut\n" +
	"sont écrites ici (page « Apparence » de `croquis serve`)."

// Save écrit ov (voir model.ThemeOverrides) dans le thème local du topo.
// Mode embedded : crée <topo>/theme/theme.yaml puis règle `theme: theme` dans
// topo.yaml (topoMTime doit être sa date de modification). Mode local : modifie
// theme.yaml sur place (themeMTime : sa date, 0 s'il n'existe pas encore).
// expectMode est le mode vu par l'éditeur : un autre mode est un conflit.
// Le résultat fusionné est validé comme Load avant toute écriture.
func Save(topoDir, themeName, expectMode string, ov model.ThemeOverrides, topoMTime, themeMTime int64) (SaveResult, error) {
	tg := Resolve(topoDir, themeName)
	if tg.Mode != expectMode {
		return SaveResult{}, i18n.Errorf("%w : le thème a changé (mode %s au lieu de %s)", model.ErrConflict, tg.Mode, expectMode)
	}
	if tg.Mode == ModeExternal {
		return SaveResult{}, bad("thème en lecture seule : %s", tg.Reason)
	}
	// polices proposées : thème embarqué + dossier fonts/ du thème local s'il existe
	loadName := "default"
	if tg.Mode == ModeLocal {
		loadName = themeName
	}
	th, err := Load(topoDir, loadName, false)
	if err != nil {
		return SaveResult{}, err
	}
	families := th.FontFamilies()
	_ = th.Close()
	if err := checkOverrides(&ov, families); err != nil {
		return SaveResult{}, err
	}
	valid := func(b []byte) error {
		_, err := FromYAML(b)
		return err
	}
	if tg.Mode == ModeLocal {
		if _, err := os.Lstat(tg.File); errors.Is(err, fs.ErrNotExist) {
			return createLocalFile(topoDir, tg, ov, valid, themeMTime)
		}
		mt, err := model.EditYAMLFile(tg.File, themeMTime, func(root *yaml.Node) { model.ApplyThemeOverrides(root, ov) }, valid)
		if err != nil {
			return SaveResult{}, err
		}
		return SaveResult{ThemeMTime: mt}, nil
	}
	// embarqué : rien à écrire si aucune valeur
	if !ov.HasValues() {
		return SaveResult{TopoMTime: topoMTime}, nil
	}
	if _, err := os.Lstat(tg.File); err == nil {
		return SaveResult{}, bad("%s/theme.yaml existe déjà : déclarez « theme: %s » dans topo.yaml (page Topo ou à la main) pour l'utiliser", LocalDirName, LocalDirName)
	}
	data, err := newThemeBytes(ov, valid)
	if err != nil {
		return SaveResult{}, err
	}
	var themeMT int64
	mt, err := model.SetTopoTheme(topoDir, LocalDirName, topoMTime, func() (func(), error) {
		undo, tm, err := writeNewThemeFile(topoDir, tg.Rel, data)
		themeMT = tm
		return undo, err
	})
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{TopoMTime: mt, ThemeMTime: themeMT}, nil
}

func newThemeBytes(ov model.ThemeOverrides, valid func([]byte) error) ([]byte, error) {
	doc := model.NewThemeDoc(newThemeHeader)
	model.ApplyThemeOverrides(doc.Content[0], ov)
	return model.EncodeDoc(doc, valid)
}

// createLocalFile : le dossier du thème (local) existe mais sans theme.yaml.
func createLocalFile(topoDir string, tg Target, ov model.ThemeOverrides, valid func([]byte) error, themeMTime int64) (SaveResult, error) {
	if themeMTime != 0 {
		return SaveResult{}, model.ErrConflict
	}
	if !ov.HasValues() {
		return SaveResult{}, nil
	}
	data, err := newThemeBytes(ov, valid)
	if err != nil {
		return SaveResult{}, err
	}
	_, themeMT, err := writeNewThemeFile(topoDir, tg.Rel, data)
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{ThemeMTime: themeMT}, nil
}

// writeNewThemeFile crée <rel>/theme.yaml sous topoDir (par os.Root : aucun lien
// n'est suivi) ; la fonction renvoyée annule la création.
func writeNewThemeFile(topoDir, rel string, data []byte) (func(), int64, error) {
	root, err := os.OpenRoot(topoDir)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = root.Close() }() // chaque écriture est terminée
	file := rel + "/theme.yaml"
	if rel == "." {
		file = "theme.yaml"
	}
	createdDir := false
	if _, err := root.Lstat(rel); errors.Is(err, fs.ErrNotExist) {
		createdDir = true
	}
	if _, err := root.Lstat(file); err == nil {
		return nil, 0, bad("%s existe déjà", file)
	}
	if st, srel, ok := mount.Of(filepath.Join(topoDir, filepath.FromSlash(file))); ok {
		return writeNewMounted(st, srel, rel, createdDir, data)
	}
	mtime, err := writeNew(root, file, data)
	if err != nil {
		if errors.Is(err, safefs.ErrSymlink) || errors.Is(err, safefs.ErrEscape) {
			return nil, 0, bad("%v", err)
		}
		return nil, 0, err
	}
	undo := func() {
		r, err := os.OpenRoot(topoDir)
		if err != nil {
			return
		}
		defer func() { _ = r.Close() }() // annulation au mieux
		if createdDir {
			_ = safefs.RemoveAll(r, rel)
		} else {
			_ = r.Remove(file)
		}
	}
	return undo, mtime, nil
}

// writeNewMounted : création de <rel>/theme.yaml dans l'espace monté (service hébergé).
// Passer par le Store (et non par le disque) garde le fichier dans la base : une
// synchronisation du miroir ne l'efface pas. srel : chemin logique du fichier.
func writeNewMounted(st store.Store, srel, rel string, createdDir bool, data []byte) (func(), int64, error) {
	ctx := context.Background()
	if d := path.Dir(srel); d != "." {
		if err := st.Mkdir(ctx, d); err != nil {
			return nil, 0, err
		}
	}
	v, err := st.Write(ctx, srel, data, store.Absent)
	if err != nil {
		if errors.Is(err, store.ErrExists) {
			return nil, 0, bad("%s existe déjà", srel)
		}
		return nil, 0, err
	}
	undo := func() { // annulation au mieux
		if createdDir {
			_ = st.RemoveAll(ctx, path.Dir(srel))
		} else {
			_ = st.Delete(ctx, srel, store.Any)
		}
	}
	return undo, fsstore.Nano(v), nil
}

// writeNew écrit un nouveau fichier et renvoie la date posée avant le renommage.
func writeNew(root *os.Root, name string, data []byte) (int64, error) {
	w, err := safefs.Create(root, name, 0o644)
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return 0, err
	}
	return w.CommitAt(time.Now())
}

// Draft charge le thème `name` du topo et y applique les surcharges ov en
// mémoire (aperçu de la page « Apparence ») : mêmes validations et même fusion
// que Save, mais rien n'est écrit. Les fichiers (gabarits, polices) viennent du
// thème chargé. Le thème renvoyé appartient à l'appelant (Close). Un thème en
// lecture seule (externe) refuse les surcharges.
func Draft(topoDir, name string, allowExternal bool, ov model.ThemeOverrides) (*Theme, error) {
	th, err := Load(topoDir, name, allowExternal)
	if err != nil {
		return nil, err
	}
	tg := Resolve(topoDir, name)
	if !ov.HasValues() && !hasNulls(ov) {
		return th, nil
	}
	fail := func(err error) (*Theme, error) {
		_ = th.Close()
		return nil, err
	}
	if tg.Mode == ModeExternal {
		return fail(bad("thème en lecture seule : %s", tg.Reason))
	}
	if err := checkOverrides(&ov, th.FontFamilies()); err != nil {
		return fail(err)
	}
	var doc *yaml.Node
	if tg.Mode == ModeLocal {
		if root, err := os.OpenRoot(filepath.Dir(tg.File)); err == nil {
			b, rerr := root.ReadFile(filepath.Base(tg.File))
			_ = root.Close() // lecture seule
			if rerr == nil {
				var d yaml.Node
				if err := yaml.Unmarshal(b, &d); err != nil {
					return fail(err)
				}
				if d.Kind == yaml.DocumentNode && len(d.Content) == 1 && d.Content[0].Kind == yaml.MappingNode {
					doc = &d
				}
			}
		}
	}
	if doc == nil {
		doc = model.NewThemeDoc("")
	}
	model.ApplyThemeOverrides(doc.Content[0], ov)
	b, err := model.EncodeDoc(doc, func(b []byte) error { _, err := FromYAML(b); return err })
	if err != nil {
		return fail(err)
	}
	d, err := FromYAML(b)
	if err != nil {
		return fail(err)
	}
	th.Fonts, th.Colors, th.Text, th.Lines, th.Belay, th.Pitches, th.PDF, th.Base = d.Fonts, d.Colors, d.Text, d.Lines, d.Belay, d.Pitches, d.PDF, d.Base
	th.Routes = d.Routes
	return th, nil
}

func hasNulls(ov model.ThemeOverrides) bool {
	return len(ov.Colors)+len(ov.Bands)+len(ov.Text)+len(ov.Fonts)+len(ov.Belay)+len(ov.Routes)+len(ov.Pitches)+len(ov.PDF)+len(ov.Lines) > 0 || ov.Base != nil
}
