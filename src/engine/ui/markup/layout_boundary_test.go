/******************************************************************************/
/* layout_boundary_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"runtime"
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Tests that a change inside a CSS layout boundary lays out only the
// boundary's subtree, and leaves the document as a full layout would (see
// ui.UI.cssLayoutBoundary).

// layoutCounter wraps an element's stylizer to count its layouts.
type layoutCounter struct {
	*document.ElementLayoutStylizer
	layouts int
}

func (c *layoutCounter) ProcessStyle(l *ui.Layout) []error {
	c.layouts++
	return c.ElementLayoutStylizer.ProcessStyle(l)
}

// countLayouts has each element count its layouts until the test ends.
func countLayouts(t *testing.T, elms ...*document.Element) []*layoutCounter {
	t.Helper()
	counters := make([]*layoutCounter, len(elms))
	for i, elm := range elms {
		counters[i] = &layoutCounter{ElementLayoutStylizer: &elm.Stylizer}
		elm.UI.Layout().Stylizer = counters[i]
		t.Cleanup(func() { elm.UI.Layout().Stylizer = &elm.Stylizer })
	}
	return counters
}

type documentBox struct {
	pos  matrix.Vec3
	size matrix.Vec2
}

// requireFullDocumentLayoutAgrees lays out the whole document again and
// fails if any element moves or resizes.
func requireFullDocumentLayoutAgrees(t *testing.T, s *stylePerfScene) {
	t.Helper()
	boxOf := func(elm *document.Element) documentBox {
		return documentBox{elm.UI.Entity().Transform.WorldPosition(), elm.UI.Layout().PixelSize()}
	}
	before := make([]documentBox, len(s.doc.Elements))
	for i, elm := range s.doc.Elements {
		before[i] = boxOf(elm)
	}
	s.doc.Elements[0].UI.SetDirty(ui.DirtyTypeGenerated)
	s.frame()
	for i, elm := range s.doc.Elements {
		after := boxOf(elm)
		if !matrix.Vec3Approx(before[i].pos, after.pos) || !matrix.Vec2Approx(before[i].size, after.size) {
			t.Errorf("<%s class=%q>: laid out at %v size %v, a full layout puts it at %v size %v",
				elm.Data, elm.Attribute("class"), before[i].pos, before[i].size, after.pos, after.size)
		}
	}
}

// nthOfClass returns the n-th element of the scene's document with class.
func (s *stylePerfScene) nthOfClass(class string, n int) *document.Element {
	return s.doc.GetElementsByClass(class)[n]
}

// changeValue lays out the first row's value again, as new text in it would.
// The headless host cannot render text (see stylePerfScene).
func (s *stylePerfScene) changeValue(int) {
	s.nthOfClass("value", 0).UI.SetDirty(ui.DirtyTypeLayout)
}

func TestLayoutStaysInsideAFixedSizeFlexBox(t *testing.T) {
	s := newStylePerfScene(t, 100)
	scroll, _ := s.doc.GetElementById("scroll")
	counts := countLayouts(t, s.nthOfClass("control", 0), s.row, scroll,
		s.nthOfClass("sidebar", 0), s.nthOfClass("control", 1))

	s.changeValue(0)
	s.frame()

	// The first row's control is a fixed-size flex box, so its parent row
	// reads nothing that its content can change.
	if counts[0].layouts == 0 {
		t.Error("the changed value's control was not laid out")
	}
	for i, name := range []string{"row", "scroll container", "sidebar", "second row's control"} {
		if n := counts[i+1].layouts; n != 0 {
			t.Errorf("the %s was laid out %d times, want only the changed control laid out", name, n)
		}
	}
	requireFullDocumentLayoutAgrees(t, s)
}

func TestLayoutStaysInsideAScrollContainer(t *testing.T) {
	s := newStylePerfScene(t, 100)
	scroll, _ := s.doc.GetElementById("scroll")
	counts := countLayouts(t, scroll, s.nthOfClass("main", 0), s.nthOfClass("sidebar", 0))
	second := s.nthOfClass("settingRow", 1).UI.Entity().Transform.WorldPosition()

	// Hiding a row moves every row below it and shrinks the content of the
	// scroll container, whose own size depends only on the screen.
	s.row.UI.Hide()
	s.frame()

	if moved := s.nthOfClass("settingRow", 1).UI.Entity().Transform.WorldPosition().Y() - second.Y(); moved <= 0 {
		t.Errorf("the second row moved up %v pixels after the first was hidden, want it in the first row's place", moved)
	}
	if counts[0].layouts == 0 {
		t.Error("the scroll container was not laid out")
	}
	if counts[1].layouts != 0 || counts[2].layouts != 0 {
		t.Errorf("the scroll container's parent was laid out %d times and the sidebar %d times, want neither",
			counts[1].layouts, counts[2].layouts)
	}
	requireFullDocumentLayoutAgrees(t, s)
}

// baselineHTML puts a fixed-size box, a layout boundary, in an inline-block
// cell that sits on a line at the baseline of the box's last line of text.
const baselineHTML = `<!DOCTYPE html><html><body><div id="line">` +
	`<div class="cell"><div class="box"><div id="wrap"><span class="text"></span><span id="last" class="text"></span></div></div></div>` +
	`<span id="neighbor"></span></div></body></html>`

const baselineCSS = `
	body { margin: 0; }
	#line { width: 600px; }
	.cell { display: inline-block; }
	.box { width: 100px; height: 100px; overflow: hidden; }
	#wrap { width: 100%; }
	.text { display: inline-block; width: 100px; height: 20px; }
	#neighbor { display: inline-block; width: 50px; height: 10px; }`

func newBaselineScene(t *testing.T) *stylePerfScene {
	host := newStylePerfHost(t)
	man := &ui.Manager{}
	man.Init(host)
	s := &stylePerfScene{host: host, man: man, doc: DocumentFromHTMLString(man, baselineHTML, baselineCSS, nil, nil, nil)}
	for range stylePerfWarmupFrames {
		s.frame()
	}
	return s
}

func TestLayoutClimbsWhenABoundarysBaselineMoves(t *testing.T) {
	// Hiding the box's last line of text moves its baseline, and the
	// neighbor on the cell's line with it, though nothing outside the box
	// changes size. The same change laid out with the whole document must
	// give the same result.
	bounded, whole := newBaselineScene(t), newBaselineScene(t)
	neighbor, _ := bounded.doc.GetElementById("neighbor")
	before := neighbor.UI.Entity().Transform.WorldPosition().Y()
	for _, s := range []*stylePerfScene{bounded, whole} {
		last, _ := s.doc.GetElementById("last")
		last.UI.Hide()
	}
	whole.doc.Elements[0].UI.SetDirty(ui.DirtyTypeGenerated)
	bounded.frame()
	whole.frame()

	if after := neighbor.UI.Entity().Transform.WorldPosition().Y(); matrix.Approx(after, before) {
		t.Error("the neighbor did not follow the baseline of the box's new last line")
	}
	for i, elm := range bounded.doc.Elements {
		got, want := elm.UI.Entity().Transform.WorldPosition(), whole.doc.Elements[i].UI.Entity().Transform.WorldPosition()
		if !matrix.Vec3Approx(got, want) {
			t.Errorf("<%s id=%q>: laid out at %v, a layout of the whole document puts it at %v",
				elm.Data, elm.Attribute("id"), got, want)
		}
	}
}

// TestBoundedChangeFramesAllocationFree guards that frames laying out a
// change inside a layout boundary do not allocate, even when a garbage
// collection runs between them.
// TestShownFlexItemFitsTextMeasuredAfterIt shows a flex item whose text
// spans were hidden, as the editor menu bar shows its run button on the
// stage workspace. The row lays the item out before the spans measure their
// text, from the item's last preferred size; the item must still end up
// fitting them.
func TestShownFlexItemFitsTextMeasuredAfterIt(t *testing.T) {
	host := newStylePerfHost(t)
	useEditorFonts(t, host)
	man := &ui.Manager{}
	man.Init(host)
	s := &stylePerfScene{host: host, man: man, doc: DocumentFromHTMLString(man,
		`<body id="menu"><div class="bar"><span>File</span><div id="run"><span>Run</span><span id="text">Run stage</span></div></div></body>`,
		`.bar { display: flex; width: 100%; height: 38px; align-items: center; font-size: 13px; }
		.bar span { display: flex; align-items: center; height: 27px; white-space: nowrap; }
		#run { display: none; }
		.stage #run { display: flex; align-items: center; gap: 5px; margin-left: auto; padding: 0 10px; }`,
		nil, nil, nil)}
	for range stylePerfWarmupFrames {
		s.frame()
	}
	menu, _ := s.doc.GetElementById("menu")
	run, _ := s.doc.GetElementById("run")
	text, _ := s.doc.GetElementById("text")
	s.doc.SetElementClassesWithoutApply(menu, "stage")
	s.doc.ApplyStyles()
	s.frame()
	label := text.Children[0].UI.Layout().PixelSize().X()
	if label < 20 {
		t.Fatalf("the shown label measured %g wide, want its text's width", label)
	}
	// Two spans, the gap between them and the padding.
	if got := run.UI.Layout().PixelSize().X(); got < label+5+20 {
		t.Errorf("#run is %g wide, want at least %g to fit its spans", got, label+5+20)
	}
}

func TestBoundedChangeFramesAllocationFree(t *testing.T) {
	s := newStylePerfScene(t, 100)
	allocs := testing.AllocsPerRun(20, func() {
		runtime.GC()
		s.changeValue(0)
		s.frame()
	})
	if allocs != 0 {
		t.Errorf("%v allocations per frame after a GC, want 0", allocs)
	}
}

// BenchmarkStyleChangeInScrollContainer measures a frame in which one value
// inside the scroll container is laid out again, as new text in it would
// be. Its row's control is a layout boundary, so the frame lays out only the
// control, not the scroll container or the rest of the document.
func BenchmarkStyleChangeInScrollContainer(b *testing.B) {
	runStylePerfBenchmark(b, stylePerfBenchmarkRows, (*stylePerfScene).changeValue)
}
