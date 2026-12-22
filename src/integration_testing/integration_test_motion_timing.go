//go:build editor && debug

package integration_testing

import (
	"fmt"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
	"math"
	"os"
)

func init() { tests["motion-timing"] = testMotionTiming }

// Drive the same pointer paths as an artist on a compact display. Read back
// authored source through the workspace's automation snapshot after each drag.
func testMotionTiming(h *engine.Host) {
	ed, err := newWorkspaceTestEditor(h)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	h.AssetDatabase().(*editor_embedded_content.EditorContent).Pfs = ed.ProjectFileSystem()
	w := new(motion_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	h.Updater.AddUpdate(w.Update)
	win := h.Window
	win.SetSize(960, 620)
	h.SetFrameRateLimit(60)
	type obj = map[string]any
	el := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			must(fmt.Errorf("missing control %s", id))
		}
		return e.UI
	}
	steps := 12
	then := func(fn func()) { h.RunAfterFrames(steps, fn); steps += 5 }
	state := func() obj { a, err := w.AutomationState(); must(err); return a }
	source := func() motiondoc.Document { d, err := motiondoc.Decode(state()["data"].([]byte)); must(err); return d }
	check := func(what string, ok bool) {
		if !ok {
			status, _ := w.Doc.GetElementById("motionStatus")
			must(fmt.Errorf("%s failed (%s), %s", what, status.InnerLabel().Text(), state()["data"]))
		}
	}
	then(func() {
		must(w.Publish(authoring.MotionSource{}, []byte(`{
          "version":1,"width":960,"height":540,"duration":4,"fps":60,
          "shapes":[{"id":"title","type":"text","x":480,"y":270,"text":"SIGNAL","size":62}],
          "moments":[{"id":"Impact","time":2}],
          "tracks":[
             {"id":"fade","target":"title","property":"opacity","from":0,"to":1,"start":0.5,"duration":0.5,"unit":"glyph","spread":0.25},
             {"id":"rise","target":"title","property":"y","from":320,"to":270,"duration":0.5},
             {"id":"size","target":"title","property":"size","from":52,"to":62,"duration":0.5},
             {"id":"space","target":"title","property":"tracking","from":18,"to":2,"duration":0.5}]
        }`), "", obj{"select": "title", "track": "fade"}, nil))
	})
	move := func(name string, at float64, lane int) {
		view := el("mtChart")
		size := view.Layout().PixelSize()
		row := min(int(size.Y())/4, max(16, int(win.ScalePixels(22))))
		left := min(int(size.X())/4, 8*row)
		span := int(size.X()) - row/2 - left
		center := el(name).PaintModel()
		x, y := win.Width()/2+int(center[12]), win.Height()/2-int(center[13])
		if name == "mtChart" {
			x += left - int(size.X())/2
			y += row*lane + row/2 - int(size.Y())/2
		}
		x += int(math.Round(float64(span) * at / 4))
		win.Mouse.SetPosition(float32(x), float32(y), float32(win.Width()), float32(win.Height()))
	}
	drag := func(name string, start, end float64, row int) {
		then(func() { move(name, start, row) })
		then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		then(func() { move(name, end, row) })
		then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	drag("mtChart", 1.25, 2, 3)
	then(func() {
		tr := source()["tracks"].([]any)[0].(obj)
		check("pin end", tr["endAt"] == "Impact" && tr["start"] == nil)
	})
	drag("mtChart", 2, 2.5, 1)
	then(func() {
		timing, err := source().TrackTimings(nil)
		must(err)
		check("anchored moment", timing["fade"].End() == 2.5)
	})
	drag("mtChart", -.25, -.25, 3)
	drag("mtSpreadHandle", 0, .25, 0)
	then(func() {
		timing, err := source().TrackTimings(nil)
		must(err)
		check("spread", timing["fade"].Spread == .5 && timing["fade"].End() == 2.5)
		w.Undo()
	})
	then(func() {
		timing, err := source().TrackTimings(nil)
		must(err)
		check("undo spread", timing["fade"].Spread == .25 && timing["fade"].End() == 2.5)
		move("mtChart", -.25, 3)
	})
	for range 4 {
		then(func() { win.Mouse.SetScroll(0, -1) })
	}
	then(func() {
		size := el("mtChart").Layout().PixelSize()
		row := min(int(size.Y())/4, max(16, int(win.ScalePixels(22))))
		move("mtChart", -.25, min(6, int(size.Y())/row-1))
	})
	then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	drag("mtChart", 2.75, 3, 0)
	then(func() {
		check("ruler scrub", state()["time"] == 3.0)
		img, err := captureScreenshotImage(h)
		must(err)
		must(os.MkdirAll(".cache/motion-workspace", 0755))
		must(writeScreenshotImage(img, ".cache/motion-workspace/timing.png"))
		check("scroll to last track", state()["track"] == "space")
		fmt.Println("motion-timing: anchored, retimed, spread, undone and scrolled to final lane")
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
