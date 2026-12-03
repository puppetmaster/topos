package editor

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"

	"github.com/puppetmaster/topos/internal/render/site"
)

// TestMdSerRoundTrip : l'éditeur visuel réécrit le Markdown (web/mdser.js) sans rien perdre. Chaque texte est
// analysé par le site (site.MarkdownTree), réécrit par mdser.js, puis ré-analysé : les deux arbres sont égaux.
func TestMdSerRoundTrip(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node absent : éditeur visuel non vérifié")
	}
	texts := []string{
		"Un **mot** fort et un *mot* penché, du `code`.",
		"## Les débuts\n\n**1986** : Jean-Luc ouvre les premières voies (« Marsupilami », « Un chien vaut mieux… »).\nSuite sur la ligne d'après.",
		"### Sous-titre\n\n- un\n- deux avec **gras**\n- trois\n\n1. premier\n2. second",
		"5. commence à cinq\n6. puis six",
		"> Une citation\n> sur deux lignes\n\nAprès.",
		"Un lien [vers le blog](http://foudegrimpe.canalblog.com) et http://exemple.org nu.",
		"Une ligne\\\nforcée, puis du texte avec * étoile, _souligné_ et [crochets].",
		"---\n\nAprès le séparateur.\n\n```\ncode\n  indenté\n```",
		"- liste\n  - imbriquée\n  - encore\n- fin",
		"Ce document est une remise en forme par **JeanJean21**.\n\n---\n\nLes originaux sont disponibles sur son blog : http://foudegrimpe.canalblog.com",
		"1986 : une date en début de ligne. # pas un titre",
		"::: center\n## Titre centré\n\nTexte **centré**.\n:::\n\nAprès, normal.",
		"::: right\n*Signé : le club*\n:::",
		"::: justify\n- un\n- deux\n:::",
	}
	var trees [][]site.MDNode
	for _, s := range texts {
		trees = append(trees, site.MarkdownTree(s))
	}
	in, _ := json.Marshal(trees)
	cmd := exec.Command(node, "testdata/mdser_test.js")
	cmd.Stdin = bytes.NewReader(in)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s", err, errb.String())
	}
	var mds []string
	if err := json.Unmarshal(out.Bytes(), &mds); err != nil {
		t.Fatalf("%v : %s", err, out.String())
	}
	for i, md := range mds {
		got := site.MarkdownTree(md)
		if !reflect.DeepEqual(norm(got), norm(trees[i])) {
			a, _ := json.Marshal(trees[i])
			b, _ := json.Marshal(got)
			t.Errorf("texte %d : aller-retour différent\nsource : %q\nréécrit : %q\navant : %s\naprès : %s", i, texts[i], md, a, b)
		}
		if again := site.MarkdownTree(md); !reflect.DeepEqual(norm(again), norm(got)) {
			t.Errorf("texte %d : réécriture instable", i)
		}
	}
}

// norm fusionne les textes voisins et ramène les sauts de ligne doux à une espace : seule compte la forme.
func norm(ns []site.MDNode) []site.MDNode {
	var out []site.MDNode
	for _, n := range ns {
		n.Kids = norm(n.Kids)
		if n.T == "t" && len(out) > 0 && out[len(out)-1].T == "t" {
			out[len(out)-1].Text += n.Text
			continue
		}
		out = append(out, n)
	}
	for i := range out {
		if out[i].T == "t" {
			out[i].Text = collapse(out[i].Text)
		}
	}
	return out
}

func collapse(s string) string {
	var b bytes.Buffer
	sp := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' {
			if !sp {
				b.WriteByte(' ')
			}
			sp = true
			continue
		}
		sp = false
		b.WriteRune(r)
	}
	return b.String()
}
