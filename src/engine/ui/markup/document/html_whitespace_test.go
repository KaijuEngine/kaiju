package document

import (
	"strings"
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

// TestCollapseHTMLWhitespace guards that text which is already collapsed is
// returned as is, without allocating, and that everything else is collapsed
// as before: runs of HTML whitespace become one space and invalid UTF-8
// becomes U+FFFD.
func TestCollapseHTMLWhitespace(t *testing.T) {
	collapse := func(data string) string {
		var b strings.Builder
		space := false
		for _, r := range data {
			if strings.ContainsRune(" \t\r\n\f", r) {
				if !space {
					b.WriteByte(' ')
				}
				space = true
			} else {
				b.WriteRune(r)
				space = false
			}
		}
		return b.String()
	}
	for _, data := range []string{"", " ", "a", "a b", " a b ", "héllo wörld", "a  b", "a\tb", " \n a",
		"a\r\nb", "end\f", "\xff", "a \xc3", "ok \u00a0 nbsp", "a\v b"} {
		if got, want := CollapseHTMLWhitespace(data), collapse(data); got != want {
			t.Errorf("CollapseHTMLWhitespace(%q) = %q, want %q", data, got, want)
		}
	}
	collapsed := "A setting with a long name, déjà vu"
	if allocs := testing.AllocsPerRun(100, func() { CollapseHTMLWhitespace(collapsed) }); allocs != 0 {
		t.Errorf("%v allocations collapsing collapsed text, want 0", allocs)
	}
}
