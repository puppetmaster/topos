package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// Element est un bloc d'une page de secteur du PDF, tel que le gabarit Typst l'a posé :
// sa nature, son identifiant, sa page et son cadre.
//
// Unités : millimètres, à partir du coin haut gauche de la page (X vers la droite, Y vers
// le bas) ; Page compte à partir de 1, comme les images de l'aperçu. Le cadre est celui du
// bloc seul (une photo sans sa légende, une illustration sans la sienne).
//
// Kind : title (titre du secteur, ID = slug du secteur), desc (description et approche, ID =
// slug), photo (ID = identifiant de la photo), list (liste des voies, ID = slug ; une liste
// sur plusieurs pages a un élément par page), illustration (ID = rang dans les illustrations
// du secteur, à partir de 0). Site : slug du site, vide avec un seul site dans le document
// (un aperçu de secteur : le site est celui de la demande).
//
// Kind layout : la disposition voulue (ID et Want : above | left | right) que la mise en page n'a
// pas pu suivre, la photo y étant trop petite ; Got : celle qu'elle a prise (above | split). Sans cadre.
//
// Kind displaced : une illustration du fil (place auto, ID = son rang) qui n'a pas trouvé
// place avec la liste ; sans cadre (X, Y, W, H nuls, Page : celle de la fin du secteur).
// Want : emplacement voulu (list : avec la liste ; route : après sa voie) ; Got : emplacement
// obtenu (page : page d'illustrations).
type Element struct {
	Kind   string  `json:"kind"`
	Site   string  `json:"site,omitempty"`
	Sector string  `json:"sector"`
	ID     string  `json:"id"`
	Page   int     `json:"page"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Want   string  `json:"want,omitempty"`
	Got    string  `json:"got,omitempty"`
}

// elementLabel : étiquette des repères posés par topo.typ (voir el-mark).
const elementLabel = "<topo-el>"

// rawElement : valeur de la métadonnée du gabarit (positions et tailles en points).
type rawElement struct {
	Kind   string  `json:"kind"`
	Site   string  `json:"site"`
	Sector string  `json:"sector"`
	ID     string  `json:"id"`
	Page   int     `json:"page"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Want   string  `json:"want"`
	Got    string  `json:"got"`
}

func ptToMM(pt float64) float64 { return math.Round(pt*25.4/72*100) / 100 }

// parseElements décode la sortie de « typst query » (tableau JSON des métadonnées).
func parseElements(b []byte) ([]Element, error) {
	var raw []rawElement
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("repères de mise en page illisibles : %w", err)
	}
	out := make([]Element, 0, len(raw))
	for _, r := range raw {
		out = append(out, Element{Kind: r.Kind, Site: r.Site, Sector: r.Sector, ID: r.ID, Page: r.Page,
			X: ptToMM(r.X), Y: ptToMM(r.Y), W: ptToMM(r.W), H: ptToMM(r.H), Want: r.Want, Got: r.Got})
	}
	return out, nil
}

// QueryElements lit les repères de mise en page (<topo-el>) du gabarit déjà écrit dans
// rc.OutDir par Render (data.json, topo.typ, polices), au moyen de « typst query ». Sans
// images à produire, c'est bien plus rapide qu'un rendu complet. Les éléments sont dans
// l'ordre du document.
func QueryElements(ctx context.Context, rc *render.Context) ([]Element, error) {
	typst, err := TypstPath()
	if err != nil {
		return nil, fmt.Errorf("typst introuvable (nécessaire pour le PDF ; à côté de croquis, dans le PATH ou TOPO_TYPST) : %w", err)
	}
	args := append([]string{"query"}, typstCommon(rc.OutDir)...)
	args = append(args, "topo.typ", elementLabel, "--field", "value")
	release, err := acquireTypst(ctx)
	if err != nil {
		return nil, err
	}
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	cmd := exec.CommandContext(tctx, typst, args...)
	cmd.Dir = rc.OutDir
	cmd.Env = typstEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	release()
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("typst query : délai dépassé (%s) ; TOPO_TYPST_TIMEOUT ou --typst-timeout pour l'allonger", typstTimeout(rc))
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("typst query : %w\n%s", err, stderr.String())
	}
	return parseElements(stdout.Bytes())
}

// typstCommon : options communes à « typst compile » et « typst query » (racine, polices
// du thème seules, aucun paquet local ni en cache hors du dossier).
func typstCommon(outDir string) []string {
	pkgs := ".packages"
	return []string{
		"--root", outDir, "--font-path", filepath.Join(outDir, "fonts"), "--ignore-system-fonts",
		"--package-path", filepath.Join(outDir, pkgs, "local"),
		"--package-cache-path", filepath.Join(outDir, pkgs, "cache"),
	}
}

// typstEnv : environnement de Typst. Il n'a pas d'option « hors ligne » : les paquets
// @preview sont téléchargés au besoin ; on le prive de réseau en le faisant passer par un
// proxy inexistant.
func typstEnv() []string {
	return append(os.Environ(),
		"HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "ALL_PROXY=http://127.0.0.1:1",
		"http_proxy=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1", "all_proxy=http://127.0.0.1:1",
		"NO_PROXY=", "no_proxy=")
}

// PageSizeMM : dimensions d'une page du PDF du topo, en millimètres (largeur, hauteur) ;
// celles de topo.typ (a4 | a5, portrait | paysage).
func PageSizeMM(t *model.Topo) (w, h float64) {
	w, h = 210, 297
	if t.PDF.Paper == "a5" {
		w, h = 148, 210
	}
	if t.PDF.Orientation != "portrait" {
		w, h = h, w
	}
	return w, h
}
