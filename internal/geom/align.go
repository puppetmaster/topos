package geom

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
)

// Calage d'une image de référence sur une photo (éditeur).
//
// Une référence est dessinée à la largeur de la photo (échelle 1), puis
// transformée par t = [dx, dy, échelle, rotation°] :
//   - échelle : multiple de « la référence ajustée à la largeur de la photo » ;
//   - rotation (degrés, sens horaire à l'écran, y vers le bas) autour du centre
//     de la référence ;
//   - dx, dy : position du coin haut-gauche de la référence mise à l'échelle,
//     avant rotation, en fraction de la largeur / hauteur de la photo.
//
// Cette fonction est portée à l'identique en JavaScript dans
// internal/editor/web/align.js ; les deux sont testées avec les mêmes vecteurs.

// ErrAlign : calage impossible (points confondus).
var ErrAlign = i18n.New("calage impossible : les deux points sont confondus")

// ReferenceToPhoto renvoie la position, en coordonnées normalisées de la photo,
// du point ref (normalisé dans l'image de référence, 0..1) pour le calage t.
// refAspect = largeur/hauteur de la référence ; photoW, photoH en pixels.
func ReferenceToPhoto(t [4]float64, photoW, photoH, refAspect float64, ref [2]float64) [2]float64 {
	h := photoW / refAspect
	s := t[2]
	th := t[3] * math.Pi / 180
	cx := t[0]*photoW + s*photoW/2
	cy := t[1]*photoH + s*h/2
	qx, qy := (ref[0]-0.5)*photoW, (ref[1]-0.5)*h
	c, sn := math.Cos(th), math.Sin(th)
	x := cx + s*(c*qx-sn*qy)
	y := cy + s*(sn*qx+c*qy)
	return [2]float64{x / photoW, y / photoH}
}

// AlignReference calcule le calage [dx, dy, échelle, rotation°] (similitude :
// translation + échelle uniforme + rotation) qui amène les points refA et refB
// de la référence (normalisés dans l'image de référence) sur photoA et photoB
// (normalisés dans la photo).
func AlignReference(refA, refB, photoA, photoB [2]float64, photoW, photoH, refAspect float64) ([4]float64, error) {
	if photoW <= 0 || photoH <= 0 || refAspect <= 0 {
		return [4]float64{}, i18n.New("dimensions invalides")
	}
	h := photoW / refAspect
	// nombres complexes : q = point de la référence relatif à son centre,
	// p = point de la photo en pixels ; p = c + m·q avec m = échelle·e^(iθ).
	qa := complex((refA[0]-0.5)*photoW, (refA[1]-0.5)*h)
	qb := complex((refB[0]-0.5)*photoW, (refB[1]-0.5)*h)
	pa := complex(photoA[0]*photoW, photoA[1]*photoH)
	pb := complex(photoB[0]*photoW, photoB[1]*photoH)
	d := qb - qa
	if real(d)*real(d)+imag(d)*imag(d) < 1e-9 || real(pb-pa)*real(pb-pa)+imag(pb-pa)*imag(pb-pa) < 1e-9 {
		return [4]float64{}, ErrAlign
	}
	m := (pb - pa) / d
	c := pa - m*qa
	s := math.Hypot(real(m), imag(m))
	rot := math.Atan2(imag(m), real(m)) * 180 / math.Pi
	return [4]float64{
		(real(c) - s*photoW/2) / photoW,
		(imag(c) - s*h/2) / photoH,
		s,
		rot,
	}, nil
}
