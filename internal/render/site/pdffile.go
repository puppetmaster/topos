package site

import (
	"fmt"
	"io"
	"os"

	"github.com/puppetmaster/topos/internal/safefs"
)

// publishPDF copie le PDF src dans le site sous name et renvoie son lien et sa
// taille lisible (« 54 Mo »). La source doit être un fichier ordinaire.
func publishPDF(root *os.Root, src, name string) (href, size string, err error) {
	st, err := os.Lstat(src)
	if err != nil {
		return "", "", fmt.Errorf("PDF à joindre au site : %w", err)
	}
	if !st.Mode().IsRegular() {
		return "", "", fmt.Errorf("PDF à joindre au site : %s n'est pas un fichier ordinaire", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = in.Close() }() // lecture seule
	b, err := io.ReadAll(in)
	if err != nil {
		return "", "", err
	}
	if err := safefs.WriteFile(root, name, b, 0o644); err != nil {
		return "", "", err
	}
	return name, humanSize(st.Size()), nil
}

// humanSize : taille arrondie en Ko ou Mo (unités françaises, 1 Mo = 10^6 octets).
func humanSize(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%d Mo", (n+500_000)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%d Ko", (n+500)/1_000)
	default:
		return fmt.Sprintf("%d o", n)
	}
}
