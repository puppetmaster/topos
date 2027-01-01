package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Fichiers de l'imprimé, dans le dossier du PDF : <slug>-interieur.pdf, <slug>-couverture.pdf,
// leurs versions PDF/X-4 (-x4) sur demande, et <slug>-impression.txt (ce qu'il faut dire à l'imprimeur).
const (
	PrintInterior = "-interieur.pdf"
	PrintCover    = "-couverture.pdf"
	PrintSpecs    = "-impression.txt"
	PrintX4       = "-x4"
)

// renderPrint compile les pages intérieures, compte leurs pages, en déduit le dos, puis compile la
// couverture à plat ; data.json et les fichiers de Typst sont déjà écrits.
func renderPrint(ctx context.Context, rc *render.Context, root *os.Root, data *Data, typst string) error {
	p := rc.Print
	slug := rc.Topo.FileBase()
	data.Print = &PrintData{Part: "interior", Bleed: p.Bleed, Binding: p.Binding}
	if err := writeData(root, data); err != nil {
		return err
	}
	interior := slug + PrintInterior
	if err := runTypst(ctx, rc, typst, "topo.typ", interior); err != nil {
		return err
	}
	pages, err := countPages(filepath.Join(rc.OutDir, interior))
	if err != nil {
		return err
	}
	if p.Low, err = lowPhotos(ctx, rc, data, typst); err != nil {
		return err
	}
	for _, l := range p.Low {
		rc.Logf("photo trop petite pour le papier : %s, « %s » (%d points par pouce, %d pixels de large ; il en faudrait %d)", l.Sector, l.Photo, l.DPI, l.Width, l.Want)
	}
	spine := SpineWidth(pages, p)
	data.Scope = "cover"
	data.Print = &PrintData{Part: "cover", Bleed: p.Bleed, Binding: p.Binding, Spine: spine}
	if err := writeData(root, data); err != nil {
		return err
	}
	cover := slug + PrintCover
	if err := runTypst(ctx, rc, typst, "topo.typ", cover); err != nil {
		return err
	}
	files := []string{interior, cover}
	icc := ""
	if p.PDFX {
		if icc, err = convertPDFX(ctx, rc, files); err != nil {
			return err
		}
	}
	specs := PrintSpecText(data.Paper, data.Orientation, pages, spine, p, icc)
	if err := safefs.WriteFile(root, slug+PrintSpecs, []byte(specs), 0o644); err != nil {
		return err
	}
	for _, f := range files {
		rc.Logf("PDF (imprimerie) : %s", filepath.Join(rc.OutDir, f))
	}
	rc.Logf("imprimerie : %d pages, dos de %.1f mm (%s)", pages, spine, filepath.Join(rc.OutDir, slug+PrintSpecs))
	return nil
}

func writeData(root *os.Root, data *Data) error {
	js, err := json.MarshalIndent(data, "", " ")
	if err != nil {
		return err
	}
	return safefs.WriteFile(root, "data.json", js, 0o644)
}

// runTypst compile src en out (PDF, ou PNG d'après son nom) dans rc.OutDir ; opts : options de plus.
func runTypst(ctx context.Context, rc *render.Context, typst, src, out string, opts ...string) error {
	release, err := acquireTypst(ctx)
	if err != nil {
		return err
	}
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	args := append(append([]string{"compile"}, typstCommon(rc.OutDir)...), append(opts, src, out)...)
	cmd := exec.CommandContext(tctx, typst, args...)
	cmd.Dir = rc.OutDir
	cmd.Env = typstEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	release()
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("typst compile : délai dépassé (%s) ; TOPO_TYPST_TIMEOUT ou --typst-timeout pour l'allonger", typstTimeout(rc))
		}
		return fmt.Errorf("typst compile : %w\n%s", err, stderr.String())
	}
	if s := strings.TrimSpace(stderr.String()); s != "" {
		rc.Logf("typst : %s", s)
	}
	return nil
}

// les objets page d'un PDF de Typst (« /Type/Pages » est l'arbre des pages, pas une page)
var pageObj = regexp.MustCompile(`/Type\s*/Page\b`)

// countPages : nombre de pages d'un PDF écrit par Typst (objets non compressés).
func countPages(file string) (int, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	n := len(pageObj.FindAll(b, -1))
	if n == 0 {
		return 0, fmt.Errorf("%s : aucune page trouvée", file)
	}
	return n, nil
}

// SpineWidth : épaisseur du dos en mm, au dixième : celle donnée, sinon nombre de feuilles × épaisseur
// d'une feuille.
func SpineWidth(pages int, p *render.Print) float64 {
	if p.Spine > 0 {
		return p.Spine
	}
	paper := p.Paper
	if paper <= 0 {
		paper = render.PrintPaper
	}
	return math.Round(float64((pages+1)/2)*paper*10) / 10
}

// PrintSpecText : récapitulatif à transmettre à l'imprimeur.
func PrintSpecText(paper, orientation string, pages int, spine float64, p *render.Print, icc string) string {
	w, h := 210.0, 297.0
	if paper == "a5" {
		w, h = 148, 210
	}
	if orientation == "landscape" {
		w, h = h, w
	}
	// nombres à la française (virgule) : le récapitulatif se lit et se recopie tel quel
	n := func(v float64) string { return strings.ReplaceAll(strconv.FormatFloat(v, 'f', -1, 64), ".", ",") }
	n1 := func(v float64) string { return strings.ReplaceAll(strconv.FormatFloat(v, 'f', 1, 64), ".", ",") }
	var b strings.Builder
	fmt.Fprintf(&b, "Reliure : dos carré collé\n")
	fmt.Fprintf(&b, "Format fini : %s × %s mm (%s %s)\n", n(w), n(h), strings.ToUpper(paper), map[bool]string{true: "paysage", false: "portrait"}[orientation == "landscape"])
	fmt.Fprintf(&b, "Pages intérieures : %d (fichier -interieur.pdf, fond perdu de %s mm : %s × %s mm avec le fond perdu)\n", pages, n(p.Bleed), n(w+2*p.Bleed), n(h+2*p.Bleed))
	fmt.Fprintf(&b, "Épaisseur du dos : %s mm", n1(spine))
	if p.Spine > 0 {
		fmt.Fprintf(&b, " (donnée par l'imprimeur)\n")
	} else {
		paperT := p.Paper
		if paperT <= 0 {
			paperT = render.PrintPaper
		}
		fmt.Fprintf(&b, " (calculée : %d feuilles de %s mm ; à remplacer par la valeur de l'imprimeur s'il en donne une autre)\n", (pages+1)/2, n(paperT))
	}
	fmt.Fprintf(&b, "Couverture à plat : %s × %s mm, fond perdu compris (4e, dos, 1re ; fichier -couverture.pdf)\n", n1(2*w+spine+2*p.Bleed), n(h+2*p.Bleed))
	if icc != "" {
		fmt.Fprintf(&b, "Couleurs : PDF/X-4 en CMJN (profil %s) dans les fichiers -x4 ; sinon RVB\n", filepath.Base(icc))
	} else {
		fmt.Fprintf(&b, "Couleurs : RVB (conversion en CMJN par l'imprimeur)\n")
	}
	return b.String()
}

// Profils CMJN cherchés pour le PDF/X-4, dans l'ordre : FOGRA39 (papier couché, Europe), sinon celui
// de Ghostscript.
var iccCandidates = []string{
	"/usr/share/color/icc/FOGRA39L_coated.icc",
	"/usr/share/color/icc/ISOcoated_v2_eci.icc",
	"/usr/share/texmf-dist/tex/generic/colorprofiles/FOGRA39L_coated.icc",
	"/usr/share/texlive/texmf-dist/tex/generic/colorprofiles/FOGRA39L_coated.icc",
	"/usr/share/ghostscript/iccprofiles/default_cmyk.icc",
}

// ErrNoGhostscript : PDF/X-4 demandé sans Ghostscript.
var ErrNoGhostscript = errors.New("PDF/X-4 : Ghostscript (gs) introuvable ; installez-le, ou laissez l'imprimeur convertir le PDF en RVB")

// convertPDFX écrit la version PDF/X-4 CMJN de chaque fichier (<nom>-x4.pdf) ; renvoie le profil utilisé.
func convertPDFX(ctx context.Context, rc *render.Context, files []string) (string, error) {
	gs, err := exec.LookPath("gs")
	if err != nil {
		return "", ErrNoGhostscript
	}
	icc := rc.Print.ICC
	if icc == "" {
		for _, c := range iccCandidates {
			if _, err := os.Stat(c); err == nil {
				icc = c
				break
			}
		}
	}
	if icc == "" {
		return "", errors.New("PDF/X-4 : aucun profil CMJN trouvé ; donnez-en un (option --icc)")
	}
	icc, err = filepath.Abs(icc)
	if err != nil {
		return "", err
	}
	// définition PDF/X-4 (comme lib/PDFX_def.ps de Ghostscript) : version, profil de sortie (OutputIntent)
	def := filepath.Join(rc.OutDir, "pdfx-def.ps")
	if err := os.WriteFile(def, []byte(pdfxDef(rc.Topo.Title, icc)), 0o644); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(def) }()
	for _, f := range files {
		out := strings.TrimSuffix(f, ".pdf") + PrintX4 + ".pdf"
		tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
		cmd := exec.CommandContext(tctx, gs, "-q", "-dBATCH", "-dNOPAUSE", "-dSAFER",
			"--permit-file-read="+icc,
			"-sDEVICE=pdfwrite", "-dPDFX=4", "-dPDFSETTINGS=/prepress",
			"-sColorConversionStrategy=CMYK", "-sProcessColorModel=DeviceCMYK",
			"-sOutputICCProfile="+icc, "-dOverrideICC=true",
			"-sOutputFile="+out, def, f)
		cmd.Dir = rc.OutDir
		var stderr bytes.Buffer
		cmd.Stderr, cmd.Stdout = &stderr, &stderr
		err := cmd.Run()
		cancel()
		if err != nil {
			return "", fmt.Errorf("PDF/X-4 (%s) : %w\n%s", f, err, stderr.String())
		}
		if err := checkPDFX(stderr.String()); err != nil {
			_ = os.Remove(filepath.Join(rc.OutDir, out))
			return "", fmt.Errorf("PDF/X-4 (%s) : %w", f, err)
		}
	}
	return icc, nil
}

// checkPDFX : erreur si Ghostscript a renoncé au PDF/X. Il écrit alors un PDF ordinaire, sans code d'erreur : seul son
// message le dit (« … not permitted in PDF/X, reverting to normal PDF output »).
func checkPDFX(out string) error {
	if strings.Contains(out, "reverting to normal PDF") {
		return fmt.Errorf("conversion non conforme, Ghostscript n'a pas pu produire un fichier conforme :\n%s", strings.TrimSpace(out))
	}
	return nil
}

// psString : chaîne PostScript (parenthèses et barres obliques inverses échappées).
func psString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`, "\r", " ", "\n", " ")
	return "(" + r.Replace(s) + ")"
}

// pdfxDef : programme PostScript que Ghostscript lit avant le PDF : marque PDF/X-4 et profil de sortie.
func pdfxDef(title, icc string) string {
	cond, ident := "Custom CMYK", "Custom"
	if strings.Contains(strings.ToUpper(filepath.Base(icc)), "FOGRA39") || strings.Contains(filepath.Base(icc), "ISOcoated_v2") {
		cond, ident = "Coated FOGRA39 (ISO 12647-2:2004)", "FOGRA39"
	}
	return `[ /GTS_PDFXVersion (PDF/X-4) /Title ` + psString(title) + ` /Trapped /False /DOCINFO pdfmark
[/_objdef {icc_PDFX} /type /stream /OBJ pdfmark
[{icc_PDFX} << /N 4 >> /PUT pdfmark
[{icc_PDFX} ` + psString(icc) + ` (r) file /PUT pdfmark
[/_objdef {OutputIntent_PDFX} /type /dict /OBJ pdfmark
[{OutputIntent_PDFX} <<
  /Type /OutputIntent /S /GTS_PDFX
  /OutputCondition ` + psString(cond) + `
  /OutputConditionIdentifier ` + psString(ident) + `
  /RegistryName (http://www.color.org)
  /Info ` + psString(filepath.Base(icc)) + `
  /DestOutputProfile {icc_PDFX}
>> /PUT pdfmark
[{Catalog} << /OutputIntents [ {OutputIntent_PDFX} ] >> /PUT pdfmark
`
}
