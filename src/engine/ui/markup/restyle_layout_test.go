/******************************************************************************/
/* restyle_layout_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/document"
)

// Tests that a restyle lays out from the nearest layout boundary of the
// restyled element, and leaves the document as a full layout would, also
// when the new style decides whether the element is a boundary.

// restyleCSS adds classes that change the layout of a row, the list of rows
// or the scroll container.
const restyleCSS = `
	.tall { height: 80px; }
	.autoHeight { height: auto; }
	.inlineRow { display: inline-block; }
	.blockRow { display: block; }
	.padded { padding: 0 60px; }
	#scroll.narrow { width: 50%; }
	.twoColumns { display: grid; grid-template-columns: 1fr 1fr; }
`

func newRestyleScene(t *testing.T) *stylePerfScene {
	t.Helper()
	s := newStylePerfDocumentCSS(t, newStylePerfHost(t), 40, stylePerfCSS+restyleCSS)
	for range stylePerfWarmupFrames {
		s.frame()
	}
	return s
}

// documentBoxes returns where every element of the scene's document is
// laid out and how large it is.
func documentBoxes(s *stylePerfScene) []documentBox {
	boxes := make([]documentBox, len(s.doc.Elements))
	for i, elm := range s.doc.Elements {
		boxes[i] = documentBox{elm.UI.Entity().Transform.WorldPosition(), elm.UI.Layout().PixelSize()}
	}
	return boxes
}

// largestBoxChange returns the largest difference, in pixels, between the
// positions or sizes of a and b.
func largestBoxChange(a, b []documentBox) float32 {
	largest := float32(0)
	for i := range a {
		pos, size := a[i].pos.Subtract(b[i].pos), a[i].size.Subtract(b[i].size)
		for _, d := range []float32{float32(pos.X()), float32(pos.Y()), float32(size.X()), float32(size.Y())} {
			largest = max(largest, d, -d)
		}
	}
	return largest
}

// samePlaceTolerance is how far, in pixels, an element can end up from
// where it was and still count as in the same place. Laying the same
// document out again can move elements by a fraction of that, from the
// world matrices that positions are read back from.
const samePlaceTolerance = 0.01

func TestHoverLaysOutNothingOutsideTheRow(t *testing.T) {
	s := newStylePerfScene(t, 100)
	scroll, _ := s.doc.GetElementById("scroll")
	counts := countLayouts(t, scroll, s.nthOfClass("settingRow", 1), s.nthOfClass("sidebar", 0))
	before := s.row.UI.ToPanel().Color()

	s.hoverRow(1)
	s.frame()

	if after := s.row.UI.ToPanel().Color(); after.Equals(before) {
		t.Errorf("the hovered row kept its background color %v", before)
	}
	for i, name := range []string{"scroll container", "second row", "sidebar"} {
		if n := counts[i].layouts; n != 0 {
			t.Errorf("the %s was laid out %d times, want nothing outside the hovered row laid out", name, n)
		}
	}
	requireFullDocumentLayoutAgrees(t, s)
}

func TestRestyleLayoutMatchesAFullLayout(t *testing.T) {
	row := func(s *stylePerfScene) *document.Element { return s.row }
	tests := []struct {
		name    string
		target  func(s *stylePerfScene) *document.Element
		classes []string // the target's classes before the change
		added   string
	}{
		{"row grows", row, []string{"settingRow"}, "tall"},
		{"row height fits its content", row, []string{"settingRow"}, "autoHeight"},
		{"row becomes inline-block", row, []string{"settingRow"}, "inlineRow"},
		{"row becomes a block without its own formatting context", row, []string{"settingRow"}, "blockRow"},
		{"row padding grows", row, []string{"settingRow"}, "padded"},
		{"scroll container narrows", func(s *stylePerfScene) *document.Element {
			scroll, _ := s.doc.GetElementById("scroll")
			return scroll
		}, nil, "narrow"},
		{"list of rows becomes a grid", func(s *stylePerfScene) *document.Element {
			return s.nthOfClass("rows", 0)
		}, []string{"rows"}, "twoColumns"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := newRestyleScene(t)
			target := test.target(s)
			before := documentBoxes(s)

			s.doc.SetElementClasses(target, append(test.classes, test.added)...)
			s.frame()
			if largestBoxChange(before, documentBoxes(s)) < samePlaceTolerance {
				t.Fatalf("adding %q moved and resized nothing", test.added)
			}
			requireFullDocumentLayoutAgrees(t, s)

			s.doc.SetElementClasses(target, test.classes...)
			s.frame()
			requireFullDocumentLayoutAgrees(t, s)
			if d := largestBoxChange(before, documentBoxes(s)); d >= samePlaceTolerance {
				t.Errorf("removing %q left an element %v pixels from its original place or size", test.added, d)
			}
		})
	}
}
