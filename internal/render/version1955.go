package render

import "github.com/puppetmaster/topos/internal/theme"

// Style1955 : nom du style qui montre les falaises dessinées.
const Style1955 = "1955"

// Version1955 prépare la version « 1955 » que le topo propose en plus de la sienne (version_1955 de topo.yaml) : une
// copie de rc avec ce style, à libérer par close. nil quand il n'y a rien à proposer : réglage absent, aucune falaise
// dessinée, ou topo dont le style montre déjà les dessins.
func Version1955(rc *Context) (drawn *Context, closeTheme func(), err error) {
	if !rc.Topo.Version1955 || rc.Theme.Look.Schema || !rc.Topo.HasDrawings() {
		return nil, func() {}, nil
	}
	th, err := theme.Load("", Style1955, false)
	if err != nil {
		return nil, func() {}, err
	}
	c := *rc
	c.Theme = th
	return &c, func() { _ = th.Close() }, nil
}
