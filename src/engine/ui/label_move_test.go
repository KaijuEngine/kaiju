/******************************************************************************/
/* label_move_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

// Tests that moving a label does not rebuild its glyphs.
//
// The test host has no fonts or renderer, so the labels have no text and get
// a stand-in glyph drawing instead (see stubGlyph). renderText would destroy
// it, which is how the tests see that a label rebuilt its glyphs.

// labelMoveScene is a headless UI with labels placed by native flow layout:
//
//	root panel (fixed 800x600)
//	└── content panel (fixed 400x500)
//	    ├── spacer (fixed width; its height moves everything below it)
//	    ├── labels × 4 (fixed 100x20, sharing one flow row)
//	    └── rows × 4 (fixed 400x24), each holding one label
type labelMoveScene struct {
	host    *engine.Host
	man     *Manager
	content *Panel
	spacer  *Panel
	labels  []*Label
	glyphs  []*rendering.TextShaderData // the stand-in glyph of each label
}

// newLabelMoveScene builds the scene with CSS line boxes or native labels.
func newLabelMoveScene(t *testing.T, css bool) *labelMoveScene {
	t.Helper()
	host := engine.NewHost("label move", nil, assets.NewMockDB(nil))
	host.Window = windowing.NewHeadless(800, 600)
	host.UIThreads().Start()
	host.Threads().Start()
	t.Cleanup(func() {
		host.UIThreads().Stop()
		host.Threads().Stop()
	})
	s := &labelMoveScene{host: host, man: &Manager{Host: host}}
	root := s.panel(nil, 800, 600)
	s.content = s.panel(root, 400, 500)
	if css {
		s.content.EnableCSSPaint()
	}
	s.spacer = s.panel(s.content, 400, 20)
	for range 4 {
		s.addLabel(s.content, css)
	}
	for range 4 {
		s.addLabel(s.panel(s.content, 400, 24), css)
	}
	for range uiPerfWarmupFrames {
		s.frame()
	}
	for _, l := range s.labels {
		s.glyphs = append(s.glyphs, stubGlyph(l))
	}
	s.frame()
	return s
}

func (s *labelMoveScene) panel(parent *Panel, width, height float32) *Panel {
	p := s.man.Add().ToPanel()
	p.Init(nil, ElementTypePanel)
	p.DontFitContent()
	p.layout.Scale(width, height)
	if parent != nil {
		parent.AddChild(p.Base())
	}
	return p
}

func (s *labelMoveScene) addLabel(parent *Panel, css bool) {
	l := s.man.Add().ToLabel()
	l.Init("")
	if css {
		l.SetBaseline(rendering.FontBaselineLineBox)
	}
	l.layout.Scale(100, 20)
	parent.AddChild(l.Base())
	s.labels = append(s.labels, l)
}

// frame runs one UI frame the way the host does (see uiPerfScene.frame).
func (s *labelMoveScene) frame() {
	s.man.update(uiPerfFrameDelta)
	s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
	s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
}

// moveSpacer resizes the spacer, moving every label down by the change.
func (s *labelMoveScene) moveSpacer(height float32) {
	s.spacer.layout.ScaleHeight(height)
	s.frame()
}

// rebuilt reports whether label i replaced its stand-in glyph.
func (s *labelMoveScene) rebuilt(i int) bool {
	ld := s.labels[i].LabelData()
	return s.glyphs[i].IsDestroyed() || len(ld.runeShaderData) != 1 || ld.runeShaderData[0] != s.glyphs[i]
}

// stubGlyph gives l one glyph drawing that follows its transform, as
// renderText does with real glyphs, and records the pixel grid it was built on.
func stubGlyph(l *Label) *rendering.TextShaderData {
	sd := &rendering.TextShaderData{ShaderDataBase: rendering.NewShaderDataBase()}
	ld := l.LabelData()
	ld.runeDrawings = append(ld.runeDrawings, rendering.Drawing{ShaderData: sd, Transform: &l.entity.Transform})
	ld.runeShaderData = append(ld.runeShaderData, sd)
	ld.gridOrigin, ld.gridSnapped = l.pixelGridOrigin()
	return sd
}

// TestFlowMovedLabelsKeepTheirGlyphs guards that labels moved by flow layout,
// on their own or with their row, keep their glyphs, that the glyph scissors
// follow the move, and that frames moving them do not allocate.
func TestFlowMovedLabelsKeepTheirGlyphs(t *testing.T) {
	s := newLabelMoveScene(t, false)
	if !s.labels[0].LabelData().gridSnapped {
		t.Fatal("native labels should use the pixel grid")
	}
	before := make([]matrix.Float, len(s.labels))
	for i, l := range s.labels {
		before[i] = l.entity.Transform.WorldPosition().Y()
	}
	s.moveSpacer(51)
	for i, l := range s.labels {
		if moved := before[i] - l.entity.Transform.WorldPosition().Y(); !matrix.ApproxTo(moved, 31, 0.01) {
			t.Errorf("label %d moved down %v pixels, want 31", i, moved)
		}
		if s.rebuilt(i) {
			t.Errorf("label %d rebuilt its glyphs after a move", i)
		}
		if got, want := s.glyphs[i].Scissor, FirstOnEntity(l.entity.Parent).selfScissor(); got != want {
			t.Errorf("label %d glyph scissor is %v after a move, want its parent's %v", i, got, want)
		}
	}
	height := float32(51)
	allocs := testing.AllocsPerRun(20, func() {
		runtime.GC()
		height = 71 - height // Alternates between 20 and 51.
		s.moveSpacer(height)
	})
	if allocs != 0 {
		t.Errorf("%v allocations per frame moving labels after a GC, want 0", allocs)
	}
}

func TestLabelGridFollowsPaintTransform(t *testing.T) {
	s := newLabelMoveScene(t, true)
	label := s.labels[0]
	before, _ := label.pixelGridOrigin()
	s.content.SetPaintTranslation(matrix.Vec2{0.25, 0})
	if origin, ok := label.pixelGridOrigin(); !ok || !matrix.Approx(origin.X()-before.X(), 0.25) {
		t.Errorf("translated label snapped at %v, original %v", origin, before)
	}
	s.content.SetPaintScale(matrix.Vec2{1.5, 1.5})
	if _, ok := label.pixelGridOrigin(); ok {
		t.Fatal("a scaled parent would stretch the device-pixel mask")
	}
}

// TestSnappedLabelsRebuildGlyphsOnlyForSubPixelMoves guards the one move that
// needs new glyphs: text snapped to the pixel grid keeps its glyphs when it
// moves by whole pixels, and rebuilds them when the move changes the
// sub-pixel phase it was snapped with.
func TestSnappedLabelsRebuildGlyphsOnlyForSubPixelMoves(t *testing.T) {
	s := newLabelMoveScene(t, true)
	if !s.labels[0].LabelData().gridSnapped {
		t.Fatal("a line-box label in a CSS-painted panel is not snapped to the pixel grid")
	}
	s.moveSpacer(51)
	for i := range s.labels {
		if s.rebuilt(i) {
			t.Errorf("label %d rebuilt its glyphs after a whole-pixel move", i)
		}
	}
	s.moveSpacer(51.5)
	for i := range s.labels {
		if !s.rebuilt(i) {
			t.Errorf("label %d kept its glyphs after a half-pixel move", i)
		}
	}
}

// TestOffsetMovedLabelsRebuildGlyphsOnlyForSubPixelMoves guards labels in a
// panel moved by its offset, which moves without layout: their glyph
// scissors follow the move, and snapped text rebuilds its glyphs only when
// the move is by a fraction of a pixel.
func TestOffsetMovedLabelsRebuildGlyphsOnlyForSubPixelMoves(t *testing.T) {
	s := newLabelMoveScene(t, true)
	s.content.layout.SetOffset(0, 3)
	s.frame()
	for i, l := range s.labels {
		if s.rebuilt(i) {
			t.Errorf("label %d rebuilt its glyphs after a whole-pixel move", i)
		}
		if got, want := s.glyphs[i].Scissor, FirstOnEntity(l.entity.Parent).selfScissor(); got != want {
			t.Errorf("label %d glyph scissor is %v after a move, want its parent's %v", i, got, want)
		}
	}
	s.content.layout.SetOffset(0, 3.5)
	s.frame()
	for i := range s.labels {
		if !s.rebuilt(i) {
			t.Errorf("label %d kept its glyphs after a half-pixel move", i)
		}
	}
}

func TestWholePixelMove(t *testing.T) {
	from := matrix.Vec2{100.25, 40.5}
	for _, tc := range []struct {
		name  string
		to    matrix.Vec2
		whole bool
	}{
		{"none", from, true},
		{"whole pixels", matrix.Vec2{131.25, 9.5}, true},
		{"float error", matrix.Vec2{131.2501, 9.4999}, true},
		{"quarter pixel", matrix.Vec2{100.5, 40.5}, false},
		{"sixty-fourth of a pixel down", matrix.Vec2{100.25, 40.515625}, false},
	} {
		if got := wholePixelMove(from, tc.to, 0); got != tc.whole {
			t.Errorf("%s: wholePixelMove(%v, %v) = %t, want %t", tc.name, from, tc.to, got, tc.whole)
		}
	}
}

// Far down a long list, a world position is a multiple of 1/64 pixel, so a
// whole-pixel scroll can look a sixty-fourth of a pixel off.
func TestWholePixelMoveFarFromTheCenter(t *testing.T) {
	from := matrix.Vec2{100.25, -200000 - 0x1p17*matrix.FloatEpsilon}
	if !wholePixelMove(from, matrix.Vec2{100.25, -199960}, 0) {
		t.Error("a whole-pixel scroll far down a list counts as a fractional move")
	}
	if wholePixelMove(from, matrix.Vec2{100.25, -199959.5}, 0) {
		t.Error("a half-pixel scroll far down a list counts as a whole-pixel move")
	}
}

// A label near the top of the window, in a container 200,000 pixels tall,
// has a position computed from values that large, so a whole-pixel scroll
// moves it by 39.984375 pixels.
func TestWholePixelMoveInsideALargeContainer(t *testing.T) {
	from, to := matrix.Vec2{341.66, 43.476562}, matrix.Vec2{341.66, 3.492188}
	if wholePixelMove(from, to, 0) {
		t.Fatal("the move is whole pixels without the containers' float error, so the test proves nothing")
	}
	// The container in this example has float32 CSS coordinates.
	positionError := matrix.Float(gridPositionSteps * 100000 * 0x1p-23)
	if !wholePixelMove(from, to, positionError) {
		t.Error("a whole-pixel scroll inside a large container counts as a fractional move")
	}
	if wholePixelMove(from, matrix.Vec2{341.66, 3.976562}, positionError) {
		t.Error("a half-pixel scroll inside a large container counts as a whole-pixel move")
	}
}
