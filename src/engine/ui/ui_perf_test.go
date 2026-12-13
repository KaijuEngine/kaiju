/******************************************************************************/
/* ui_perf_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"fmt"
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

// Benchmarks and an allocation guard for the per-frame cost of the UI.
//
// Every case runs on the same synthetic scene, a list of rows:
//
//	root panel (fixed 1920x1080)
//	└── content panel (fixed width, height fits its rows)
//	    └── rows × N (fixed width, height fits its cells, optionally flex)
//	        └── cells × 3 (fixed 200x24)
//
// A scene with N rows has N*4+2 elements. There is no renderer, so a frame
// covers layout, input and transform work but not paint capture or GPU work.

const (
	uiPerfWindowWidth  = 1920
	uiPerfWindowHeight = 1080
	uiPerfFrameDelta   = 1.0 / 60.0
	// uiPerfWarmupFrames settles the initial layout and grows every reusable
	// buffer before anything is measured.
	uiPerfWarmupFrames = 8
)

// uiPerfBenchmarkRows are the list sizes the benchmarks run at: 1,002, 10,002
// and 100,002 elements. The benchmarks that lay out the whole list every
// frame skip the largest size.
var uiPerfBenchmarkRows = []int{250, 2500, 25000}

// uiPerfScene is a headless host with one UI manager holding a list of rows.
type uiPerfScene struct {
	host    *engine.Host
	man     *Manager
	content *Panel // Parent of every row; offsetting it moves the whole list.
	leaf    *Panel // First cell of the first row.
}

// newUIPerfScene builds a scene of rows rows, each with three cells, and runs
// it until the layout settles. When flexRows is true every row lays out its
// cells as a flex container instead of in normal flow. The host's worker
// threads are stopped when the test or benchmark ends.
func newUIPerfScene(tb testing.TB, rows int, flexRows bool) *uiPerfScene {
	tb.Helper()
	host := engine.NewHost("ui perf", nil, assets.NewMockDB(nil))
	host.Window = windowing.NewHeadless(uiPerfWindowWidth, uiPerfWindowHeight)
	host.UIThreads().Start()
	host.Threads().Start()
	tb.Cleanup(func() {
		host.UIThreads().Stop()
		host.Threads().Stop()
	})
	man := &Manager{Host: host}
	root := man.Add().ToPanel()
	root.Init(nil, ElementTypePanel)
	root.DontFitContent()
	root.layout.Scale(uiPerfWindowWidth, uiPerfWindowHeight)
	content := man.Add().ToPanel()
	content.Init(nil, ElementTypePanel)
	content.DontFitContentWidth()
	content.layout.ScaleWidth(1800)
	root.AddChild(content.Base())
	s := &uiPerfScene{host: host, man: man, content: content}
	for range rows {
		row := man.Add().ToPanel()
		row.Init(nil, ElementTypePanel)
		row.DontFitContentWidth()
		row.layout.ScaleWidth(1800)
		row.layout.SetPadding(4, 4, 4, 4)
		if flexRows {
			row.SetFlex()
		}
		content.AddChild(row.Base())
		for range 3 {
			cell := man.Add().ToPanel()
			cell.Init(nil, ElementTypePanel)
			cell.DontFitContent()
			cell.layout.Scale(200, 24)
			cell.layout.SetMargin(2, 2, 2, 2)
			row.AddChild(cell.Base())
			if s.leaf == nil {
				s.leaf = cell
			}
		}
	}
	for range uiPerfWarmupFrames {
		s.frame()
	}
	return s
}

// frame runs the CPU side of one UI frame the way the host does: the
// manager update (layout, events, element updates), then the transform work
// groups that recompute and reset dirty world matrices.
func (s *uiPerfScene) frame() {
	s.man.update(uiPerfFrameDelta)
	s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
	s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
}

// shiftContent moves the whole list down by one pixel on odd frames and back
// on even ones. Every element moves, but no element changes size.
func (s *uiPerfScene) shiftContent(frame int) {
	s.content.layout.SetOffset(0, float32(frame&1))
}

// shiftLeaf moves only the first cell right by one pixel on odd frames and
// back on even ones.
func (s *uiPerfScene) shiftLeaf(frame int) {
	s.leaf.layout.SetOffset(float32(frame&1), 0)
}

// moveCursor moves the mouse one pixel over the top of the list on odd
// frames and back on even ones, then polls the cursor the way the window
// does at the start of a frame. Nothing else changes.
func (s *uiPerfScene) moveCursor(frame int) {
	w := s.host.Window
	w.Mouse.EndUpdate() // The previous frame's motion is over.
	w.Mouse.SetPosition(100+float32(frame&1), 100, uiPerfWindowWidth, uiPerfWindowHeight)
	w.Cursor.Poll()
}

// shiftLeafAndMoveCursor moves the first cell and the mouse together.
func (s *uiPerfScene) shiftLeafAndMoveCursor(frame int) {
	s.shiftLeaf(frame)
	s.moveCursor(frame)
}

// runUIPerfBenchmark runs one sub-benchmark per scene size. change is called
// before every frame with an increasing frame number; nil means nothing
// changes between frames. With managerOnly the transform work groups are not
// flushed, which isolates the UI manager's own cost.
func runUIPerfBenchmark(b *testing.B, rowCounts []int, flexRows, managerOnly bool, change func(s *uiPerfScene, frame int)) {
	for _, rows := range rowCounts {
		b.Run(fmt.Sprintf("%d_elements", rows*4+2), func(b *testing.B) {
			s := newUIPerfScene(b, rows, flexRows)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if change != nil {
					change(s, i)
				}
				if managerOnly {
					s.man.update(uiPerfFrameDelta)
				} else {
					s.frame()
				}
			}
		})
	}
}

// BenchmarkUIIdleFrame measures a full frame in which nothing changed: the
// fixed cost of walking a settled UI.
func BenchmarkUIIdleFrame(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows, false, false, nil)
}

// BenchmarkUIIdleManagerUpdateOnly measures the same idle frame without the
// transform work groups, separating the UI manager's cost from matrix work.
func BenchmarkUIIdleManagerUpdateOnly(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows, false, true, nil)
}

// BenchmarkUIPointerMove measures a frame in which only the mouse moves, the
// most common frame while someone uses the UI. Only the elements that may be
// under the cursor, found through the hit index, re-check whether it is.
func BenchmarkUIPointerMove(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows, false, false, (*uiPerfScene).moveCursor)
}

// BenchmarkUIPositionalShift measures a frame in which the list container
// moves by one pixel, so every element's position changes but no size does.
// This is the cost of scrolling or sliding a large panel.
func BenchmarkUIPositionalShift(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows[:2], false, false, (*uiPerfScene).shiftContent)
}

// BenchmarkUIFlexPositionalShift is BenchmarkUIPositionalShift with every
// row laid out as a flex container.
func BenchmarkUIFlexPositionalShift(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows[:2], true, false, (*uiPerfScene).shiftContent)
}

// BenchmarkUISingleLeafShift measures a frame in which a single cell moves
// by one pixel and every other element is untouched. Only the cell's row is
// laid out and updated, so the cost does not grow with the list.
func BenchmarkUISingleLeafShift(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows, false, false, (*uiPerfScene).shiftLeaf)
}

// BenchmarkUISingleLeafShiftUnderMovingPointer measures a frame in which a
// single cell moves while the mouse moves, as when part of the UI animates
// under the cursor. The hit index takes the moved row's new rects without
// visiting the other elements.
func BenchmarkUISingleLeafShiftUnderMovingPointer(b *testing.B) {
	runUIPerfBenchmark(b, uiPerfBenchmarkRows, false, false, (*uiPerfScene).shiftLeafAndMoveCursor)
}

// TestUIFramesAllocationFreeAfterGC guards that steady-state UI frames do
// not allocate, even when a garbage collection runs between frames. A
// collection empties caches such as sync.Pool, so reusable working memory
// that lives in one would be reallocated on the next frame.
//
// The scene is kept small so the test stays fast, but large enough that the
// element updates and the transform work are split into several chunks
// across the worker threads.
func TestUIFramesAllocationFreeAfterGC(t *testing.T) {
	const rows = 250 // 1,002 elements.
	cases := []struct {
		name     string
		flexRows bool
		change   func(s *uiPerfScene, frame int)
		// shiftAxis is the axis along which change moves the first cell,
		// or -1 when it does not move it.
		shiftAxis int
	}{
		{"idle", false, nil, -1},
		{"pointer move", false, (*uiPerfScene).moveCursor, -1},
		{"positional shift", false, (*uiPerfScene).shiftContent, matrix.Vy},
		{"flex positional shift", true, (*uiPerfScene).shiftContent, matrix.Vy},
		{"single leaf shift", false, (*uiPerfScene).shiftLeaf, matrix.Vx},
		{"single leaf shift under a moving pointer", false, (*uiPerfScene).shiftLeafAndMoveCursor, matrix.Vx},
		// Every element moves, so each pointer move rebuilds the hit index.
		{"positional shift under a moving pointer", false, func(s *uiPerfScene, frame int) {
			s.shiftContent(frame)
			s.moveCursor(frame)
		}, matrix.Vy},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newUIPerfScene(t, rows, c.flexRows)
			frame := 0
			step := func() {
				frame++
				if c.change != nil {
					c.change(s, frame)
				}
				s.frame()
			}
			allocs := testing.AllocsPerRun(20, func() {
				runtime.GC()
				step()
			})
			if allocs != 0 {
				t.Errorf("%v allocations per frame after a GC, want 0", allocs)
			}
			if c.shiftAxis < 0 {
				return
			}
			// Make sure the frames did real layout work: the shift must have
			// moved the first cell.
			step()
			before := s.leaf.entity.Transform.WorldPosition()[c.shiftAxis]
			step()
			if after := s.leaf.entity.Transform.WorldPosition()[c.shiftAxis]; !matrix.ApproxTo(matrix.Abs(after-before), 1, 0.001) {
				t.Errorf("first cell moved from %v to %v, want a 1 pixel shift", before, after)
			}
		})
	}
}

// TestUIIdleFramesRecordNoChanges guards the change tracking that lets idle
// frames skip per-element work: once the layout has settled, a frame in which
// nothing changed must not record a change itself. A change made between
// frames must be recorded, and must settle again within a frame.
//
// uiChanges is shared by every manager, so this test must not run in
// parallel with others (tests that call t.Parallel only resume once the
// sequential tests have finished).
func TestUIIdleFramesRecordNoChanges(t *testing.T) {
	s := newUIPerfScene(t, 25, false)
	before := uiChanges.Load()
	for range 3 {
		s.frame()
	}
	if after := uiChanges.Load(); after != before {
		t.Fatalf("idle frames recorded %d changes, want 0", after-before)
	}
	s.shiftContent(1)
	if uiChanges.Load() == before {
		t.Fatal("moving the content panel recorded no change")
	}
	s.frame()
	settled := uiChanges.Load()
	s.frame()
	if after := uiChanges.Load(); after != settled {
		t.Fatalf("the frame after a shift recorded %d changes, want 0", after-settled)
	}
}

// TestHoverEventFramesAllocationFree moves the cursor onto the first cell and
// off it again every frame. Each frame queues an Enter or Exit event that the
// UI group dispatches in its late update, which reuses its request and
// hovered element buffers, so warm frames allocate nothing.
func TestHoverEventFramesAllocationFree(t *testing.T) {
	s := newUIPerfScene(t, 50, false)
	var enters, exits int
	s.leaf.Base().AddEvent(EventTypeEnter, func() { enters++ })
	s.leaf.Base().AddEvent(EventTypeExit, func() { exits++ })
	// The first cell spans x 6-206 and y 6-30 from the top left of the
	// window (row padding 4, cell margin 2); the row below starts at y 42.
	w := s.host.Window
	frame := 0
	step := func() {
		frame++
		y := float32(18)
		if frame&1 == 0 {
			y = 54
		}
		w.Mouse.EndUpdate()
		w.Mouse.SetPosition(100, y, uiPerfWindowWidth, uiPerfWindowHeight)
		w.Cursor.Poll()
		s.frame()
		s.man.Group.lateUpdate()
	}
	for range uiPerfWarmupFrames {
		step()
	}
	if enters == 0 || exits == 0 {
		t.Fatalf("cursor entered the first cell %d times and left it %d times, want both", enters, exits)
	}
	allocs := testing.AllocsPerRun(20, func() {
		runtime.GC()
		step()
	})
	if allocs != 0 {
		t.Errorf("%v allocations per frame after a GC, want 0", allocs)
	}
}
