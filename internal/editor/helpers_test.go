package editor

import (
	"errors"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Aides utilisées par les seuls tests (déplacées hors du code de production).

func (s *Server) loadTopo() (*model.Topo, *theme.Theme, error) {
	if !s.standalone {
		return nil, nil, errors.New("bibliothèque : précisez le topo")
	}
	return s.loadView(s.soleView())
}

func (s *Server) invalidateLoad() { s.invalidateAll() }

func (s *Server) themeText() (theme.Text, error) {
	v := s.soleView()
	if t, ok := v.themeText(); ok {
		return t, nil
	}
	_, th, err := s.loadView(v)
	if err != nil {
		return theme.Text{}, err
	}
	v.setThemeText(th.Text)
	return th.Text, nil
}

// reloadScript : script du topo autonome (voir reloadScriptFor).
func (s *Server) reloadScript() string { return s.reloadScriptFor(s.soleKey) }
