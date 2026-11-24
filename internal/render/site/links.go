package site

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/puppetmaster/topos/internal/urlpolicy"
)

// linkFilter remplace par leur texte les liens dangereux : une URL absolue doit
// être http, https ou mailto ; les liens relatifs, ancres et chemins nus sont
// conservés (urlpolicy.AllowedSite).
type linkFilter struct{}

func (linkFilter) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	var bad []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch l := n.(type) {
		case *ast.Link:
			if !urlpolicy.AllowedSite(string(l.Destination)) {
				bad = append(bad, n)
			}
		case *ast.AutoLink:
			if l.AutoLinkType != ast.AutoLinkEmail && !urlpolicy.AllowedSite(string(l.URL(reader.Source()))) {
				bad = append(bad, n)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, n := range bad {
		parent := n.Parent()
		if parent == nil {
			continue
		}
		if al, ok := n.(*ast.AutoLink); ok {
			parent.ReplaceChild(parent, n, ast.NewString(al.Label(reader.Source())))
			continue
		}
		for c := n.FirstChild(); c != nil; c = n.FirstChild() {
			n.RemoveChild(n, c)
			parent.InsertBefore(parent, n, c)
		}
		parent.RemoveChild(parent, n)
	}
}

func linkPolicy() goldmark.Option {
	return goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(linkFilter{}, 999)))
}
