package site

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/safefs"
)

// publishPDF copie le PDF src dans le site sous name et renvoie son lien et sa
// taille en octets (voir humanSize). La source doit être un fichier ordinaire.
func publishPDF(root *os.Root, src, name string) (href string, size int64, err error) {
	st, err := os.Lstat(src)
	if err != nil {
		return "", 0, fmt.Errorf("PDF à joindre au site : %w", err)
	}
	if !st.Mode().IsRegular() {
		return "", 0, fmt.Errorf("PDF à joindre au site : %s n'est pas un fichier ordinaire", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = in.Close() }() // lecture seule
	b, err := io.ReadAll(in)
	if err != nil {
		return "", 0, err
	}
	if err := safefs.WriteFile(root, name, b, 0o644); err != nil {
		return "", 0, err
	}
	return name, st.Size(), nil
}

// humanSize : taille arrondie en Ko ou Mo (1 Mo = 10^6 octets), avec les unités de lang (« 54 Mo », « 54 MB »).
func humanSize(n int64, lang string) string {
	switch {
	case n >= 1_000_000:
		return i18n.T(lang, "%d Mo", (n+500_000)/1_000_000)
	case n >= 1_000:
		return i18n.T(lang, "%d Ko", (n+500)/1_000)
	default:
		return i18n.T(lang, "%d o", n)
	}
}

// DownloadView : un PDF proposé dans la fenêtre de choix de l'accueil (le topo
// complet, puis chaque site seul) : titre, légende, lien, taille et miniature de couverture.
type DownloadView struct {
	Title, Caption string
	Href, Size     string
	Cover          *Image // nil sans miniature
}

// publishCover convertit la miniature PNG d'un PDF (pdf.Renderer.Cover) en JPEG léger
// sous images/ ; nil si elle est absente.
func publishCover(root *os.Root, src, name string) (*Image, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, nil //nolint:nilerr // pas de miniature : le PDF reste proposé sans image
	}
	img, err := png.Decode(f)
	_ = f.Close() // lecture seule
	if err != nil {
		return nil, fmt.Errorf("miniature %s : %w", src, err)
	}
	var b bytes.Buffer
	flat := image.NewRGBA(img.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
	if err := jpeg.Encode(&b, flat, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	rel := "images/" + name + ".jpg"
	if err := safefs.WriteFile(root, rel, b.Bytes(), 0o644); err != nil {
		return nil, err
	}
	return &Image{Src: rel, Srcset: rel + " " + fmt.Sprint(img.Bounds().Dx()) + "w", W: img.Bounds().Dx(), H: img.Bounds().Dy()}, nil
}
