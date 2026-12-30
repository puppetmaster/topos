package site

import (
	"path"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Version « 1955 » proposée en plus du style du topo (version_1955 de topo.yaml, render.Version1955) : sous chaque photo
// dont la falaise est dessinée, un bouton passe de la photo au dessin. Les deux vues sont dans la page, la seconde cachée ;
// sans JavaScript, la photo reste.

// photoDrawing : la vue dessinée de la photo ph, à côté de sa vue ordinaire ; nil si rien n'est à proposer.
func (b *builder) photoDrawing(s *model.Sector, ph *model.Photo, name, alt string) (*PhotoView, error) {
	if b.drawn == nil || !render.HasDrawing(b.drawn, ph) {
		return nil, nil
	}
	d, err := b.photoLayer(b.drawn, s, ph, name, ph.ID+"-1955", nil)
	if err != nil {
		return nil, err
	}
	d.Image.Alt, d.Drawn = alt, true
	return d, nil
}

// drawnCSS publie la police des dessins (celle du style « 1955 », droite, avec sa licence) si le thème du topo ne l'a pas,
// et renvoie de quoi habiller une vue dessinée (.drawn) avec elle.
func (b *builder) drawnCSS() (string, error) {
	if b.drawn == nil {
		return "", nil
	}
	fam := b.drawn.Theme.Fonts.Title
	css := ".drawn{--font-title:" + strconv.Quote(fam) + ";--font-body:" + strconv.Quote(b.drawn.Theme.Fonts.Body) + "}\n"
	for _, f := range b.rc.Theme.FontFamilies() {
		if strings.EqualFold(f, fam) {
			return css, nil
		}
	}
	write := func(file string) error {
		data, err := b.drawn.Theme.ReadFile(file)
		if err != nil {
			return err
		}
		return safefs.WriteFile(b.root, path.Join("assets", file), data, 0o644)
	}
	for _, f := range b.drawn.Theme.FontFaces() {
		if f.Italic || !strings.EqualFold(f.Family, fam) {
			continue
		}
		if err := write(f.File); err != nil {
			return "", err
		}
		css = "@font-face{font-family:" + strconv.Quote(f.Family) + ";font-weight:" + strconv.Itoa(f.Weight) +
			";font-display:swap;src:url(\"" + f.File + "\") format(\"truetype\")}\n" + css
	}
	return css, write("fonts/OFL-" + fam + ".txt")
}
