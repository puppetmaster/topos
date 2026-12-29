package model

import (
	"strings"
	"testing"
)

// weather: s'active (avec son format), reste quand on ne l'envoie pas, et disparaît du fichier désactivée.
func TestSaveTopoWeather(t *testing.T) {
	dir := topoFixture(t, "title: T\n")
	on, off := true, false
	for _, c := range []struct {
		set  *bool
		want bool
	}{{&on, true}, {nil, true}, {&off, false}} {
		if _, err := SaveTopo(dir, TopoEdit{Title: "T", CoverTitle: true, Weather: c.set}, 0); err != nil {
			t.Fatal(err)
		}
		s := readTopo(t, dir)
		if strings.Contains(s, "weather: true") != c.want {
			t.Errorf("weather attendu %v :\n%s", c.want, s)
		}
		if c.want && !strings.Contains(s, "format: 11") {
			t.Errorf("format absent :\n%s", s)
		}
	}
}
