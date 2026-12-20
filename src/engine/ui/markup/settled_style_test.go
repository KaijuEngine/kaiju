/******************************************************************************/
/* settled_style_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Tests for skipping layout-independent declarations on layout passes that
// apply the style an element already applied in full. Each test writes probe
// values into the panel state these declarations set, lays the element out
// again and checks whether the declarations overwrote the probes.

const settledBoxCSS = `.box { width: 50px; height: 20px; margin-left: 3px; padding: 2px; background-color: #0000ff; border: 1px solid #ff0000; border-radius: 4px; }
.wide { margin-right: 1px; }
.box:hover { background-color: #00ff00; }`

var settledProbeColor = matrix.NewColor(1, 0, 1, 1)

// newSettledStyleScene lays out html styled by css until it settles. html
// must hold an element with the id box.
func newSettledStyleScene(t *testing.T, html, css string) (*stylePerfScene, *document.Element) {
	t.Helper()
	host := newStylePerfHost(t)
	man := &ui.Manager{}
	man.Init(host)
	s := &stylePerfScene{host: host, man: man, doc: DocumentFromHTMLString(man, html, css, nil, nil, nil)}
	box, ok := s.doc.GetElementById("box")
	if !ok {
		t.Fatal("the document has no #box element")
	}
	for range stylePerfWarmupFrames {
		s.frame()
	}
	return s, box
}

// probe overwrites the background color, padding and margin that box's
// declarations set.
func probe(box *document.Element) {
	box.UIPanel.SetColor(settledProbeColor)
	box.UI.Layout().SetPadding(0, 0, 0, 0)
	box.UI.Layout().SetMargin(0, 0, 0, 0)
}

// relayout runs a frame that lays box out again.
func (s *stylePerfScene) relayout(box *document.Element) {
	box.UI.SetDirty(ui.DirtyTypeLayout)
	s.frame()
}

// expectReapplied reports an error unless box's background color and padding
// are the ones its declarations set, with lengths scaled by scale.
func expectReapplied(t *testing.T, box *document.Element, scale float32) {
	t.Helper()
	if got := box.UIPanel.Color(); !got.Equals(matrix.NewColor(0, 0, 1, 1)) {
		t.Errorf("background color = %v, want it re-applied", got)
	}
	if got := box.UI.Layout().Padding(); got != matrix.NewVec4(2, 2, 2, 2).Scale(matrix.Float(scale)) {
		t.Errorf("padding = %v, want it re-applied at scale %g", got, scale)
	}
}

func TestLayoutSkipsSettledDeclarations(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`, settledBoxCSS)
	probe(box)
	s.relayout(box)
	if got := box.UI.Layout().Margin(); got.X() != 3 {
		t.Fatalf("margin = %v, the element was not laid out again", got)
	}
	if !box.UIPanel.Color().Equals(settledProbeColor) || box.UI.Layout().Padding() != (matrix.Vec4{}) {
		t.Fatal("a layout pass re-applied layout-independent declarations of a settled style")
	}
}

func TestSettledDeclarationsReappliedAfterUIScaleChange(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`, settledBoxCSS)
	scale := rendering.UIScale
	t.Cleanup(func() { rendering.UIScale = scale })
	rendering.UIScale = 2 * scale
	probe(box)
	s.relayout(box)
	expectReapplied(t, box, 2*scale)
	if got := box.UIPanel.BorderSize(); got != matrix.NewVec4(2, 2, 2, 2).Scale(matrix.Float(scale)) {
		t.Errorf("border width = %v, want it resolved at the new scale", got)
	}
}

func TestSettledDeclarationsReappliedAfterClassChange(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`, settledBoxCSS)
	probe(box)
	s.doc.SetElementClasses(box, "box", "wide")
	s.relayout(box)
	expectReapplied(t, box, 1)
}

func TestSettledDeclarationsReappliedAfterPaintRestyle(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`, settledBoxCSS)
	box.UI.ExecuteEvent(ui.EventTypeEnter)
	s.frame()
	box.UI.ExecuteEvent(ui.EventTypeExit)
	s.frame()
	probe(box)
	s.relayout(box)
	expectReapplied(t, box, 1)
}

func TestSettledDeclarationsReappliedForControls(t *testing.T) {
	// Controls set their own paint and padding.
	s, box := newSettledStyleScene(t, `<select id="box" class="box"></select>`, settledBoxCSS)
	probe(box)
	s.relayout(box)
	expectReapplied(t, box, 1)
}

func TestSettledDeclarationsReappliedWhileTraced(t *testing.T) {
	// A trace reports every declaration applied by every pass.
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`, settledBoxCSS)
	s.doc.StyleTrace = func(style.Rule, error) {}
	probe(box)
	s.relayout(box)
	expectReapplied(t, box, 1)
}

func TestSettledDeclarationsReappliedWhileAnimated(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`,
		settledBoxCSS+`.box { transition: background-color 1s; }`)
	box.UI.ExecuteEvent(ui.EventTypeEnter) // starts a transition
	s.frame()
	// The transition writes the background color; padding must still be
	// applied on every pass while the element is animated.
	for range 2 {
		probe(box)
		s.relayout(box)
		if got := box.UI.Layout().Padding(); got != matrix.NewVec4(2, 2, 2, 2) {
			t.Fatalf("padding = %v, want it re-applied", got)
		}
	}
}

// TestRelativeDeclarationsReapplied checks that values resolved against the
// element's font, its container or the viewport are applied on every layout
// pass.
func TestRelativeDeclarationsReapplied(t *testing.T) {
	for _, padding := range []string{"1em", "10%", "2vw", "calc(1px + 1px)"} {
		t.Run(padding, func(t *testing.T) {
			s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`,
				`.box { width: 50px; height: 20px; padding: `+padding+`; }`)
			probe(box)
			s.relayout(box)
			if box.UI.Layout().Padding() == (matrix.Vec4{}) {
				t.Errorf("padding %s was not re-applied", padding)
			}
		})
	}
}

// TestVariableDeclarationsFollowVariables checks that a declaration using a
// variable follows the variable: the cascade substitutes it, so a new value
// gives the element other rules.
func TestVariableDeclarationsFollowVariables(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="outer" class="outer"><div id="box" class="box"></div></div>`,
		`.outer { --pad: 2px; } .outer.big { --pad: 6px; } .box { width: 50px; height: 20px; padding: var(--pad); }`)
	outer, _ := s.doc.GetElementById("outer")
	s.doc.SetElementClasses(outer, "outer", "big")
	s.frame()
	if got := box.UI.Layout().Padding(); got != matrix.NewVec4(6, 6, 6, 6) {
		t.Fatalf("padding = %v, want the new variable value", got)
	}
}

// TestFamilyWithRelativeDeclarationReapplied checks that a family of
// properties is skipped only if all of its declarations can be: a border
// width in em units keeps the background color applied on every pass, while
// padding, another family, is still skipped.
func TestFamilyWithRelativeDeclarationReapplied(t *testing.T) {
	s, box := newSettledStyleScene(t, `<div id="box" class="box"></div>`,
		settledBoxCSS+`.box { border-top-width: .1em; }`)
	probe(box)
	s.relayout(box)
	if got := box.UIPanel.Color(); !got.Equals(matrix.NewColor(0, 0, 1, 1)) {
		t.Errorf("background color = %v, want it re-applied", got)
	}
	if got := box.UI.Layout().Padding(); got != (matrix.Vec4{}) {
		t.Errorf("padding = %v, want it skipped", got)
	}
}
