package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strings"

	"github.com/puppetmaster/topos/internal/render"
)

// Photos trop petites pour le papier : taille de chaque photo de secteur dans les pages intérieures, lue par Typst sur la mise
// en page imprimée, comparée aux pixels du fichier d'origine.

// Résolutions d'une photo imprimée, en points par pouce (dpi) : en dessous de MinPhotoDPI, le flou se voit à l'œil nu ;
// GoodPhotoDPI est la taille conseillée.
const (
	MinPhotoDPI  = 150
	GoodPhotoDPI = 250
)

// lowPhotos renvoie les photos sous MinPhotoDPI, la moins nette d'abord ; une photo montrée plusieurs fois compte à sa plus
// grande taille. Un gabarit personnalisé qui ne publie pas leurs fichiers n'en signale aucune.
func lowPhotos(ctx context.Context, rc *render.Context, data *Data, typst string) ([]render.LowPhoto, error) {
	release, err := acquireTypst(ctx)
	if err != nil {
		return nil, err
	}
	tctx, cancel := context.WithTimeout(ctx, typstTimeout(rc))
	defer cancel()
	args := append(append([]string{"query"}, typstCommon(rc.OutDir)...), "--field", "value", "topo.typ", PhotoWidthLabel)
	cmd := exec.CommandContext(tctx, typst, args...) //nolint:gosec // G204 : typst trouvé par TypstPath, arguments fixes
	cmd.Dir = rc.OutDir
	cmd.Env = typstEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	release()
	if err != nil {
		return nil, fmt.Errorf("typst query : %w\n%s", err, stderr.String())
	}
	var ms []struct {
		File string  `json:"file"`
		W    float64 `json:"w"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &ms); err != nil {
		return nil, fmt.Errorf("typst query : %w", err)
	}
	wide := map[string]float64{} // fichier -> plus grande largeur, en points
	for _, m := range ms {
		wide[m.File] = math.Max(wide[m.File], m.W)
	}
	var low []render.LowPhoto
	for _, s := range data.Sectors {
		for _, p := range s.Photos {
			inches := wide[p.File] / 72
			if p.File == "" || inches <= 0 || p.pixels <= 0 {
				continue
			}
			if dpi := float64(p.pixels) / inches; dpi < MinPhotoDPI {
				low = append(low, render.LowPhoto{Sector: s.Name, Photo: strings.TrimSpace(p.label), DPI: int(dpi), Width: p.pixels,
					Want: int(math.Ceil(inches*GoodPhotoDPI/100) * 100)})
			}
		}
	}
	slices.SortStableFunc(low, func(a, b render.LowPhoto) int { return a.DPI - b.DPI })
	return low, nil
}
