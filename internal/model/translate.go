package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store/mount"

	"gopkg.in/yaml.v3"
)

// Topos multilingues. Un topo s'écrit dans sa langue principale (`lang`) ; `langs` liste les autres langues dans
// lesquelles il est publié. Les traductions sont rangées à côté des données, jamais mêlées à elles :
//
//   - textes courts (noms, descriptions, légendes…) : i18n/<langue>.yaml dans le dossier du topo (textes de
//     topo.yaml) et dans celui de chaque site (site.yaml, ses secteurs et leurs voies). La clé d'une traduction est
//     le texte d'origine : elle survit aux renumérotations et aux déplacements, et un texte répété se traduit une
//     fois ;
//   - textes longs (introduction, pages libres) : un fichier frère traduit en entier (intro.en.md à côté de
//     intro.md), dont la première ligne garde l'empreinte de l'original traduit (SourceLine).
//
// Un texte sans traduction retombe sur la langue principale (Topo.Text, Site.Text). Les noms (topo, sites,
// secteurs, voies, longueurs) ne sont traduits que s'ils ont une entrée : ce sont des noms propres, que
// TextsToTranslate ne compte pas.

// TranslationsDir : dossier des fichiers de traduction, dans celui d'un topo ou d'un site.
const TranslationsDir = "i18n"

// FormatLangs : premier format qui connaît `langs:` (topo.yaml). Les fichiers de traduction eux-mêmes ne
// demandent aucun format : une version plus ancienne les ignore.
const FormatLangs = 5

// MaxTranslationBytes : taille maximale d'un fichier i18n/<langue>.yaml.
const MaxTranslationBytes = 4 << 20

// langCodeRe : forme d'un code de langue (fr, en, de…), qui nomme les fichiers de traduction.
var langCodeRe = regexp.MustCompile(`^[a-z]{2,3}$`)

// ValidLangCode : s a la forme d'un code de langue (fr, en, de…).
func ValidLangCode(s string) bool { return langCodeRe.MatchString(s) }

// Translation : la traduction d'un texte. Review : le texte d'origine a changé depuis (traduction à revoir) ;
// From : le texte d'origine traduit, avant ce changement (un retour à ce texte efface la marque).
type Translation struct {
	Text   string `yaml:"text"`
	Review bool   `yaml:"review,omitempty"`
	From   string `yaml:"from,omitempty"`
}

// UnmarshalYAML lit une traduction écrite seule ("texte") ou avec sa marque ({text: …, review: true}).
func (tr *Translation) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*tr = Translation{Text: n.Value}
		return nil
	}
	type plain Translation
	var p plain
	if err := n.Decode(&p); err != nil {
		return err
	}
	*tr = Translation(p)
	return nil
}

// translationsFile : contenu de i18n/<langue>.yaml.
type translationsFile struct {
	Lang  string                 `yaml:"lang"`
	Texts map[string]Translation `yaml:"texts"`
}

// Translations : les traductions d'un dossier (topo ou site) dans une langue.
type Translations struct {
	Lang  string
	Texts map[string]Translation
	Path  string // fichier lu
	MTime int64
}

// TranslatedFile : un fichier Markdown traduit en entier (intro.en.md). Source : empreinte de l'original traduit,
// lue sur sa première ligne (vide si elle manque) ; Text : le texte, sans cette ligne.
type TranslatedFile struct {
	Abs    string
	Text   string
	Source string
	MTime  int64
}

// Stale : l'original a changé depuis la traduction (ou son empreinte manque).
func (f TranslatedFile) Stale(original string) bool { return f.Source != SourceHash(original) }

// SourceHash : empreinte d'un texte d'origine (sha256, espaces de début et de fin ignorés).
func SourceHash(original string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(original)))
	return "sha256:" + hex.EncodeToString(h[:])
}

// SourceLine : première ligne d'un fichier traduit, qui garde l'empreinte de l'original traduit.
func SourceLine(original string) string { return "<!-- source: " + SourceHash(original) + " -->\n" }

var sourceLineRe = regexp.MustCompile(`^<!-- source: (sha256:[0-9a-f]{64}) -->\r?\n?`)

// splitSource sépare la ligne d'empreinte du texte d'un fichier traduit.
func splitSource(b string) (text, source string) {
	if m := sourceLineRe.FindStringSubmatch(b); m != nil {
		return b[len(m[0]):], m[1]
	}
	return b, ""
}

// TranslatedPath : chemin du fichier frère traduit d'un fichier Markdown (intro.md -> intro.en.md).
func TranslatedPath(file, lang string) string {
	ext := filepath.Ext(file)
	return strings.TrimSuffix(file, ext) + "." + lang + ext
}

// readTranslations lit les fichiers i18n/*.yaml de dir (un par langue ; dossier absent : aucune traduction).
// where : nom du dossier dans les messages.
func readTranslations(root, dir, where string) (map[string]*Translations, error) {
	sub := filepath.Join(dir, TranslationsDir)
	entries, err := os.ReadDir(sub)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s : %w", path.Join(where, TranslationsDir), err)
	}
	out := map[string]*Translations{}
	for _, e := range entries {
		name := e.Name()
		lang := strings.TrimSuffix(name, ".yaml")
		if e.IsDir() || !strings.HasSuffix(name, ".yaml") || !langCodeRe.MatchString(lang) {
			continue
		}
		rel := path.Join(where, TranslationsDir, name)
		abs, err := safefs.Resolve(root, sub, name)
		if err != nil {
			return nil, fmt.Errorf("%s : %w", rel, err)
		}
		tr, err := readTranslationsFile(abs, rel, lang)
		if err != nil {
			return nil, err
		}
		out[lang] = tr
	}
	return out, nil
}

func readTranslationsFile(abs, rel, lang string) (*Translations, error) {
	b, mt, err := ReadFileStable(abs)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", rel, err)
	}
	if len(b) > MaxTranslationBytes {
		return nil, i18n.Errorf("%s : fichier trop gros (%d Mo au plus)", rel, MaxTranslationBytes>>20)
	}
	var f translationsFile
	if err := strictUnmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s : %w", rel, err)
	}
	if f.Lang != "" && f.Lang != lang {
		return nil, i18n.Errorf("%s : lang %q ne correspond pas au nom du fichier (%s)", rel, f.Lang, lang)
	}
	texts := make(map[string]Translation, len(f.Texts))
	for k, v := range f.Texts {
		texts[TranslationKey(k)] = v
	}
	return &Translations{Lang: lang, Texts: texts, Path: abs, MTime: mt}, nil
}

// readTranslatedFile lit le fichier frère traduit de abs dans lang (absent : ok = false).
func readTranslatedFile(root, abs, lang, where string) (f TranslatedFile, ok bool, err error) {
	p := TranslatedPath(abs, lang)
	if p, err = safefs.Resolve(root, filepath.Dir(abs), filepath.Base(p)); err != nil {
		return f, false, fmt.Errorf("%s : %w", where, err)
	}
	b, mt, err := ReadFileStable(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, false, nil
	case err != nil:
		return f, false, fmt.Errorf("%s : %w", where, err)
	case len(b) > MaxPageBytes || !utf8.Valid(b):
		return f, false, i18n.Errorf("%s : texte invalide ou trop long (%d Ko au plus)", where, MaxPageBytes>>10)
	}
	text, src := splitSource(string(b))
	return TranslatedFile{Abs: p, Text: text, Source: src, MTime: mt}, true, nil
}

// TranslationLangs : les langues dont le topo a des traductions à lire : `langs`, plus celles des fichiers
// i18n/ du topo et de ses sites.
func (t *Topo) TranslationLangs() []string {
	seen := map[string]bool{t.Lang: true}
	var out, extra []string
	for _, l := range t.Langs {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	add := func(trs map[string]*Translations) {
		for l := range trs {
			if !seen[l] {
				seen[l] = true
				extra = append(extra, l)
			}
		}
	}
	add(t.Tr)
	for _, st := range t.Sites {
		add(st.Tr)
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// loadTranslations lit les traductions du topo et de ses sites, puis les fichiers Markdown traduits
// (introduction, pages) dans chaque langue de TranslationLangs.
func (t *Topo) loadTranslations() error {
	var err error
	if t.Tr, err = readTranslations(t.Dir, t.Dir, "."); err != nil {
		return err
	}
	for _, st := range t.Sites {
		if st.Dir == t.Dir { // site implicite d'un topo hérité : les traductions du topo
			st.Tr = t.Tr
			continue
		}
		if st.Tr, err = readTranslations(st.Root, st.Dir, t.siteDirWhere(st)); err != nil {
			return err
		}
	}
	for _, lang := range t.TranslationLangs() {
		if t.IntroAbs != "" {
			f, ok, err := readTranslatedFile(t.Dir, t.IntroAbs, lang, TranslatedPath(t.IntroFile, lang))
			if err != nil {
				return err
			}
			if ok {
				if t.IntroTr == nil {
					t.IntroTr = map[string]TranslatedFile{}
				}
				t.IntroTr[lang] = f
			}
		}
		for _, st := range t.Sites {
			for i := range st.Pages {
				p := &st.Pages[i]
				if p.Abs == "" {
					continue
				}
				f, ok, err := readTranslatedFile(st.Root, p.Abs, lang, TranslatedPath(p.File, lang))
				if err != nil {
					return err
				}
				if ok {
					if p.Tr == nil {
						p.Tr = map[string]TranslatedFile{}
					}
					p.Tr[lang] = f
				}
			}
		}
	}
	return nil
}

// TranslationKey : la clé d'un texte d'origine dans i18n/<langue>.yaml : le texte, sans les espaces ni les sauts de
// ligne de début et de fin (une description se termine souvent par un saut de ligne, qui n'en fait pas un autre
// texte).
func TranslationKey(s string) string { return strings.TrimSpace(s) }

// translate : s dans lang d'après trs (s lui-même sans traduction).
func translate(trs map[string]*Translations, lang, s string) string {
	if s == "" {
		return s
	}
	if tr := trs[lang]; tr != nil {
		if v, ok := tr.Texts[TranslationKey(s)]; ok && v.Text != "" {
			return v.Text
		}
	}
	return s
}

// Text : un texte de topo.yaml (titre, sous-titre, rôle d'un crédit…) dans lang ; sans traduction, le texte
// d'origine.
func (t *Topo) Text(lang, s string) string {
	if lang == t.Lang {
		return s
	}
	return translate(t.Tr, lang, s)
}

// Text : un texte du site (site.yaml, ses secteurs, leurs voies) dans lang ; sans traduction, le texte d'origine.
// lang est comparée à la langue principale du topo par l'appelant : Site ne la connaît pas.
func (st *Site) Text(lang, s string) string { return translate(st.Tr, lang, s) }

// IntroIn : l'introduction dans lang (sans traduction : l'originale).
func (t *Topo) IntroIn(lang string) string {
	if f, ok := t.IntroTr[lang]; ok && lang != t.Lang {
		return f.Text
	}
	return t.Intro
}

// TextIn : le texte de la page dans lang (sans traduction : l'original).
func (p *SitePage) TextIn(lang string) string {
	if f, ok := p.Tr[lang]; ok {
		return f.Text
	}
	return p.Text
}

// TextToTranslate : un texte d'origine que les traductions doivent couvrir. Where : où il se trouve (fichier,
// pour les messages) ; Sector : le secteur où il paraît d'abord (vide hors des secteurs) ; Name : c'est un nom
// propre (traduit seulement s'il a une entrée).
type TextToTranslate struct {
	Text   string
	Where  string
	Sector string
	Name   bool
}

// TopoTexts : les textes de topo.yaml à traduire, dans l'ordre du fichier (sans doublon).
func (t *Topo) TopoTexts() []TextToTranslate {
	var c textCollector
	c.add("topo.yaml", t.Title, true)
	c.add("topo.yaml", t.Subtitle, false)
	for _, a := range t.Authors {
		c.add("topo.yaml", a.Role, false)
	}
	c.cover("topo.yaml", t.CoverDesign)
	if !t.siteIsTopo() {
		c.panorama("topo.yaml", t.Panorama)
	}
	return c.out
}

// siteIsTopo : topo hérité, dont l'unique site implicite partage le dossier et les traductions du topo.
func (t *Topo) siteIsTopo() bool { return len(t.Sites) == 1 && t.Sites[0].Dir == t.Dir }

// SiteTexts : les textes d'un site à traduire (site.yaml, titres des pages, secteurs, voies), dans l'ordre, sans
// doublon. where préfixe les noms de fichiers dans les messages.
func (st *Site) SiteTexts(where string) []TextToTranslate {
	var c textCollector
	sf := path.Join(where, SiteFile)
	c.add(sf, st.Name, true)
	c.add(sf, st.Warning, false)
	c.add(sf, st.Description, false)
	c.add(sf, st.Approach, false)
	for _, p := range st.Pages {
		c.add(sf, p.Title, false)
	}
	c.cover(sf, st.CoverDesign)
	c.panorama(sf, st.Panorama)
	for _, s := range st.Sectors {
		f := path.Join(where, s.relPath(st))
		c.sector = s.Slug
		c.add(f, s.Name, true)
		c.add(f, s.Warning, false)
		c.add(f, s.Description, false)
		c.add(f, s.Approach, false)
		for i := range s.Photos {
			c.add(f, s.Photos[i].Caption, false)
			c.annotations(f, s.Photos[i].Annotations)
			for _, it := range s.Photos[i].Schema {
				c.add(f, it.Text, false)
			}
		}
		for i := range s.Illustrations {
			c.add(f, s.Illustrations[i].Caption, false)
		}
		for _, r := range s.Routes {
			c.add(f, r.Name, true)
			c.add(f, r.Warning, false)
			c.add(f, r.Description, false)
			for _, p := range r.Pitches {
				c.add(f, p.Name, true)
				c.add(f, p.Description, false)
			}
			if ch := r.Choice; ch != nil {
				c.add(f, ch.Why, false)
				c.add(f, ch.Crux, false)
				c.add(f, ch.Tips, false)
			}
		}
	}
	return c.out
}

// relPath : chemin du fichier du secteur, relatif au dossier de son site.
func (s *Sector) relPath(st *Site) string {
	if rel, err := filepath.Rel(st.Dir, s.Path); err == nil && s.Path != "" {
		return filepath.ToSlash(rel)
	}
	return path.Join(SectorsDir, s.Slug+".yaml")
}

type textCollector struct {
	out    []TextToTranslate
	seen   map[string]int
	sector string // secteur en cours
}

func (c *textCollector) add(where, s string, name bool) {
	if strings.TrimSpace(s) == "" {
		return
	}
	if c.seen == nil {
		c.seen = map[string]int{}
	}
	if i, ok := c.seen[s]; ok {
		c.out[i].Name = c.out[i].Name && name // un texte à la fois nom et description se traduit
		return
	}
	c.seen[s] = len(c.out)
	c.out = append(c.out, TextToTranslate{Text: s, Where: where, Sector: c.sector, Name: name})
}

func (c *textCollector) cover(where string, d *CoverDesign) {
	if d == nil {
		return
	}
	for _, tx := range d.Texts {
		c.add(where, tx.Text, false)
	}
}

func (c *textCollector) panorama(where string, p *Panorama) {
	if p == nil {
		return
	}
	c.add(where, p.Caption, false)
	c.annotations(where, p.Annotations)
}

func (c *textCollector) annotations(where string, as []Annotation) {
	for _, a := range as {
		c.add(where, a.Text, false)
	}
}

// ---- écriture ----

// SetTranslation écrit la traduction de src dans i18n/<lang>.yaml du dossier dir (topo ou site), créé au besoin ;
// une traduction vide retire l'entrée. Le reste du fichier (commentaires, ordre) est gardé. Renvoie la date du
// fichier écrit.
func SetTranslation(dir, lang, src string, tr Translation) (int64, error) {
	if !langCodeRe.MatchString(lang) {
		return 0, invalidf("langue %q invalide", lang)
	}
	if src = TranslationKey(src); src == "" {
		return 0, invalidf("texte d'origine vide")
	}
	return editTranslations(dir, lang, func(texts *yaml.Node) bool {
		if tr.Text == "" {
			before := len(texts.Content)
			mapDel(texts, src)
			return len(texts.Content) != before
		}
		mapSet(texts, src, translationNode(tr), nil)
		return true
	})
}

// MoveTranslations reporte, dans chaque fichier i18n/*.yaml de dir, la traduction de old sous la clé new et la
// marque à revoir : le texte d'origine a changé. Revenir au texte traduit (annuler) efface la marque. Une traduction
// qui existe déjà pour new est gardée ; keep garde aussi celle de old (texte encore employé ailleurs).
func MoveTranslations(dir, old, new string, keep bool) error {
	old, new = TranslationKey(old), TranslationKey(new)
	if old == new || old == "" || new == "" {
		return nil
	}
	trs, err := readTranslations(dir, dir, ".")
	if err != nil {
		return err
	}
	langs := make([]string, 0, len(trs))
	for l := range trs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, lang := range langs {
		_, err := editTranslations(dir, lang, func(texts *yaml.Node) bool {
			i, v := mapGet(texts, old)
			if i < 0 {
				return false
			}
			if j, _ := mapGet(texts, new); j >= 0 {
				if keep {
					return false
				}
				mapDel(texts, old)
				return true
			}
			var tr Translation
			if v.Decode(&tr) != nil || tr.Text == "" {
				return false
			}
			switch {
			case tr.Review && tr.From == new: // retour au texte traduit : la traduction est de nouveau à jour
				tr.Review, tr.From = false, ""
			case tr.Review && tr.From != "": // l'original traduit reste le même
			default:
				tr.Review, tr.From = true, old
			}
			n := translationNode(tr)
			n.HeadComment, n.LineComment, n.FootComment = v.HeadComment, v.LineComment, v.FootComment
			if keep {
				mapSet(texts, new, n, nil)
				return true
			}
			texts.Content[i].Value = new
			texts.Content[i+1] = n
			return true
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func translationNode(tr Translation) *yaml.Node {
	txt := scalarNode(tr.Text, "!!str")
	if tabBlockStart(tr.Text) {
		txt.Style = yaml.DoubleQuotedStyle
	}
	if !tr.Review {
		return txt
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		scalarNode("text", "!!str"), txt,
		scalarNode("review", "!!str"), scalarNode("true", "!!bool"),
	}}
	if tr.From != "" {
		n.Content = append(n.Content, scalarNode("from", "!!str"), scalarNode(tr.From, "!!str"))
	}
	return n
}

// editTranslations applique edit à la table texts: de i18n/<lang>.yaml (créé s'il manque) et écrit le fichier si
// edit a changé quelque chose (renvoie alors sa nouvelle date, 0 sinon).
func editTranslations(dir, lang string, edit func(texts *yaml.Node) bool) (int64, error) {
	p := filepath.Join(dir, TranslationsDir, lang+".yaml")
	doc, mt, err := readDoc(p, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Content: []*yaml.Node{
			scalarNode("lang", "!!str"), scalarNode(lang, "!!str"),
		}}}}
	case err != nil:
		return 0, err
	}
	root := doc.Content[0]
	_, texts := mapGet(root, "texts")
	if texts == nil || texts.Kind != yaml.MappingNode {
		texts = &yaml.Node{Kind: yaml.MappingNode}
		mapSet(root, "texts", texts, []string{"lang", "texts"})
	}
	if !edit(texts) {
		return 0, nil
	}
	b, err := encodeDoc(doc, func(b []byte) error {
		var f translationsFile
		if len(b) > MaxTranslationBytes {
			return i18n.Errorf("fichier trop gros (%d Mo au plus)", MaxTranslationBytes>>20)
		}
		return strictUnmarshal(b, &f)
	})
	if err != nil {
		return 0, err
	}
	if mt == 0 {
		if err := mkdirIn(dir, TranslationsDir); err != nil {
			return 0, err
		}
	}
	return writeBytes(p, b, mt)
}

// WriteTranslatedFile écrit le fichier frère traduit de abs (fichier Markdown d'origine) dans lang, précédé de
// l'empreinte de l'original (SourceLine) : la traduction est alors à jour. Renvoie la date du fichier écrit.
func WriteTranslatedFile(abs, lang, original, text string) (int64, error) {
	return writeTranslatedFile(abs, lang, SourceHash(original), text)
}

// writeTranslatedFile : le fichier traduit, avec l'empreinte source du texte d'origine traduit (celle du texte
// actuel : à jour ; une autre : à revoir).
func writeTranslatedFile(abs, lang, source, text string) (int64, error) {
	if !langCodeRe.MatchString(lang) {
		return 0, invalidf("langue %q invalide", lang)
	}
	if len(text) > MaxPageBytes || !utf8.ValidString(text) {
		return 0, invalidf("texte invalide ou trop long (%d Ko au plus)", MaxPageBytes>>10)
	}
	return writeBytes(TranslatedPath(abs, lang), []byte("<!-- source: "+source+" -->\n"+text), 0)
}

// RemoveTranslatedFile retire le fichier frère traduit de abs dans lang (absent : rien à faire).
func RemoveTranslatedFile(abs, lang string) error {
	if !langCodeRe.MatchString(lang) {
		return invalidf("langue %q invalide", lang)
	}
	if err := mount.RemoveFile(TranslatedPath(abs, lang)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// mkdirIn crée dir/sub (et ses parents), confiné à dir.
func mkdirIn(dir, sub string) error {
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	return mount.MkdirAll(root, sub, 0o755)
}

// siteDirWhere : le dossier d'un site dans les messages, comme SiteWhere (« . » s'il est seul dans un topo
// autonome).
func (t *Topo) siteDirWhere(st *Site) string {
	if len(t.Sites) > 1 || t.InLibrary() {
		return st.Slug
	}
	return "."
}

// ---- vérification (croquis check) ----

// maxQuoted : nombre de textes cités dans un message (les autres sont comptés).
const maxQuoted = 3

// checkLangs : la clé langs de topo.yaml (langues connues, format) et le taux de traduction de chaque langue.
func (t *Topo) checkLangs(c *checker) {
	seen := map[string]bool{}
	for _, l := range t.Langs {
		switch {
		case l == t.Lang:
			c.warnf("topo.yaml", "langs : %s est déjà la langue principale (lang)", l)
		case seen[l]:
			c.warnf("topo.yaml", "langs : %s en double", l)
		case !inList(Langs, l):
			c.warnf("topo.yaml", "langs : langue %q sans traduction des textes générés (%s) : elle ne sera pas publiée", l, strings.Join(Langs, "|"))
		}
		seen[l] = true
	}
	if len(t.Langs) > 0 && max(t.Format, 1) < FormatLangs {
		c.warnf("topo.yaml", "langs demande « format: %d » (ajoutez la ligne en tête du fichier ; l'éditeur l'écrit tout seul)", FormatLangs)
	}
	if len(t.Langs) == 0 {
		return
	}
	for _, l := range t.Langs {
		if l == t.Lang || !inList(Langs, l) {
			continue
		}
		s := t.TranslationStats(l)
		is := newIssue(true, "", "topo.yaml", "%s : %d texte(s) traduit(s) sur %d (%d %%), %d à revoir", l, s.Translated(), s.Total, s.Percent(), s.Review)
		is.Info = true
		c.emit(is)
	}
}

// TranslationStats : l'avancement des traductions d'un topo dans une langue. Une seule règle pour croquis check,
// l'onglet Traductions de l'éditeur et l'export .po.
//   - un texte à traduire compte pour un ; un nom propre (site, secteur, voie) sans traduction reste tel quel et ne
//     compte pas ; un nom traduit compte comme un texte ;
//   - chaque fichier Markdown (introduction, pages) compte pour un ;
//   - Done : traduits et à jour ; Review : traduits mais à revoir (le texte d'origine a changé) ; la part restante
//     est à traduire.
type TranslationStats struct {
	Total  int `json:"total"`
	Done   int `json:"done"`
	Review int `json:"review"`
}

// Translated : les textes traduits, à jour ou non.
func (s TranslationStats) Translated() int { return s.Done + s.Review }

// Percent : la part traduite (à jour ou à revoir), 100 si rien n'est à traduire.
func (s TranslationStats) Percent() int {
	if s.Total == 0 {
		return 100
	}
	return s.Translated() * 100 / s.Total
}

// TranslationStats compte les textes et fichiers de t traduits dans lang.
func (t *Topo) TranslationStats(lang string) TranslationStats {
	texts := t.TopoTexts()
	for _, st := range t.Sites {
		texts = append(texts, st.SiteTexts(t.siteDirWhere(st))...)
	}
	var s TranslationStats
	for _, tx := range texts {
		tr, ok := t.textTranslation(tx, lang)
		if tx.Name && !ok {
			continue // un nom sans entrée reste tel quel
		}
		s.Total++
		switch {
		case ok && tr.Review:
			s.Review++
		case ok:
			s.Done++
		}
	}
	for _, f := range t.markdownFiles() {
		s.Total++
		if tf, ok := f.tr[lang]; ok {
			if tf.Stale(f.text) {
				s.Review++
			} else {
				s.Done++
			}
		}
	}
	return s
}

// textTranslation : la traduction d'un texte relevé par TopoTexts ou SiteTexts (topo.yaml : traductions du topo ;
// sinon celles de son site).
func (t *Topo) textTranslation(tx TextToTranslate, lang string) (Translation, bool) {
	trs := t.Tr
	for _, st := range t.Sites {
		if tx.Where != "topo.yaml" && strings.HasPrefix(tx.Where, siteWherePrefix(t, st)) {
			trs = st.Tr
			break
		}
	}
	if tr := trs[lang]; tr != nil {
		v, ok := tr.Texts[TranslationKey(tx.Text)]
		return v, ok && v.Text != ""
	}
	return Translation{}, false
}

func siteWherePrefix(t *Topo, st *Site) string {
	if w := t.siteDirWhere(st); w != "." {
		return w + "/"
	}
	return ""
}

// mdFile : un fichier Markdown traduisible (introduction ou page) et ses traductions.
type mdFile struct {
	where, text string
	tr          map[string]TranslatedFile
}

func (t *Topo) markdownFiles() []mdFile {
	var out []mdFile
	if t.IntroAbs != "" {
		out = append(out, mdFile{t.IntroFile, t.Intro, t.IntroTr})
	}
	for _, st := range t.Sites {
		for _, p := range st.Pages {
			if p.Abs != "" {
				out = append(out, mdFile{t.SiteWhere(st, p.File), p.Text, p.Tr})
			}
		}
	}
	return out
}

// checkTranslations : traductions à revoir et entrées orphelines (texte d'origine disparu) des fichiers
// i18n/*.yaml du topo, fichiers Markdown traduits dont l'original a changé.
func (t *Topo) checkTranslations(c *checker) {
	texts := t.TopoTexts()
	if t.siteIsTopo() {
		texts = append(texts, t.Sites[0].SiteTexts(".")...)
	}
	checkTranslationFiles(c, ".", t.Tr, texts)
	if t.IntroAbs != "" {
		checkTranslatedFiles(c, t.IntroFile, t.Intro, t.IntroTr)
	}
}

// checkSiteTranslations : checkTranslations pour un site (ses fichiers i18n/*.yaml et ses pages).
func (t *Topo) checkSiteTranslations(c *checker, st *Site) {
	w := t.siteDirWhere(st)
	if !t.siteIsTopo() {
		checkTranslationFiles(c, w, st.Tr, st.SiteTexts(w))
	}
	for _, p := range st.Pages {
		if p.Abs != "" {
			checkTranslatedFiles(c, t.SiteWhere(st, p.File), p.Text, p.Tr)
		}
	}
}

func checkTranslationFiles(c *checker, dir string, trs map[string]*Translations, texts []TextToTranslate) {
	known := make(map[string]bool, len(texts))
	for _, tx := range texts {
		known[TranslationKey(tx.Text)] = true
	}
	langs := make([]string, 0, len(trs))
	for l := range trs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		where := path.Join(dir, TranslationsDir, l+".yaml")
		var orphans, review []string
		for src, tr := range trs[l].Texts {
			switch {
			case !known[src]:
				orphans = append(orphans, src)
			case tr.Review:
				review = append(review, src)
			}
		}
		if len(review) > 0 {
			c.warnf(where, "%d traduction(s) à revoir (texte d'origine changé) : %s", len(review), quoteSome(review))
		}
		if len(orphans) > 0 {
			c.warnf(where, "%d traduction(s) dont le texte d'origine n'existe plus : %s", len(orphans), quoteSome(orphans))
		}
	}
}

func checkTranslatedFiles(c *checker, file, original string, trs map[string]TranslatedFile) {
	langs := make([]string, 0, len(trs))
	for l := range trs {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		if trs[l].Stale(original) {
			c.warnf(TranslatedPath(file, l), "traduction à revoir : %s a changé depuis", file)
		}
	}
}

// quoteSome : les premiers textes de list (triés), entre guillemets droits (le message est traduit après coup :
// pas de guillemets d'une langue), raccourcis ; « … » s'il y en a d'autres.
func quoteSome(list []string) string {
	sort.Strings(list)
	var q []string
	for i, s := range list {
		if i == maxQuoted {
			q = append(q, "…")
			break
		}
		if r := []rune(s); len(r) > 40 {
			s = string(r[:39]) + "…"
		}
		q = append(q, `"`+s+`"`)
	}
	return strings.Join(q, ", ")
}
