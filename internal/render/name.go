package render

import (
	"math"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
)

// Nom de voie écrit le long du tracé. Les rendus (site, PDF, éditeur) dessinent
// le texte sur la ligne de base NamePath, calculée ici une fois pour toutes.
const (
	// NameFontSize : corps du texte à l'échelle 1, en fraction de la largeur de
	// la photo (celui des cotations : 1,75 % sur le site), multiplié par NameScale.
	NameFontSize = 0.0175
	// nameCharWidth : largeur moyenne d'un caractère de Kalam gras au corps
	// NameFontSize, même unité.
	nameCharWidth = 0.0084
	// nameMaxFill : part maximale de la longueur du tracé occupée par le texte ;
	// au-delà, le corps est réduit.
	nameMaxFill = 0.8
	// nameMinScale : on ne réduit pas en dessous (le texte déborde alors).
	nameMinScale = 0.45
	// namePad : le chemin de texte dépasse un peu le texte estimé, pour que la
	// dernière lettre ne soit jamais coupée si l'estimation est courte.
	namePad = 1.25
	// nameGap : distance entre l'axe du trait et la ligne de base du texte. Le
	// demi-trait et son halo font ~0,3 % de la largeur : à 0,35 %, le halo du
	// texte rejoint celui du trait, le nom « touche » le tracé.
	nameGap = 0.0035
	// nameCap : hauteur de capitale / corps.
	nameCap = 0.62
)

// nameAlong calcule le nom écrit le long du tracé de lv et renvoie les boîtes
// qu'il occupe (obstacles pour les cotations).
// factor : facteur de taille choisi par l'utilisateur (thème × photo × voie) ;
// il agrandit le texte, sa longueur estimée et l'écart au trait.
func nameAlong(lv *LineView, in LineInput, aspect, factor float64) []box {
	if in.NameText == "" || len(lv.Segs) == 0 {
		return nil
	}
	if aspect <= 0 {
		aspect = 1
	}
	total := geom.Length(lv.Segs, aspect)
	if total <= 0 {
		return nil
	}
	n := float64(utf8.RuneCountInString(in.NameText))
	// scale : taille totale relative à NameFontSize = facteur utilisateur ×
	// réduction automatique (le nom doit tenir sur le tracé).
	shrink := 1.0
	if tl := n * nameCharWidth * factor; tl > nameMaxFill*total {
		shrink = math.Max(nameMinScale, nameMaxFill*total/tl)
	}
	scale := factor * shrink
	gap := nameGap * factor
	fs := NameFontSize * scale
	textLen := n * nameCharWidth * scale
	pathLen := math.Min(textLen*namePad, total)
	at := in.NameAt
	if !(at > 0 && at < 1) {
		at = 0.62
	}
	// le tronçon doit tenir entre les deux extrémités du tracé
	half := pathLen / 2 / total
	at = math.Min(math.Max(at, half), 1-half)

	side := in.NameSide
	// sens de lecture : du pied vers le haut, comme le dos d'un livre, même si
	// le trait penche vers la gauche. On ne retourne le texte que si le tronçon
	// part franchement vers la gauche (au-delà de la diagonale) ou descend.
	chord := geom.OffsetAlong(lv.Segs, aspect, at, 0, pathLen)
	if len(chord) < 2 {
		return nil
	}
	a, b := chord[0], chord[len(chord)-1]
	dx, dy := b.X-a.X, (b.Y-a.Y)/aspect
	ang := math.Atan2(dy, dx) * 180 / math.Pi // -90 = vers le haut (écran)
	flip := nameFlip(ang)
	cap := nameCap * fs
	// décalage de la ligne de base vers la gauche du tracé (foot → top) ; le
	// texte s'élève à gauche de la ligne de base s'il est lu dans le sens du tracé,
	// à droite s'il est retourné.
	var off float64
	switch side {
	case "on":
		off = -cap / 2
		if flip {
			off = cap / 2
		}
	case "right":
		off = -(gap + cap)
		if flip {
			off = -gap
		}
	default: // left
		off = gap
		if flip {
			off = gap + cap
		}
	}
	// parallèle nettoyée : écart borné dans les coudes serrés, lissage sur ~2 corps,
	// bouts prolongés si le texte déborde (le tracé droit reste inchangé)
	path := geom.OffsetAlongOpts(lv.Segs, aspect, at, off, pathLen, geom.OffsetOpts{Smooth: 2 * fs, MinRadius: 2.5 * fs, MinLen: textLen * namePad})
	if len(path) < 2 {
		return nil
	}
	if flip {
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
		}
	}
	lv.NameText, lv.NamePath, lv.NameScale, lv.NameFactor = in.NameText, path, scale, factor

	// boîtes d'encombrement : une par corps de texte sur tout le chemin du nom
	// (marge comprise) — la largeur réelle des lettres peut dépasser l'estimation
	var boxes []box
	step := math.Max(fs, geom.OffsetStep)
	written := pathLen
	// longueur cumulée du chemin (largeur de photo)
	cum := make([]float64, len(path))
	for i := 1; i < len(path); i++ {
		cum[i] = cum[i-1] + math.Hypot(path[i].X-path[i-1].X, (path[i].Y-path[i-1].Y)/aspect)
	}
	mid := cum[len(cum)-1] / 2
	hw := 0.6 * fs
	for s := mid - written/2; s <= mid+written/2+1e-9; s += step {
		j := 1
		for j < len(path)-1 && cum[j] < s {
			j++
		}
		p := path[j]
		// capitales d'un côté de la ligne de base, jambages de l'autre : ±0,65 corps
		hh := 0.65 * fs
		boxes = append(boxes, box{p.X - hw, p.Y - hh*aspect, p.X + hw, p.Y + hh*aspect})
	}
	return boxes
}

// nameFlip indique s'il faut retourner un nom écrit le long d'un tronçon de
// direction ang (degrés, repère écran : -90 = vers le haut, 0 = vers la droite).
// Un nom se lit toujours du bas vers le haut : on ne retourne le chemin que
// s'il descend (le pied est plus haut que la fin du tronçon).
func nameFlip(ang float64) bool { return ang > 0 && ang < 180 }
