package site

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// weatherAsset, weatherCSS : script et feuille de la météo, publiés seulement quand le topo la demande (la feuille dans
// theme.css).
const (
	weatherAsset = "meteo.js"
	weatherCSS   = "meteo.css"
)

// WeatherOrigin : service de prévisions que le navigateur du visiteur interroge (assets/meteo.js). La seule origine
// extérieure du site, autorisée par la CSP des seules pages qui montrent la météo.
const WeatherOrigin = "https://api.open-meteo.com"

// WeatherView : bloc météo d'une page (model.Topo.Weather), rempli par assets/meteo.js.
type WeatherView struct {
	Lat, Lon string // position du site, arrondie au centième de degré (environ 1 km : la maille des prévisions)
	Az       string // orientations du secteur, en degrés depuis le nord, séparées par des espaces ; vide si inconnue
	Mode     string // site | sector
	Labels   string // libellés (weatherLabels), en JSON
}

var compassAzimuth = map[string]string{"n": "0", "ne": "45", "e": "90", "se": "135", "s": "180", "sw": "225", "w": "270", "nw": "315"}

// weatherLabels : textes de assets/meteo.js. {0}, {1} : valeurs.
var weatherLabels = map[string]string{
	"tomorrow":       i18n.K("Demain :"),
	"note":           i18n.K("note : {0} sur 10"),
	"great":          i18n.K("Très bonnes conditions"),
	"good":           i18n.K("Bonnes conditions"),
	"fair":           i18n.K("Conditions moyennes"),
	"bad":            i18n.K("Mauvaises conditions"),
	"wet":            i18n.K("Rocher sans doute mouillé"),
	"storm":          i18n.K("Orage annoncé : ne grimpez pas"),
	"dry_at":         i18n.K("rocher sans doute sec vers {0}"),
	"wet_long":       i18n.K("pas sec avant demain"),
	"best":           i18n.K("au mieux de {0} à {1}"),
	"wind":           i18n.K("vent {0} km/h"),
	"points":         i18n.K("N NE E SE S SO O NO"),
	"sky_clear":      i18n.K("ciel dégagé"),
	"sky_part":       i18n.K("éclaircies"),
	"sky_cloud":      i18n.K("ciel couvert"),
	"sky_fog":        i18n.K("brouillard"),
	"sky_rain":       i18n.K("pluie"),
	"sky_snow":       i18n.K("neige"),
	"sky_storm":      i18n.K("orage"),
	"rock":           i18n.K("Rocher"),
	"grip":           i18n.K("Adhérence"),
	"comfort":        i18n.K("Confort"),
	"sky":            i18n.K("Temps"),
	"rain_none":      i18n.K("pas de pluie depuis une semaine"),
	"rain_today":     i18n.K("pluie aujourd'hui ({0} mm)"),
	"rain_yesterday": i18n.K("dernière pluie hier ({0} mm)"),
	"rain_days":      i18n.K("dernière pluie il y a {0} jours ({1} mm)"),
	"hum":            i18n.K("humidité de l'air {0} %"),
	"condense":       i18n.K("condensation possible sur le rocher"),
	"felt":           i18n.K("ressenti {0}"),
	"prob":           i18n.K("risque de pluie {0} %"),
	"no_rain":        i18n.K("pas de pluie prévue"),
	"curve":          i18n.K("Températures de la journée, pluie et meilleur moment"),
	"received":       i18n.K("reçu à {0}."),
	"estimate":       i18n.K("La note est une estimation : jugez sur place."),
	"sun":            i18n.K("Paroi au soleil {0}"),
	"range":          i18n.K("de {0} à {1}"),
	"and":            i18n.K(" et "),
	"shade":          i18n.K("Paroi à l'ombre toute la journée"),
	"sun_hint":       i18n.K("D'après son orientation, sans compter les arbres ni le relief."),
}

// setWeather pose le bloc météo de la page p : page d'un site (ou accueil d'un topo à un seul site) et page d'un secteur,
// si le topo le demande et si le site a une position (à défaut, son pied de falaise ou son parking).
func setWeather(p *Page) {
	p.Weather = nil
	if !p.Topo.Weather {
		return
	}
	var st *model.Site
	v := &WeatherView{Mode: "site"}
	switch p.Body {
	case "home":
		if len(p.Topo.Sites) == 1 && !p.Multi {
			st = p.Topo.Sites[0]
		}
	case "site", "sector":
		for _, s := range p.Topo.Sites {
			if p.Site != nil && s.Slug == p.Site.Slug || len(p.Topo.Sites) == 1 {
				st = s
			}
		}
	}
	if st == nil {
		return
	}
	loc := st.WeatherPoint()
	if loc == nil {
		return
	}
	if p.Body == "sector" && p.Sector != nil {
		v.Mode = "sector"
		var az []string
		for _, d := range parseOrientation(p.Sector.Orientation) {
			az = append(az, compassAzimuth[d])
		}
		v.Az = strings.Join(az, " ")
	}
	v.Lat, v.Lon = strconv.FormatFloat(loc.Lat, 'f', 2, 64), strconv.FormatFloat(loc.Lon, 'f', 2, 64)
	b, err := json.Marshal(render.Labels(weatherLabels, p.Lang))
	if err != nil {
		return // des chaînes seulement : n'arrive pas
	}
	v.Labels = string(b)
	p.Weather = v
}
