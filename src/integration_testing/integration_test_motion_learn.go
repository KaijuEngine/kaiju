//go:build editor && debug

package integration_testing

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

func init() { tests["motion-learn"] = testMotionLearn }

// Follow the guide in a fresh workspace without publishing any scripted
// content. Check what an attached collaborator sees before and after the drag.
func testMotionLearn(h *engine.Host) {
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
	win := h.Window
	win.SetSize(1100, 720)
	el := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		return e.UI
	}
	label := func(id string) string { e, _ := w.Doc.GetElementById(id); return e.InnerLabel().Text() }
	type obj = map[string]any
	state := func() obj { s, e := w.AutomationState(); must(e); return s }
	step := 18
	then := func(fn func()) { h.RunAfterFrames(step, fn); step += 6 }
	click := func(id string) { then(func() { el(id).ExecuteEvent(ui.EventTypeClick) }) }
	check := func(i int) {
		then(func() {
			t := state()["tutorial"].(obj)
			if t["step"] != i {
				must(fmt.Errorf("wanted lesson step %d, got %v (%s)", i, t, label("motionStatus")))
			}
		})
	}
	capture := func(id string) {
		img, err := captureScreenshotImage(h)
		must(err)
		must(os.MkdirAll(".cache/motion-workspace", 0755))
		must(writeScreenshotImage(img, ".cache/motion-workspace/"+id+".png"))
	}
	move := func(dx float32) {
		then(func() {
			pic := el("motionImage")
			m := pic.PaintModel()
			x := float32(win.Width())*.5 + float32(m[12]) + dx*float32(pic.Layout().PixelSize()[0])
			y := float32(win.Height())*.5 - float32(m[13])
			win.Mouse.SetPosition(x, y, float32(win.Width()), float32(win.Height()))
		})
	}
	// The detached menu overlaps the canvas. Hold the press across frames
	// so a canvas refresh between mouse down and up cannot go unnoticed.
	pointerClick := func(position func()) {
		h.RunAfterFrames(step, position)
		h.RunAfterFrames(step+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		h.RunAfterFrames(step+5, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		step += 9
	}
	pointerClick(func() { moveToPaintedCenter(h, el("moLearn")) })
	check(1)
	lessons := []string{"move", "type", "sync", "reuse", "review"}
	pickLesson := func(row int) {
		pointerClick(func() { moveToPaintedCenter(h, el("moLesson")) })
		pointerClick(func() {
			s := el("moLesson").ToSelect()
			if !s.IsOpen() {
				must(fmt.Errorf("lesson menu did not open for %s", lessons[row]))
			}
			x, y, width, height := s.OptionsPanel().Base().ScreenBounds()
			win.Mouse.SetPosition(x+width/2, y+height*(float32(row)+.5)/float32(len(lessons)), float32(win.Width()), float32(win.Height()))
		})
		then(func() {
			s := el("moLesson").ToSelect()
			lesson := state()["tutorial"].(obj)
			if s.IsOpen() || s.Value() != lessons[row] || lesson["lesson"] != lessons[row] || label("moGuide") != lesson["instruction"] {
				must(fmt.Errorf("click on %s left menu open=%t value=%q tutorial=%v", lessons[row], s.IsOpen(), s.Value(), lesson))
			}
		})
	}
	for _, row := range []int{1, 2, 3, 4, 1, 0} {
		pickLesson(row)
	}
	check(1)
	then(func() { el("moKind").ToSelect().PickOptionWithoutEvent(1) })
	click("addMotion")
	check(2)
	// The bottom row is over empty canvas. A click through would clear
	// the selected rectangle and restart First move at step one.
	pickLesson(4)
	pickLesson(0)
	check(2)
	then(func() { capture("learn") })
	click("moAuto")
	check(3)
	then(func() {
		f := el("motionSeconds")
		f.ToInput().SetTextWithoutEvent("1")
		f.ExecuteEvent(ui.EventTypeSubmit)
	})
	check(4)
	move(0)
	then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	move(.2)
	then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	check(5)
	then(func() {
		var src struct {
			Tracks []struct {
				Property  string
				Keyframes []struct {
					Time  float64
					Value []float64
				}
			}
		}
		must(json.Unmarshal(state()["data"].([]byte), &src))
		if len(src.Tracks) != 1 || src.Tracks[0].Property != "position" || len(src.Tracks[0].Keyframes) != 2 {
			must(fmt.Errorf("wanted two position keys, got %+v", src))
		}
		keys := src.Tracks[0].Keyframes
		if keys[0].Time != 0 || keys[1].Time != 1 || keys[0].Value[0] != 480 || math.Abs(keys[1].Value[0]-736) > 10 {
			must(fmt.Errorf("wrong keys %+v", keys))
		}
		capture("keyed")
	})
	click("goStart")
	click("motionPlay")
	check(6)
	click("motionPlay")
	click("moNextLesson")
	then(func() {
		if state()["tutorial"].(obj)["active"] != false {
			panic("guide did not finish")
		}
		w.Undo()
	})
	then(func() {
		if strings.Contains(string(state()["data"].([]byte)), "keyframes") {
			panic("undo failed")
		}
		w.Redo()
	})
	click("goStart")
	click("moOutput")
	click("moCheck")
	step += 25
	then(func() {
		capture("output-panel")
		if !strings.Contains(label("moLog"), "passed") {
			must(fmt.Errorf("validation: %s", label("moLog")))
		}
	})
	click("moRender")
	step += 32
	then(func() {
		if !strings.Contains(label("moLog"), "Wrote Motion/Frame.png") {
			must(fmt.Errorf("export: %s", label("moLog")))
		}
	})
	_, ffmpeg := exec.LookPath("ffmpeg")
	_, ffprobe := exec.LookPath("ffprobe")
	if ffmpeg == nil && ffprobe == nil {
		then(func() {
			for k, v := range map[string]string{"moFile": "Test.mp4", "moW": "480", "moH": "270", "moRate": "10", "moLength": "10", "moAt": "0.5"} {
				el(k).ToInput().SetTextWithoutEvent(v)
			}
		})
		click("moRender")
		step += 90
		then(func() {
			if !strings.Contains(label("moLog"), "Wrote Motion/Test.mp4") {
				must(fmt.Errorf("video export: %s", label("moLog")))
			}
		})
		click("moDecode")
		step += 90
		then(func() {
			if !strings.Contains(label("moLog"), "frame 6 of 10") {
				must(fmt.Errorf("decode: %s", label("moLog")))
			}
			capture("decoded")
		})
	}
	click("moReturn")
	click("moAuto")
	then(func() { el("moKind").ToSelect().PickOptionWithoutEvent(6) })
	click("addMotion")
	then(func() {
		if label("propKey7") != "commands" {
			panic("path commands missing")
		}
		s := state()
		must(w.Publish(authoring.MotionSource{}, nil, s["editorRevision"].(string), obj{"detail": "commands", "detailIndex": 2}, nil))
	})
	then(func() {
		capture("path")
		f := el("moDetailValue0")
		f.ToInput().SetTextWithoutEvent("42")
		f.ExecuteEvent(ui.EventTypeSubmit)
	})
	then(func() {
		var doc struct{ Shapes []struct{ Commands [][]any } }
		must(json.Unmarshal(state()["data"].([]byte), &doc))
		if doc.Shapes[1].Commands[1][1] != 42. {
			panic("path edit did not reach the document")
		}
	})
	then(func() { w.Shutdown(); ed.cleanup(); fmt.Println("motion-learn: passed"); os.Exit(0) })
}
