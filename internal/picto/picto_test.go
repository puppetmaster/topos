package picto

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

// Chaque pictogramme a son dessin, en SVG bien formé et sans rien que la CSP du site ou Typst refuserait.
func TestDrawings(t *testing.T) {
	if len(inner) != len(types) {
		t.Errorf("%d dessins pour %d pictogrammes", len(inner), len(types))
	}
	for _, ty := range types {
		s := SVG(ty.ID)
		if s == "" {
			t.Errorf("%s : pas de dessin", ty.ID)
			continue
		}
		d := xml.NewDecoder(strings.NewReader(s))
		for {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Errorf("%s : %v", ty.ID, err)
				break
			}
		}
		for _, bad := range []string{"style=", "url(", " id=", "<script", "Gradient"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s : %q dans le dessin", ty.ID, bad)
			}
		}
		if ty.Plain && !ty.Land {
			t.Errorf("%s : un panneau entre toujours dans la légende", ty.ID)
		}
	}
	if !Plain(Sapin) || Plain(Danger) || Plain("inconnu") {
		t.Error("Plain")
	}
}
