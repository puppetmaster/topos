package model

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/i18n"
)

// Catalogues gettext (.po) : les textes d'un topo à traduire dans une langue, pour un traducteur et ses outils
// (Poedit, Weblate, Lokalize…). L'export réunit les textes courts (msgctxt « topo » ou « site/<site> », le dossier
// où la traduction est rangée), l'introduction (« file/intro ») et les pages (« file/page/<site>/<page> ») ; une
// traduction à revoir est « fuzzy », avec le texte qui avait été traduit en « #| msgid ». L'import écrit ce qui a
// changé, aux mêmes endroits que l'éditeur.

// poEntry : une entrée d'un catalogue.
type poEntry struct {
	comments []string // lignes « #. » (pour le traducteur)
	refs     []string // lignes « #: »
	fuzzy    bool
	prev     string // « #| msgid » : texte d'origine traduit, quand la traduction est à revoir
	ctx      string
	id, str  string
}

// poTarget : où ranger les traductions d'un msgctxt.
type poTarget struct {
	dir     string                   // textes courts : dossier du i18n/<lang>.yaml
	trs     map[string]*Translations // leurs traductions actuelles
	texts   map[string]bool          // textes d'origine connus (clés)
	file    string                   // textes longs : fichier d'origine (chemin absolu)
	orig    string                   // et son texte
	current *TranslatedFile          // sa traduction actuelle (nil : aucune)
}

// poCatalog : les entrées d'un topo dans lang, et les cibles de chaque msgctxt.
func (t *Topo) poCatalog(lang, ui string) ([]poEntry, map[string]*poTarget) {
	var es []poEntry
	targets := map[string]*poTarget{}
	short := func(ctx, dir string, trs map[string]*Translations, texts []TextToTranslate, label func(TextToTranslate) string) {
		tg := &poTarget{dir: dir, trs: trs, texts: map[string]bool{}}
		targets[ctx] = tg
		for _, tx := range texts {
			key := TranslationKey(tx.Text)
			tg.texts[key] = true
			e := poEntry{ctx: ctx, id: key, refs: []string{tx.Where}}
			if l := label(tx); l != "" {
				e.comments = append(e.comments, l)
			}
			if tx.Name {
				e.comments = append(e.comments, i18n.T(ui, "Nom propre : sans traduction, il reste tel quel."))
			}
			if tr := trs[lang]; tr != nil {
				if v, ok := tr.Texts[key]; ok {
					e.str, e.fuzzy = v.Text, v.Review
					if v.Review {
						e.prev = v.From
					}
				}
			}
			es = append(es, e)
		}
	}
	short("topo", t.Dir, t.Tr, t.TopoTexts(), func(TextToTranslate) string { return "" })
	long := func(ctx, ref, comment, abs, orig string, cur map[string]TranslatedFile) {
		tg := &poTarget{file: abs, orig: orig}
		if f, ok := cur[lang]; ok {
			tg.current = &f
		}
		targets[ctx] = tg
		e := poEntry{ctx: ctx, id: strings.TrimSpace(orig), refs: []string{ref}, comments: []string{comment}}
		if tg.current != nil {
			e.str, e.fuzzy = strings.TrimSpace(tg.current.Text), tg.current.Stale(orig)
		}
		es = append(es, e)
	}
	if t.IntroAbs != "" {
		long("file/intro", t.IntroFile, i18n.T(ui, "Introduction (Markdown)"), t.IntroAbs, t.Intro, t.IntroTr)
	}
	for _, st := range t.Sites {
		sectors := map[string]string{}
		for _, sec := range st.Sectors {
			sectors[sec.Slug] = sec.Name
		}
		rel := st.Slug
		if r, err := filepath.Rel(t.Dir, st.Dir); err == nil {
			rel = filepath.ToSlash(r)
		}
		short("site/"+st.Slug, st.Dir, st.Tr, st.SiteTexts(rel), func(tx TextToTranslate) string {
			if n := sectors[tx.Sector]; n != "" {
				return i18n.T(ui, "Secteur %s", n)
			}
			return i18n.T(ui, "Site %s", st.Name)
		})
		for _, p := range st.Pages {
			if p.Abs != "" {
				long("file/page/"+st.Slug+"/"+p.Slug, path.Join(rel, p.File), i18n.T(ui, "Page « %s » (Markdown)", p.Title), p.Abs, p.Text, p.Tr)
			}
		}
	}
	return es, targets
}

// ExportPO écrit le catalogue gettext du topo dans lang ; ui : langue des commentaires pour le traducteur.
func (t *Topo) ExportPO(w io.Writer, lang, ui string) error {
	if err := t.poLang(lang); err != nil {
		return err
	}
	es, _ := t.poCatalog(lang, ui)
	b := &strings.Builder{}
	fmt.Fprintf(b, "# %s\n", i18n.T(ui, "%s : textes à traduire (langue : %s), exportés par croquis.", t.Title, lang))
	fmt.Fprintf(b, "# %s\n", i18n.T(ui, "Les traductions marquées « fuzzy » sont à revoir : le texte d'origine a changé."))
	st := t.TranslationStats(lang)
	fmt.Fprintf(b, "# %s\n", i18n.T(ui, "Avancement : %d texte(s) traduit(s) sur %d (%d %%), %d à revoir.", st.Translated(), st.Total, st.Percent(), st.Review))
	b.WriteString("msgid \"\"\nmsgstr \"\"\n")
	for _, h := range []string{"Project-Id-Version: " + t.Title, "PO-Revision-Date: " + time.Now().Format("2006-01-02 15:04-0700"),
		"Last-Translator: ", "Language-Team: ", "Language: " + lang, "MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: 8bit", "X-Generator: croquis"} {
		fmt.Fprintf(b, "%s\n", poQuote(h+"\n"))
	}
	for _, e := range es {
		b.WriteString("\n")
		for _, c := range e.comments {
			fmt.Fprintf(b, "#. %s\n", c)
		}
		for _, r := range e.refs {
			fmt.Fprintf(b, "#: %s\n", strings.ReplaceAll(r, " ", "\u00a0"))
		}
		if e.fuzzy {
			b.WriteString("#, fuzzy\n")
		}
		if e.prev != "" {
			for i, l := range strings.Split(poQuote(e.prev), "\n") {
				if i == 0 {
					fmt.Fprintf(b, "#| msgid %s\n", l)
				} else {
					fmt.Fprintf(b, "#| %s\n", l)
				}
			}
		}
		fmt.Fprintf(b, "msgctxt %s\nmsgid %s\nmsgstr %s\n", poQuote(e.ctx), poQuote(e.id), poQuote(e.str))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// poLang refuse une langue qui n'est pas publiée en plus de la langue principale.
func (t *Topo) poLang(lang string) error {
	for _, l := range t.PublishedLangs()[1:] {
		if l == lang {
			return nil
		}
	}
	return invalidf("langue %q : pas publiée par ce topo (langs de topo.yaml)", lang)
}

// POImport : le bilan d'un import.
type POImport struct {
	Written   int      // traductions écrites (nouvelles ou changées)
	Unchanged int      // déjà les mêmes
	Empty     int      // sans traduction dans le catalogue : rien n'est retiré
	Obsolete  []string // textes d'origine qui n'existent plus (changés depuis l'export) : ignorés
}

// ImportPO lit un catalogue gettext et écrit ses traductions dans lang (vide : la langue de l'en-tête).
// Une traduction « fuzzy » est écrite à revoir.
func (t *Topo) ImportPO(r io.Reader, lang string) (string, POImport, error) {
	var res POImport
	es, header, err := parsePO(r)
	if err != nil {
		return "", res, err
	}
	if hl := poHeader(header, "Language"); lang == "" {
		lang = hl
	} else if hl != "" && hl != lang {
		return "", res, invalidf("le catalogue est en %q, pas en %q", hl, lang)
	}
	if lang == "" {
		return "", res, invalidf("langue du catalogue inconnue (en-tête Language absent) : précisez-la")
	}
	if err := t.poLang(lang); err != nil {
		return "", res, err
	}
	_, targets := t.poCatalog(lang, i18n.Default)
	// Première passe : tout est vérifié et classé, rien n'est écrit. Un contexte de forme inconnue refuse le catalogue
	// entier ; un contexte connu mais disparu (page, site ou introduction supprimés depuis l'export) est obsolète.
	var writes []func() error
	for _, e := range es {
		tg := targets[e.ctx]
		if tg == nil {
			if poKnownCtx(e.ctx) {
				if strings.TrimSpace(e.str) != "" {
					res.Obsolete = append(res.Obsolete, e.ctx)
				} else {
					res.Empty++
				}
				continue
			}
			return lang, res, invalidf("msgctxt %q inconnu : ce catalogue n'a pas été exporté de ce topo (rien n'est écrit)", e.ctx)
		}
		str := e.str
		if strings.TrimSpace(str) == "" {
			res.Empty++
			continue
		}
		if tg.file != "" {
			switch {
			case strings.TrimSpace(e.id) != strings.TrimSpace(tg.orig):
				res.Obsolete = append(res.Obsolete, e.ctx)
			case tg.current != nil && strings.TrimSpace(tg.current.Text) == strings.TrimSpace(str) && tg.current.Stale(tg.orig) == e.fuzzy:
				res.Unchanged++
			default:
				// à revoir : l'empreinte d'un autre texte que l'original actuel (celle de la traduction en place si
				// elle était déjà à revoir)
				source := SourceHash(tg.orig)
				if e.fuzzy {
					source = SourceHash("")
					if tg.current != nil && tg.current.Stale(tg.orig) {
						source = tg.current.Source
					}
				}
				file, text := tg.file, strings.TrimSpace(str)+"\n"
				writes = append(writes, func() error {
					_, err := writeTranslatedFile(file, lang, source, text)
					return err
				})
				res.Written++
			}
			continue
		}
		key := TranslationKey(e.id)
		if !tg.texts[key] {
			res.Obsolete = append(res.Obsolete, key)
			continue
		}
		tr := Translation{Text: str, Review: e.fuzzy}
		var cur Translation
		if trs := tg.trs[lang]; trs != nil {
			cur = trs.Texts[key]
		}
		if tr.Review {
			tr.From = cmp.Or(cur.From, e.prev)
		}
		if cur.Text == tr.Text && cur.Review == tr.Review {
			res.Unchanged++
			continue
		}
		dir := tg.dir
		writes = append(writes, func() error {
			_, err := SetTranslation(dir, lang, key, tr)
			return err
		})
		res.Written++
	}
	// Seconde passe : les écritures.
	for _, w := range writes {
		if err := w(); err != nil {
			return lang, res, err
		}
	}
	return lang, res, nil
}

// poKnownCtx : un msgctxt de forme connue (site, page ou introduction) dont la cible a disparu depuis l'export.
func poKnownCtx(ctx string) bool {
	return ctx == "file/intro" || strings.HasPrefix(ctx, "site/") || strings.HasPrefix(ctx, "file/page/")
}

// poHeader : un champ de l'en-tête (msgstr de msgid "").
func poHeader(header, name string) string {
	for _, l := range strings.Split(header, "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// poQuote : une chaîne gettext ; un texte de plusieurs lignes s'écrit "" puis une ligne par ligne.
func poQuote(s string) string {
	esc := func(s string) string {
		r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
		return `"` + r.Replace(s) + `"`
	}
	if !strings.Contains(strings.TrimSuffix(s, "\n"), "\n") {
		return esc(s)
	}
	var b strings.Builder
	b.WriteString(`""`)
	for l := range strings.SplitAfterSeq(s, "\n") {
		if l != "" {
			b.WriteString("\n" + esc(l))
		}
	}
	return b.String()
}

// parsePO lit un catalogue : ses entrées (sans l'en-tête ni les entrées obsolètes « #~ ») et son en-tête.
func parsePO(r io.Reader) ([]poEntry, string, error) {
	var (
		es     []poEntry
		header string
		cur    poEntry
		field  *string // chaîne en cours (msgctxt, msgid, msgstr ou #| msgid)
		has    bool    // une entrée est commencée
		hasID  bool
		line   int
	)
	flush := func() {
		if has && hasID {
			if cur.id == "" && cur.ctx == "" {
				header = cur.str
			} else {
				es = append(es, cur)
			}
		}
		cur, field, has, hasID = poEntry{}, nil, false, false
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*MaxPageBytes)
	for sc.Scan() {
		line++
		l := strings.TrimSpace(sc.Text())
		if line == 1 {
			l = strings.TrimPrefix(l, "\ufeff")
		}
		bad := func(f string, a ...any) error {
			return invalidf("ligne %d : %w", line, i18n.Errorf(f, a...))
		}
		switch {
		case l == "":
			continue
		case strings.HasPrefix(l, "#~"):
			continue
		case strings.HasPrefix(l, "#|"):
			if hasID {
				flush()
			}
			has = true
			rest := strings.TrimSpace(l[2:])
			if k, v, ok := strings.Cut(rest, " "); ok && k == "msgid" {
				s, err := strconv.Unquote(strings.TrimSpace(v))
				if err != nil {
					return nil, "", bad("chaîne illisible")
				}
				cur.prev, field = s, &cur.prev
			} else if strings.HasPrefix(rest, `"`) && field == &cur.prev {
				s, err := strconv.Unquote(rest)
				if err != nil {
					return nil, "", bad("chaîne illisible")
				}
				cur.prev += s
			}
			continue
		case strings.HasPrefix(l, "#,"):
			if hasID {
				flush()
			}
			has = true
			for f := range strings.SplitSeq(l[2:], ",") {
				if strings.TrimSpace(f) == "fuzzy" {
					cur.fuzzy = true
				}
			}
			continue
		case strings.HasPrefix(l, "#"):
			if hasID {
				flush()
			}
			continue
		case strings.HasPrefix(l, `"`):
			if field == nil || field == &cur.prev {
				return nil, "", bad("chaîne sans mot-clé")
			}
			s, err := strconv.Unquote(l)
			if err != nil {
				return nil, "", bad("chaîne illisible")
			}
			*field += s
			continue
		}
		kw, v, _ := strings.Cut(l, " ")
		s, err := strconv.Unquote(strings.TrimSpace(v))
		if err != nil {
			return nil, "", bad("chaîne illisible après %s", kw)
		}
		switch kw {
		case "msgctxt":
			if hasID {
				flush()
			}
			has, cur.ctx, field = true, s, &cur.ctx
		case "msgid":
			if hasID {
				flush()
			}
			has, hasID, cur.id, field = true, true, s, &cur.id
		case "msgstr":
			if !hasID {
				return nil, "", bad("msgstr sans msgid")
			}
			cur.str, field = s, &cur.str
		case "msgid_plural", "msgstr[0]", "msgstr[1]", "msgstr[2]":
			return nil, "", bad("pluriels non pris en charge")
		default:
			return nil, "", bad("mot-clé %q inconnu", kw)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, "", err
	}
	flush()
	return es, header, nil
}
