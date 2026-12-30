package model

import (
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// FormatVersion1955 : premier format qui connaît `version_1955:` (topo.yaml).
const FormatVersion1955 = 13

// HasDrawings : au moins une falaise du topo est dessinée (`schema:` d'une photo).
func (t *Topo) HasDrawings() bool {
	for _, st := range t.Sites {
		for _, s := range st.Sectors {
			for i := range s.Photos {
				if len(s.Photos[i].EffSchema()) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// SaveTopoVersion1955 écrit (on) ou retire la clé `version_1955:` de topo.yaml, en gardant le reste du fichier et ses
// commentaires. modTimeNano : date du fichier lu par le client (0 : sans contrôle) ; renvoie la nouvelle date.
func SaveTopoVersion1955(topoDir string, on bool, modTimeNano int64) (int64, error) {
	path := filepath.Join(topoDir, "topo.yaml")
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if on {
		mapSet(root, "version_1955", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}, topoKeyOrder)
		raiseFormat(root, FormatVersion1955)
	} else {
		mapDel(root, "version_1955")
	}
	return writeDocValid(path, doc, base, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}
