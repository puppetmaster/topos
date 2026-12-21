package site

import (
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/puppetmaster/topos/internal/urlpolicy"
)

// linkFilter remplace par leur texte les liens dangereux : une URL absolue doit
// être http, https ou mailto ; les liens relatifs, ancres et chemins nus sont
// conservés (urlpolicy.AllowedSite). Une image n'est gardée que locale (chemin relatif) : une image
// absolue (http, //hôte…) ferait charger un serveur tiers à chaque visite (traçage) ; son adresse est vidée.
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
		case *ast.Image:
			if !localImage(string(l.Destination)) {
				l.Destination = nil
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

// localImage : adresse d'image relative au site (ni schéma, ni « //hôte », ni « \\ »), entités décodées.
func localImage(u string) bool {
	if !urlpolicy.AllowedSite(u) {
		return false
	}
	d := strings.TrimSpace(u)
	for range 3 { // « &#58; » : décodé jusqu'à stabilité, comme urlpolicy.AllowedSite
		n := html.UnescapeString(d)
		if n == d {
			break
		}
		d = n
	}
	return !strings.Contains(u, ":") && !strings.Contains(d, ":") && !strings.HasPrefix(d, "//")
}
