package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
)

// croquis translations export|import : les textes d'un topo dans un catalogue gettext (.po), pour un traducteur et
// ses outils (Poedit, Weblate, Lokalize…).
func cmdTranslations(args []string) error {
	if len(args) == 0 {
		return i18n.Errorf("usage : croquis translations export|import … (croquis help)")
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "export":
		return translationsExport(rest)
	case "import":
		return translationsImport(rest)
	default:
		return i18n.Errorf("croquis translations : %q inconnu (export ou import)", sub)
	}
}

// translationsTopo charge le topo de dir (ni une bibliothèque, ni un de ses sites) ; lang vide et pick : la seule
// autre langue publiée.
func translationsTopo(dir, lang string, pick bool) (*model.Topo, string, error) {
	kind, lib, err := model.Classify(dir)
	if err != nil {
		return nil, "", err
	}
	if err := wrongSite(dir, kind, lib); err != nil {
		return nil, "", err
	}
	if kind == model.KindLibrary {
		return nil, "", i18n.Errorf("%s est une bibliothèque : donnez l'un de ses topos (%s/topos/<topo>)", dir, dir)
	}
	t, err := model.Load(dir)
	if err != nil {
		return nil, "", err
	}
	others := t.PublishedLangs()[1:]
	switch {
	case lang != "" || !pick && len(others) > 0:
	case len(others) == 1:
		lang = others[0]
	case len(others) == 0:
		return nil, "", i18n.Errorf("le topo n'est publié dans aucune autre langue (langs de topo.yaml, ou « Publier aussi en » dans l'éditeur)")
	default:
		return nil, "", i18n.Errorf("plusieurs langues publiées (%s) : choisissez-en une avec -lang", strings.Join(others, ", "))
	}
	return t, lang, nil
}

func translationsExport(args []string) error {
	fs := newFlagSet("translations export")
	lang := fs.String("lang", "", i18n.S("langue du catalogue (défaut : la seule langue publiée en plus de la langue principale)"))
	out := fs.String("o", "", i18n.S("fichier écrit (défaut : <topo>.<langue>.po dans le dossier courant ; - : la sortie standard)"))
	force := fs.Bool("force", false, i18n.S("écraser le fichier .po s'il existe déjà"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	t, l, err := translationsTopo(dirArg(pos), *lang, true)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := t.ExportPO(&b, l, i18n.Lang()); err != nil {
		return err
	}
	if *out == "-" {
		_, err = os.Stdout.Write(b.Bytes())
		return err
	}
	name := *out
	if name == "" {
		name = t.Slug + "." + l + ".po"
	}
	// un catalogue en cours de traduction ne s'écrase pas sans --force ; le remplacement est atomique
	if err := writeCatalog(name, b.Bytes(), *force); err != nil {
		return err
	}
	fmt.Print(i18n.S("%s écrit : textes de %q à traduire (langue : %s)\n", name, t.Title, l))
	return nil
}

// writeCatalog écrit data dans name : refusé s'il existe déjà (sauf force) ; avec force, par fichier temporaire
// puis renommage, jamais un fichier tronqué.
func writeCatalog(name string, data []byte, force bool) error {
	if !force {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return i18n.Errorf("%s existe déjà : --force pour l'écraser", name)
		}
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			_ = os.Remove(name)
			return err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(name)
			return err
		}
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), ".croquis-po-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func translationsImport(args []string) error {
	fs := newFlagSet("translations import")
	lang := fs.String("lang", "", i18n.S("langue du catalogue (défaut : celle de son en-tête)"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 || len(pos) > 2 {
		return i18n.Errorf("usage : croquis translations import [-lang l] <fichier.po> [topo]")
	}
	var r io.Reader = os.Stdin
	if pos[0] != "-" {
		f, err := os.Open(pos[0])
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	t, _, err := translationsTopo(dirArg(pos[1:]), *lang, false)
	if err != nil {
		return err
	}
	l, res, err := t.ImportPO(io.LimitReader(r, 64<<20), *lang)
	if err != nil {
		// le bilan, même en cas d'échec : ce qui a été écrit avant l'erreur
		if res.Written+res.Unchanged+res.Empty+len(res.Obsolete) > 0 {
			fmt.Fprint(os.Stderr, i18n.S("avant l'erreur : %d écrite(s), %d inchangée(s), %d sans traduction, %d ignorée(s)\n", res.Written, res.Unchanged, res.Empty, len(res.Obsolete)))
		}
		return err
	}
	fmt.Print(i18n.S("%s : %d traduction(s) écrite(s), %d inchangée(s), %d sans traduction\n", l, res.Written, res.Unchanged, res.Empty))
	if len(res.Obsolete) > 0 {
		fmt.Print(i18n.S("%d texte(s) d'origine changé(s) depuis l'export, ignoré(s) : exportez de nouveau\n", len(res.Obsolete)))
	}
	return nil
}
