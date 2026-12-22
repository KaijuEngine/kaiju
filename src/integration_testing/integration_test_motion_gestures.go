//go:build editor && debug

package integration_testing

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

func init() { tests["motion-gestures"] = testMotionGestures }

// Exercise the real canvas transform, mouse capture and GPU ghost, including
// preview isolation from automation and one undo entry per completed gesture.
func testMotionGestures(h *engine.Host) {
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
	w := new(motion_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	h.SetFrameRateLimit(60)
	h.Updater.AddUpdate(w.Update)
	source := []byte(`{"version":1,"width":640,"height":360,"duration":4,"shapes":[
   {"id":"beacon","type":"circle","x":320,"y":180,"radius":28,"fill":"#32E497"},
   {"id":"label","type":"text","x":320,"y":64,"size":22,"text":"SIGNAL"}]}`)
	must(w.Publish(authoring.MotionSource{}, source, "", map[string]any{"snap": false}, nil))
	el := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			must(fmt.Errorf("missing %s", id))
		}
		return e.UI
	}
	state := func() map[string]any { a, err := w.AutomationState(); must(err); return a }
	check := func(action string, x float64, want ...float64) {
		var d struct {
			Shapes []struct{ X float64 }
			Tracks []struct{ From, To []float64 }
		}
		must(json.Unmarshal(state()["data"].([]byte), &d))
		ok := math.Abs(d.Shapes[0].X-x) < 1 && len(d.Tracks) == len(want)/2
		if ok && len(want) == 2 {
			ok = math.Abs(d.Tracks[0].From[0]-want[0]) < 1 && math.Abs(d.Tracks[0].To[0]-want[1]) < 1
		}
		if !ok {
			status, _ := w.Doc.GetElementById("motionStatus")
			must(fmt.Errorf("motion-gestures %s: got %+v, expected X=%g track=%v (%s)", action, d, x, want, status.InnerLabel().Text()))
		}
	}
	win := h.Window
	point := func(x float32) (float32, float32) {
		img := el("motionImage")
		m, size := img.PaintModel(), img.Layout().PixelSize()
		return float32(win.Width())*.5 + float32(m[12]) + (x/640-.5)*float32(size[0]), float32(win.Height())*.5 - float32(m[13])
	}
	step := 14
	then := func(fn func()) { h.RunAfterFrames(step, fn); step += 6 }
	move := func(x float32) {
		then(func() { a, b := point(x); win.Mouse.SetPosition(a, b, float32(win.Width()), float32(win.Height())) })
	}
	down := func() { win.Mouse.SetDown(hid.MouseButtonLeft) }
	up := func() { win.Mouse.SetUp(hid.MouseButtonLeft) }
	click := func(id string) { then(func() { el(id).ExecuteEvent(ui.EventTypeClick) }) }
	click("modeenter")
	move(320)
	then(down)
	move(160)
	then(func() {
		check("uncommitted pull", 320)
		img, err := captureScreenshotImage(h)
		must(err)
		if dir := os.Getenv("KAIJU_MOTION_OUTPUT"); dir != "" {
			must(writeScreenshotImage(img, filepath.Join(dir, "motion-gestures.png")))
		}
		for _, x := range []float32{160, 320} {
			a, b := point(x)
			p := img.RGBAAt(int(a), int(b)+3)
			if p.G < 75 || int(p.G)-int(p.R) < 35 {
				must(fmt.Errorf("motion-gestures: missing preview at x=%g (%g,%g), got %v", x, a, b, p))
			}
		}
	})
	then(up)
	then(func() {
		check("pull", 320, 160, 320)
		input := el("motionFrame")
		input.ToInput().SetTextWithoutEvent("0")
		input.ExecuteEvent(ui.EventTypeSubmit)
	})
	click("modemotion")
	move(160)
	then(down)
	move(120)
	then(up)
	then(func() { check("first key", 320, 120, 320) })
	click("modedesign")
	move(120)
	then(down)
	move(200)
	then(up)
	then(func() { check("design translation", 400, 200, 400); w.Undo() })
	then(func() { check("undo", 320, 120, 320) })
	click("modemotion")
	move(120)
	then(down)
	move(190)
	then(func() { w.Close(); up(); check("cancel on close", 320, 120, 320) })
	then(func() { w.Shutdown(); ed.cleanup(); fmt.Println("motion-gestures: passed"); os.Exit(0) })
}
