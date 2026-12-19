package animation_workspace

import (
	"image"
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func newDragTest(t *testing.T) *Workspace {
	t.Helper()
	w := newTimelineTest(t)
	w.Host = &engine.Host{Window: windowing.NewHeadless(1000, 320)}
	tl := &w.timeline
	tl.canvas = timelineCanvas{left: 100, right: 1000, height: 240, top: 20, row: 20, lo: 0, hi: 2}
	tl.sel = timelineSelection{kind: "key", from: .5, to: .5, tracks: []int{0}}
	tl.drag = timelineDrag{mode: "move", active: true, start: .5, anchorTime: .5,
		anchor: image.Pt(tl.x(.5), tl.canvas.y(1)), revision: w.model.Revision()}
	return w
}

func TestCurveDragPreviewAndCopy(t *testing.T) {
	w := newDragTest(t)
	tl := &w.timeline
	tl.view = "tlCurves"
	dest := image.Pt(tl.x(1.5), tl.canvas.y(1.5))
	w.timelineDragTo(dest, false, 0)
	if v := w.sampledValue(Field{Channel: w.model.Clip().Tracks[0]}); v != 1.5 {
		t.Fatalf("inspector should sample the preview: %v", v)
	}
	if p := tl.drag.preview; p == nil || p.Sample(0, 1.5) != 1.5 || p.Sample(0, .5) == 1 {
		t.Fatalf("wrong move preview: %v", tl.drag.invalid)
	}
	modifier := hid.KeyboardKeyLeftCtrl
	if runtime.GOOS == "darwin" {
		modifier = hid.KeyboardKeyLeftMeta
	}
	w.Host.Window.Keyboard.SetKeyDown(modifier)
	w.timelineDragTo(dest, false, 0)
	if p := tl.drag.preview; p == nil || p.Sample(0, 1.5) != 1.5 || p.Sample(0, .5) != 1 {
		t.Fatalf("wrong copy preview: %v", tl.drag.invalid)
	}
	if w.model.CanUndo() || w.model.Revision() != tl.drag.revision {
		t.Fatal("preview changed document")
	}
	w.timelineDragTo(dest, true, 0)
	if tl.sel.from != 1.5 || w.model.Plan().Sample(0, 1.5) != 1.5 || len(w.model.Clip().Tracks[0].Keys) != 4 || !w.model.Undo() || w.model.CanUndo() {
		t.Fatal("copy should match the preview and undo as one edit")
	}
}

func TestDragCollisionAndCancel(t *testing.T) {
	w := newDragTest(t)
	tl := &w.timeline
	tl.sel = timelineSelection{kind: "pose", tracks: []int{0, 2}, from: .5, to: .5}
	dest := image.Pt(tl.x(1), tl.drag.anchor.Y)
	w.timelineDragTo(dest, false, 0)
	if tl.drag.invalid == nil || tl.drag.preview != nil {
		t.Fatal("moving to an occupied frame must be invalid")
	}
	dest.X = tl.x(1.5)
	w.timelineDragTo(dest, false, 0)
	if p := tl.drag.preview; p == nil || p.Sample(0, 1.5) != 1 || p.Sample(2, 1.5) != 1 || p.Sample(1, 1.5) != 0 {
		t.Fatal("pose preview should recover when moved away from a collision")
	}
	w.Host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	w.timelineDragTo(dest, true, 0)
	if w.model.CanUndo() || tl.drag.active || w.time != 0 {
		t.Fatal("Escape must restore the playhead and cancel the gesture")
	}
}

func TestDragEdgeScroll(t *testing.T) {
	w := newDragTest(t)
	tl := &w.timeline
	tl.span, tl.free = 1, true
	tl.drag.anchor.X = tl.x(tl.drag.anchorTime)
	dest := image.Pt(tl.canvas.right, tl.drag.anchor.Y)
	w.timelineDragTo(dest, false, .025)
	if tl.start <= 0 || w.time != tl.seconds(dest.X) {
		t.Fatalf("moved away from cursor while scrolling: start %f time %f", tl.start, w.time)
	}
	tl.start = 1.99
	tl.edgeScroll(dest.X, .05, 3)
	if tl.start != 2 {
		t.Fatal("scrolled past end")
	}
	tl.edgeScroll(tl.canvas.left, .05, 3)
	if tl.start >= 2 {
		t.Fatal("left edge did not pan backwards")
	}
}
