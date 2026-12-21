package site

import (
	"strings"
	"testing"
	"time"
)

// Texte piégé : des milliers de « ::: center » jamais fermés. Chaque ouverture relisait tout le reste du texte
// (27 s pour 20 000 lignes) ; la position du dernier « ::: » est désormais calculée une fois.
func TestMarkdownAlignPiege(t *testing.T) {
	src := strings.Repeat("::: center\n", 20000)
	t0 := time.Now()
	h := string(mdBlock(src))
	if d := time.Since(t0); d > time.Second {
		t.Errorf("« ::: » non fermés ×20000 : %v (attendu < 1 s)", d)
	}
	if strings.Contains(h, "md-align") {
		t.Errorf("bloc jamais fermé rendu comme passage aligné")
	}
	// un seul « ::: » final ferme le premier bloc ouvert
	if h := string(mdBlock(strings.Repeat("::: center\n", 50) + ":::\n")); !strings.Contains(h, "md-align-center") {
		t.Errorf("bloc fermé à la fin : %s", h)
	}
	// une fermeture placée avant l'ouverture ne compte pas
	if h := string(mdBlock(":::\n\n::: center\nTexte.")); strings.Contains(h, "md-align") {
		t.Errorf("fermeture avant l'ouverture : %s", h)
	}
}

// Images Markdown : seules les images locales gardent leur adresse ; une image absolue (serveur tiers : traçage
// des visiteurs) ou dangereuse est rendue sans adresse.
func TestMarkdownImagesExternes(t *testing.T) {
	for _, src := range []string{
		"![a](https://traceur.example/p.gif)", "![a](http://x.example/i.png)", "![a](//x.example/i.png)",
		"![a](javascript:alert(1))", "![a](data:image/svg+xml,x)", "![a](http&#58;//x.example/i.png)",
		"![a](mailto:a@b.example)", `![a](\\hote\i.png)`,
	} {
		h := string(mdBlock(src))
		if !strings.Contains(h, `src=""`) {
			t.Errorf("%s : adresse gardée : %s", src, h)
		}
	}
	for _, src := range []string{"![a](images/i.jpg)", "![a](../i.png)", "![a](i%20j.png)"} {
		h := string(mdBlock(src))
		if strings.Contains(h, `src=""`) || !strings.Contains(h, "<img") {
			t.Errorf("%s : image locale perdue : %s", src, h)
		}
	}
	// les liens, eux, gardent leurs adresses http
	if h := string(mdBlock("[site](https://exemple.org)")); !strings.Contains(h, `href="https://exemple.org"`) {
		t.Errorf("lien http perdu : %s", h)
	}
}
