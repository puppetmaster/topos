package site

import (
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/puppetmaster/topos/internal/urlpolicy"
)

// MDNode est un nœud de l'arbre Markdown renvoyé à l'éditeur pour l'aperçu de
// l'introduction. C'est de la donnée, jamais du HTML : le navigateur construit
// ses éléments lui-même, à partir de la liste fermée de types ci-dessous, donc
// aucune balise ni attribut du texte saisi ne peut atteindre le DOM.
//
// Types : p, h (Level 1-6), ul, ol (Start), li, bq, al (Text : sens d'alignement, voir mdalign.go), pre (Text), hr, br, t
// (Text), em, strong, code (Text), a (Href absolu http/https/mailto, ou To pour
// un lien relatif qui n'est qu'affiché). Le HTML brut est supprimé, les images
// sont remplacées par leur texte alternatif.
type MDNode struct {
	T     string   `json:"t"`
	Text  string   `json:"x,omitempty"`
	Level int      `json:"l,omitempty"`
	Start int      `json:"s,omitempty"`
	Href  string   `json:"href,omitempty"`
	To    string   `json:"to,omitempty"`
	Kids  []MDNode `json:"c,omitempty"`
}

// maxMDDepth borne l'imbrication (listes, citations) : au-delà, le contenu est aplati en texte.
const maxMDDepth = 12

// MarkdownTree analyse src avec le MÊME analyseur que le site (goldmark, Linkify,
// politique de liens linkPolicy) et renvoie l'arbre restreint à MDNode.
func MarkdownTree(src string) []MDNode {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	return mdKids(doc, source, 0)
}

func mdKids(n ast.Node, src []byte, depth int) []MDNode {
	var out []MDNode
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		out = append(out, mdNode(c, src, depth)...)
	}
	return out
}

// plainText concatène le texte brut des descendants de n.
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.CodeSpan:
			for cc := t.FirstChild(); cc != nil; cc = cc.NextSibling() {
				if tt, ok := cc.(*ast.Text); ok {
					b.Write(tt.Segment.Value(src))
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

func mdNode(n ast.Node, src []byte, depth int) []MDNode {
	wrap := func(t string, mutate func(*MDNode)) []MDNode {
		if depth >= maxMDDepth {
			return []MDNode{{T: "t", Text: plainText(n, src)}}
		}
		m := MDNode{T: t, Kids: mdKids(n, src, depth+1)}
		if mutate != nil {
			mutate(&m)
		}
		return []MDNode{m}
	}
	switch t := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		return wrap("p", nil)
	case *ast.Heading:
		return wrap("h", func(m *MDNode) { m.Level = max(1, min(t.Level, 6)) })
	case *ast.Blockquote:
		return wrap("bq", nil)
	case *AlignNode:
		return wrap("al", func(m *MDNode) { m.Text = t.Align })
	case *ast.List:
		if t.IsOrdered() {
			return wrap("ol", func(m *MDNode) {
				if t.Start > 1 && t.Start < 100000 {
					m.Start = t.Start
				}
			})
		}
		return wrap("ul", nil)
	case *ast.ListItem:
		return wrap("li", nil)
	case *ast.ThematicBreak:
		return []MDNode{{T: "hr"}}
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		var b strings.Builder
		for i := 0; i < n.Lines().Len(); i++ {
			l := n.Lines().At(i)
			b.Write(l.Value(src))
		}
		return []MDNode{{T: "pre", Text: b.String()}}
	case *ast.Emphasis:
		if t.Level >= 2 {
			return wrap("strong", nil)
		}
		return wrap("em", nil)
	case *ast.CodeSpan:
		return []MDNode{{T: "code", Text: plainText(n, src)}}
	case *ast.Text:
		// « \* » s'affiche « * » (comme le rendu du site) : sans quoi l'éditeur montrerait les barres obliques
		out := []MDNode{{T: "t", Text: string(util.UnescapePunctuations(t.Segment.Value(src)))}}
		switch {
		case t.HardLineBreak():
			out = append(out, MDNode{T: "br"})
		case t.SoftLineBreak():
			out = append(out, MDNode{T: "t", Text: " "})
		}
		return out
	case *ast.String:
		return []MDNode{{T: "t", Text: string(t.Value)}}
	case *ast.Link:
		return wrap("a", func(m *MDNode) { setHref(m, string(t.Destination)) })
	case *ast.AutoLink:
		u := string(t.URL(src))
		if t.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(u), "mailto:") {
			u = "mailto:" + u
		}
		m := MDNode{T: "a", Kids: []MDNode{{T: "t", Text: string(t.Label(src))}}}
		setHref(&m, u)
		return []MDNode{m}
	case *ast.Image:
		return []MDNode{{T: "t", Text: plainText(n, src)}}
	}
	// HTML brut (HTMLBlock, RawHTML), blocs inconnus : supprimés.
	return nil
}

// setHref place la destination d'un lien : lien réel si c'est une URL absolue
// autorisée (http, https, mailto), simple indication sinon.
func setHref(m *MDNode, dest string) {
	u := strings.TrimSpace(dest)
	for range 3 { // références d'entités (« &colon; ») résolues comme le fait le navigateur
		d := html.UnescapeString(u)
		if d == u {
			break
		}
		u = d
	}
	switch {
	case urlpolicy.Allowed(u):
		m.Href = u
	case urlpolicy.AllowedSite(dest):
		m.To = dest
	}
}
