package picto

import "strings"

// Dessins des pictogrammes. Une seule grammaire :
//   - panneaux (signs) : interdiction en rouge sur blanc, danger en noir sur triangle jaune, service et information
//     en blanc sur carré bleu, nature et accès en blanc sur carré vert ; un liseré blanc les détache du rocher ;
//   - terrain (arbres, blocs, échelle…) : petits dessins en aplats, sans cadre, cernés de sombre puis de blanc.
//
// Attributs de présentation seulement (ni style, ni dégradé, ni identifiant) : le même SVG sert au site, à l'éditeur
// et à Typst.

const (
	red    = "#d0021b"
	blue   = "#1558b0"
	green  = "#23743a"
	yellow = "#ffc91f"
	ink    = "#1b1b1b"
	white  = "#ffffff"
	// terrain
	line   = "#26302a" // cerne
	leaf   = "#3f8f4b"
	leafHi = "#69b25a"
	leafLo = "#2c6b3a"
	wood   = "#8a5a33"
	woodLo = "#6d4426"
	rock   = "#a9a49b"
	rockHi = "#cfcac0"
	rockLo = "#7d7870"
	steel  = "#c9d1d8"
	rope   = "#f0641e"
)

func square(col string) string {
	return `<rect x="0.6" y="0.6" width="22.8" height="22.8" rx="6" fill="` + white + `"/><rect x="1.8" y="1.8" width="20.4" height="20.4" rx="4.9" fill="` + col + `"/>`
}

func shape(d, col string) string { return `<path d="` + d + `" fill="` + col + `"/>` }

func stroke(d, col, w string) string {
	return `<path d="` + d + `" fill="none" stroke="` + col + `" stroke-width="` + w + `" stroke-linecap="round" stroke-linejoin="round"/>`
}

func disc(cx, cy, r, col string) string {
	return `<circle cx="` + cx + `" cy="` + cy + `" r="` + r + `" fill="` + col + `"/>`
}

const triD = "M12 3.4L21.4 20H2.6Z"

var warn = `<path d="` + triD + `" fill="` + white + `" stroke="` + white + `" stroke-width="4.6" stroke-linejoin="round"/>` +
	`<path d="` + triD + `" fill="` + yellow + `" stroke="` + ink + `" stroke-width="2.1" stroke-linejoin="round"/>`

// part : aplat d de couleur col, cerné de sombre, puis ses détails.
type part struct {
	d, col  string
	details string
}

func pt(d, col string, details ...string) part { return part{d, col, strings.Join(details, "")} }

// solid : aplats superposés, un seul liseré blanc autour de l'ensemble.
func solid(parts ...part) string {
	var halo, body strings.Builder
	for _, p := range parts {
		halo.WriteString(`<path d="` + p.d + `" fill="` + white + `" stroke="` + white + `" stroke-width="2.6" stroke-linejoin="round"/>`)
		body.WriteString(`<path d="` + p.d + `" fill="` + p.col + `" stroke="` + line + `" stroke-width="1" stroke-linejoin="round"/>` + p.details)
	}
	return halo.String() + body.String()
}

// wire : trait d (branche, corde, échelle) cerné de sombre et de blanc ; w : largeurs blanc, cerne, couleur.
func wire(d, col, w0, w1, w2 string) string {
	return stroke(d, white, w0) + stroke(d, line, w1) + stroke(d, col, w2)
}

// silhouette d'un grimpeur vu de dos : bras, jambes, buste, tête.
const (
	climbLimbs = "M12.4 9.2L15.6 9.4L17 5.8M12 9.2L8.8 9.6L7.4 6.6M11.2 14L14.8 14L14.4 18.2M11 14L8.8 16.4L9.4 20"
	climbBody  = "M12.2 9.4L11.2 13.8"
)

// inner : contenu SVG de chaque pictogramme.
var inner = map[string]string{
	Interdit: disc("12", "12", "11.6", white) + stroke(climbLimbs, ink, "1.7") + stroke(climbBody, ink, "3.4") + disc("12.9", "5.7", "1.8", ink) +
		stroke("M5.2 5.2L18.8 18.8", red, "2.2") + `<circle cx="12" cy="12" r="9.6" fill="none" stroke="` + red + `" stroke-width="2.4"/>`,
	Passage: disc("12", "12", "11.6", white) + disc("12", "12", "10.4", red) + `<rect x="5.2" y="10" width="13.6" height="4" rx="1" fill="` + white + `"/>`,
	Faune:   square(green) + shape("M12 7.2C13 7.2 13.6 8 13.7 9C15.8 6.8 18.8 6.6 21 9C18.8 9.2 17.6 10.2 16.6 11.6C15.7 12.9 14.6 13.5 13.4 13.8L14.8 18.2L12 16.9L9.2 18.2L10.6 13.8C9.4 13.5 8.3 12.9 7.4 11.6C6.4 10.2 5.2 9.2 3 9C5.2 6.6 8.2 6.8 10.3 9C10.4 8 11 7.2 12 7.2Z", white),
	ChutePierres: warn + shape("M5.4 18.6L9.4 11.2L10.6 13.2L9.8 15L10.8 18.6Z", ink) + shape("M11.6 8.6L13.2 9L13.4 10.6L12 11.2L10.9 10.2Z", ink) +
		shape("M13.4 12.4L15.4 12.8L15.6 14.6L13.8 15.2L12.6 13.8Z", ink) + shape("M15 16.2L17 16.4L17.4 18.2L15.4 18.7L14.2 17.6Z", ink),
	Danger:   warn + shape("M12 8C12.9 8 13.5 8.6 13.4 9.5L12.9 14.2C12.8 15.2 11.2 15.2 11.1 14.2L10.6 9.5C10.5 8.6 11.1 8 12 8Z", ink) + disc("12", "17.3", "1.35", ink),
	Instable: warn + shape("M6.6 18.7L8.2 13L11.5 9.8L10.7 12.9L12.2 15L10.9 18.7Z", ink) + shape("M12.7 18.7L14 15L12.5 12.7L13.4 9.4L15.9 12.8L17.4 18.7Z", ink),
	Info:     square(blue) + disc("12", "6.9", "1.75", white) + stroke("M10.2 10.9H12.2V17.4M10 17.5H14.4", white, "2.5"),
	Eau: square(blue) + shape("M12 4.2C14.9 8 17.4 10.8 17.4 13.9A5.4 5.4 0 0 1 6.6 13.9C6.6 10.8 9.1 8 12 4.2Z", white) +
		stroke("M9.2 14.2A2.9 2.9 0 0 0 11.6 16.8", blue, "1.3"),
	Parking: square(blue) + `<path d="M7.9 5.4H13.2A4.4 4.4 0 0 1 13.2 14.2H11V18.8H7.9ZM11 8.2V11.4H12.9A1.6 1.6 0 0 0 12.9 8.2Z" fill="` + white + `" fill-rule="evenodd"/>`,
	Acces: square(green) + disc("12.7", "5.7", "1.85", white) + stroke("M12.2 9.4L11.4 13.4", white, "3.2") +
		stroke("M11.6 13.6L13.9 15.8L14.3 19.2M11.2 13.8L9.8 16.8L7.6 19.2M12.6 9.2L14.8 11.4L16.8 11.2M11.8 9.2L9.2 10.8L8.8 13.2", white, "1.7") + stroke("M16.9 10.2L17.6 19.2", white, "1"),
	Descente: square(green) + shape("M4.6 19V9.6H8.8V12.7H12.9V15.8H17V19Z", white) + stroke("M11.4 5.6L18 10.6M18.4 6.9L18.2 10.8L14.4 11.2", white, "1.9"),
	Abri:     square(blue) + shape("M12 4.6L20 11.6H17.6V18.8H13.9V14H10.1V18.8H6.4V11.6H4Z", white),
	Bivouac:  square(blue) + shape("M12 6L20.2 18.4H3.8Z", white) + shape("M12 11.6L15.6 18.4H8.4Z", blue) + stroke("M12 6L13.4 4M12 6L10.6 4", white, "1.4"),
	Secours:  square(green) + shape("M9.7 5H14.3V9.7H19V14.3H14.3V19H9.7V14.3H5V9.7H9.7Z", white),
	Vue:      square(blue) + shape("M6.7 6.4H10V11H14V6.4H17.3L20 14.6H4Z", white) + disc("7.7", "15", "3.7", white) + disc("16.3", "15", "3.7", white) + disc("7.7", "15", "1.8", blue) + disc("16.3", "15", "1.8", blue),
	Soleil:   square(blue) + disc("12", "12", "3.8", white) + stroke("M12 4.4V5.9M12 18.1V19.6M4.4 12H5.9M18.1 12H19.6M6.6 6.6L7.7 7.7M16.3 16.3L17.4 17.4M17.4 6.6L16.3 7.7M7.7 16.3L6.6 17.4", white, "1.8"),

	Sapin: solid(pt("M10.6 18.4H13.4V22.2H10.6Z", wood), pt("M12 1.8L16.4 7.6H14.8L18.6 13H16.8L20.8 18.8H3.2L7.2 13H5.4L9.2 7.6H7.6Z", leaf,
		shape("M12 2.6L15.4 7.1H14L17.6 12.5H15.8L19.8 18.3H12.6L13.6 13H12L13 7.6H11.8Z", leafLo), stroke("M9.6 7.7L8.2 9.8M7.8 13.1L6 15.8", leafHi, "0.9"))),
	Feuillu: solid(pt("M10.8 13L10 22.2H14L13.2 13Z", wood), pt("M12 1.9C14.8 1.9 16.8 3.4 17.4 5.6C19.9 6.1 21.6 8 21.5 10.4C21.4 13.2 19.2 15.2 16.4 15.1C15.2 16.3 13.6 16.8 12 16.8S8.8 16.3 7.6 15.1C4.8 15.2 2.6 13.2 2.5 10.4C2.4 8 4.1 6.1 6.6 5.6C7.2 3.4 9.2 1.9 12 1.9Z", leaf,
		shape("M20.9 9C21.4 12.4 19.2 14.7 16.2 14.6C15 15.8 13.6 16.3 12 16.3S9 15.8 7.8 14.6C6.2 14.7 4.8 14.1 3.9 13C8.8 14.4 17.6 14.6 20.9 9Z", leafLo),
		stroke("M7.8 6.8C8.2 5 9.6 4 11.2 3.8M4.6 9.6C4.8 8.6 5.4 7.8 6.2 7.4", leafHi, "1.2"), stroke("M12 17V12.4M12 14.4L14.2 12.2", woodLo, "0.9"))),
	ArbreMort: wire("M12 21.6V8.4M12 15L7.2 10.4V6M12 12.4L16.8 8.2V3.6M12 8.4L10.2 3.2M7.2 10.4L3.6 9.4M16.8 8.2L20.4 7.4", wood, "4.8", "2.9", "1.5"),
	Buisson: solid(pt("M5.8 20.6C3.4 20.6 1.9 19 2 16.9C2.1 15.1 3.3 13.9 4.9 13.6C5 11 6.9 9.4 9.1 9.6C10.5 7.6 14 7.5 15.4 9.8C17.8 9.5 19.4 11.3 19.3 13.6C21 13.9 22.1 15.2 22 17C21.9 19.1 20.5 20.6 18.2 20.6Z", leaf,
		shape("M21.4 16.2C21.8 18.6 20.4 20.1 18.2 20.1H5.8C4.4 20.1 3.3 19.5 2.8 18.4C8.4 19.4 18 19.4 21.4 16.2Z", leafLo), stroke("M6.8 13.2C6.8 11.8 7.8 11 9 11.1M11.2 10.2C12.2 9.4 13.6 9.7 14.2 10.8", leafHi, "1.1"))),
	Herbe: solid(pt("M4.4 20.8C5 16.2 4.4 12.8 2.4 10C6 11.4 7.6 14 8.2 17C8.4 11.8 9.6 7.4 12.8 3.6C12 8.8 12.2 12.6 13 16.2C13.8 12.4 15.6 9.6 19.4 7.6C17.4 11 16.8 13.8 17 17C18 15.4 19.4 14.2 21.8 13.6C20.2 15.8 19.6 18.2 19.6 20.8Z", leafHi,
		stroke("M10.4 20.2C10 16.4 10.4 12.6 11.4 9.4M15 20.2C14.8 17 15.4 14.2 16.6 12M6.8 20.2C6.8 17.8 6.4 15.6 5.6 13.8", leafLo, "0.9"))),
	Bloc: solid(pt("M2.4 20L3.8 12.8L8.4 7L15.4 5.6L20.4 10.6L21.6 20Z", rock, shape("M8.6 7.5L15.2 6.1L13 11.6L4.6 13Z", rockHi), shape("M13.6 11.8L20 11L21 19.5H15.4Z", rockLo), stroke("M8 15.2L9.6 17L9 19.2", line, "0.7"))),
	Eboulis: solid(pt("M8.4 11.8L10.4 7.4L14.6 6.8L16.6 10.8L14.4 13.4H10Z", rock, shape("M10.7 7.9L14.3 7.3L13 10L9.6 10.8Z", rockHi)),
		pt("M1.8 20.4L3.2 15.4L7.4 13.4L10.8 16L11.2 20.4Z", rock, shape("M3.6 15.7L7.3 14L8.2 16.6L3 18Z", rockHi)),
		pt("M11.4 20.4L12.4 15.6L16.8 13.2L21 15.8L22.2 20.4Z", rock, shape("M12.9 15.9L16.7 13.8L17.4 16.8L12.4 18.2Z", rockHi), shape("M17.8 16.8L20.6 16.2L21.5 19.9H18.2Z", rockLo))),
	Grotte: solid(pt("M1.9 20.4L3.4 11.4L8 5.4L15.2 4.4L20.6 9.6L22.1 20.4Z", rock, shape("M8.2 5.9L15 4.9L13 8.6L4.2 11.8Z", rockHi), shape("M17 9.8L20.2 10L21.5 19.9H18Z", rockLo),
		shape("M6.8 20V15.8C6.8 12.2 8.8 10.2 12 10.2S17.2 12.2 17.2 15.8V20Z", ink))),
	Cairn: solid(pt("M4.2 19.2C4.2 17.4 7.6 16.6 12 16.6S19.8 17.4 19.8 19.2S16.4 21.8 12 21.8S4.2 21 4.2 19.2Z", rockLo), pt("M6.2 14.6C6.2 13 8.8 12.2 12.2 12.2S18 13 18 14.6S15.4 17 12.2 17S6.2 16.2 6.2 14.6Z", rock),
		pt("M7.8 10.6C7.8 9.2 9.4 8.4 11.8 8.4S16 9.2 16 10.6S14.4 12.6 11.8 12.6S7.8 12 7.8 10.6Z", rockHi), pt("M9.4 6.9C9.4 5.6 10.6 5 12.4 5S15.2 5.6 15.2 6.9S14.2 8.7 12.4 8.7S9.4 8.2 9.4 6.9Z", rock), pt("M10.4 3.6C10.4 2.6 11 2.1 12 2.1S13.8 2.6 13.8 3.6S13.2 5.1 12 5.1S10.4 4.6 10.4 3.6Z", rockHi)),
	Echelle: wire("M7.4 2.4V21.6M16.6 2.4V21.6M7.4 5.8H16.6M7.4 9.9H16.6M7.4 14H16.6M7.4 18.1H16.6", steel, "4.6", "2.9", "1.5"),
	Corde: wire("M12 6.4C15.4 9.4 8.6 12 12 15.2C14.2 17.3 12.6 19.6 11.6 21.8", rope, "5.4", "3.8", "2.5") +
		stroke("M11.9 8.4L13.7 7.7M11.4 10.9L13 11.7M10.2 13L11.8 12.3M11.6 16.2L13.2 15.2M12 18.8L13.7 18.6", "#8f3208", "0.8") +
		`<circle cx="12" cy="4.2" r="2.2" fill="none" stroke="` + white + `" stroke-width="3.8"/><circle cx="12" cy="4.2" r="2.2" fill="none" stroke="` + line + `" stroke-width="2.3"/><circle cx="12" cy="4.2" r="2.2" fill="none" stroke="` + steel + `" stroke-width="1"/>`,
	Grimpeur: stroke(climbLimbs+climbBody, white, "5.4") + disc("12.9", "5.5", "3.5", white) + stroke(climbLimbs, line, "2.5") + stroke("M12.4 9.2L15.6 9.4L17 5.8M12 9.2L8.8 9.6L7.4 6.6", "#e9b48c", "1.3") + stroke("M11.2 14L14.8 14L14.4 18.2M11 14L8.8 16.4L9.4 20", blue, "1.4") +
		stroke(climbBody, line, "4.4") + stroke(climbBody, red, "3.2") + disc("12.9", "5.5", "2.4", line) + disc("12.9", "5.5", "1.8", yellow),
}
