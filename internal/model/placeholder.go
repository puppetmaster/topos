package model

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
)

// PlaceholderPhotoFile : la photo d'exemple d'un nouveau secteur (« photo: main » de SectorTemplate),
// relative au dossier du site.
const PlaceholderPhotoFile = "images/photo.jpg"

// PlaceholderPhoto : une photo d'attente (dégradé gris-beige, 1600×1200) pour que le topo créé par
// init, new-site ou new-sector passe croquis check tel quel ; elle est à remplacer par la vraie photo.
func PlaceholderPhoto() []byte {
	const w, h = 1600, 1200
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// dégradé vertical, léger relief en bandes, pour ressembler à une paroi sans en être une
			v := 150 + 50*y/h + (x*7+y*3)%11
			img.Set(x, y, color.RGBA{uint8(v), uint8(v - 8), uint8(v - 22), 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 70}) // écriture en mémoire : pas d'erreur possible
	return b.Bytes()
}
