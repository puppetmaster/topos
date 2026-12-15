package github

import (
	"encoding/json"
	"testing"
)

func TestContentsPath(t *testing.T) {
	for in, want := range map[string]string{"": "", "topo.yaml": "/topo.yaml", "topos/nord/topo.yaml": "/topos/nord/topo.yaml", "a b/é": "/a%20b/%C3%A9"} {
		if got, err := ContentsPath(in); err != nil || got != want {
			t.Errorf("%q : %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"../x", "a/../b", "/abs", "a//b", "a/", ".", "a\\b"} {
		if _, err := ContentsPath(bad); err == nil {
			t.Errorf("%q accepté", bad)
		}
	}
}

func TestDecodeContents(t *testing.T) {
	b, es, err := DecodeContents(json.RawMessage(`{"type":"file","encoding":"base64","content":"dGl0bGU6\nIFg=\n"}`))
	if err != nil || string(b) != "title: X" || es != nil {
		t.Errorf("fichier : %q %v %v", b, es, err)
	}
	b, es, err = DecodeContents(json.RawMessage(` [{"name":"topo.yaml","type":"file"},{"name":"topos","type":"dir"}]`))
	if err != nil || b != nil || len(es) != 2 || es[1].Type != "dir" {
		t.Errorf("dossier : %v %v", es, err)
	}
	if _, _, err := DecodeContents(json.RawMessage(`{"type":"symlink","target":"/etc/passwd"}`)); err == nil {
		t.Error("lien symbolique lu comme un fichier")
	}
}
