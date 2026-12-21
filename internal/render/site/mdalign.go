package site

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Alignement d'un passage (pages des sites, introduction, descriptions) : le Markdown n'en a pas, on reprend
// les blocs « ::: » de Pandoc et markdown-it :
//
//	::: center
//	Texte centré, sur un ou plusieurs paragraphes (titres, listes… compris).
//	:::
//
// Sens : AlignWords (center, right, justify, left). Un autre mot, ou un bloc jamais fermé, reste du texte. Les
// blocs ne s'imbriquent pas (le premier « ::: » seul ferme le bloc ouvert).
// Le PDF a sa lecture (internal/mdtypst), l'éditeur la sienne (web/mdser.js) : mêmes règles.

// AlignWords : sens d'alignement reconnus après « ::: ».
var AlignWords = map[string]bool{"center": true, "right": true, "justify": true, "left": true}

// KindAlign : nœud d'un passage aligné.
var KindAlign = ast.NewNodeKind("Align")

// AlignNode : passage aligné ; ses enfants sont des blocs.
type AlignNode struct {
	ast.BaseBlock
	Align string
}

func (n *AlignNode) Kind() ast.NodeKind { return KindAlign }

func (n *AlignNode) Dump(src []byte, level int) {
	ast.DumpHelper(n, src, level, map[string]string{"Align": n.Align}, nil)
}

// alignFence : sens d'une ligne « ::: sens » (vide si ce n'en est pas une) ; close : ligne « ::: » seule.
func alignFence(line []byte) (word string, closing bool) {
	t := bytes.TrimSpace(line)
	if !bytes.HasPrefix(t, []byte(":::")) {
		return "", false
	}
	rest := bytes.TrimSpace(bytes.TrimLeft(t, ":"))
	if len(rest) == 0 {
		return "", true
	}
	if w := string(bytes.ToLower(rest)); AlignWords[w] {
		return w, false
	}
	return "", false
}

type alignParser struct{}

func (alignParser) Trigger() []byte { return []byte{':'} }

func (alignParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	if w, ind := util.IndentWidth(line, reader.LineOffset()); w > 3 || ind >= len(line) {
		return nil, parser.NoChildren
	}
	word, _ := alignFence(line)
	if word == "" || !alignClosed(reader, pc) {
		return nil, parser.NoChildren
	}
	reader.AdvanceToEOL()
	return &AlignNode{Align: word}, parser.HasChildren
}

// lastCloseKey : position (dans la source) du début de la dernière ligne « ::: » seule, calculée une fois par
// document : sans elle, chaque « ::: sens » relisait tout le reste du texte (coût quadratique, des dizaines de
// secondes pour un texte piégé de quelques centaines de Ko).
var lastCloseKey = parser.NewContextKey()

// alignClosed : une ligne « ::: » ferme plus loin le bloc (sinon « ::: center » reste du texte).
func alignClosed(reader text.Reader, pc parser.Context) bool {
	last, ok := pc.Get(lastCloseKey).(int)
	if !ok {
		last = lastAlignClose(reader.Source())
		pc.Set(lastCloseKey, last)
	}
	_, seg := reader.PeekLine()
	return last >= seg.Stop
}

// lastAlignClose : début de la dernière ligne « ::: » seule de src, -1 s'il n'y en a pas.
func lastAlignClose(src []byte) int {
	last := -1
	for start := 0; start < len(src); {
		end := len(src)
		if i := bytes.IndexByte(src[start:], '\n'); i >= 0 {
			end = start + i
		}
		if _, closing := alignFence(src[start:end]); closing {
			last = start
		}
		start = end + 1
	}
	return last
}

func (alignParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	line, _ := reader.PeekLine()
	if _, closing := alignFence(line); closing {
		reader.AdvanceToEOL()
		return parser.Close
	}
	return parser.Continue | parser.HasChildren
}

func (alignParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {}
func (alignParser) CanInterruptParagraph() bool                                { return true }
func (alignParser) CanAcceptIndentedLine() bool                                { return false }

type alignRenderer struct{}

func (alignRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindAlign, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(`<div class="md-align md-align-` + n.(*AlignNode).Align + `">` + "\n")
		} else {
			_, _ = w.WriteString("</div>\n")
		}
		return ast.WalkContinue, nil
	})
}

type alignExt struct{}

// AlignExtension ajoute les blocs « ::: sens » à goldmark (site web, arbre de l'éditeur).
var AlignExtension goldmark.Extender = alignExt{}

func (alignExt) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithBlockParsers(util.Prioritized(alignParser{}, 450)))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(alignRenderer{}, 500)))
}
