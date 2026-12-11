package document

import (
	"testing"
	"weak"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestNESInlineWhitespace(t *testing.T) {
	root := NewHTML("<div><span>A</span> \n\t <span>B</span></div>")
	div := root.FindElementsByTag("div")[0]
	if len(div.Children) != 3 || !div.Children[1].IsText() {
		t.Fatalf("inline separator discarded: %d children, want span/text/span", len(div.Children))
	}
}

func TestInlineTextTrimsFormattingContextEdges(t *testing.T) {
	root := NewHTML("<div><span> left </span><i> right </i></div>")
	doc := &Document{StandardsMode: true, domRoot: root}
	div := root.FindElementByTag("div")
	div.Stylizer.styleRules = style.Inline("display:inline-block")
	first, last := div.Children[0].Children[0], div.Children[1].Children[0]
	first.doc, last.doc = weak.Make(doc), weak.Make(doc)
	if first.LayoutText() != "left " || last.LayoutText() != "right" {
		t.Fatalf("unexpected boundary text %q / %q", first.LayoutText(), last.LayoutText())
	}
	div.Stylizer.styleRules = append(div.Stylizer.styleRules, style.Rule{Property: "white-space", Values: style.Values{{Str: "pre"}}})
	last.Data = " line\n  indented"
	if last.LayoutText() != last.Data {
		t.Fatal("preformatted text lost line breaks or indentation")
	}
}
