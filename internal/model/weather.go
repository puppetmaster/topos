package model

// FormatWeather : premier format qui connaît `weather:` (topo.yaml).
const FormatWeather = 11

// WeatherPoint : le point du site dont on demande les prévisions : sa position, à défaut le pied de la falaise, puis le
// parking ; nil sans aucun des trois.
func (s *Site) WeatherPoint() *Location {
	for _, l := range []*Location{s.Location, s.Foot, s.Parking} {
		if l != nil {
			return l
		}
	}
	return nil
}
