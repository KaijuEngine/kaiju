//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/editor_workspace/animation_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

func init() { tests["animation-timeline"] = testAnimationTimeline }

// Exercise painted hit regions and shortcut routing on an isolated clip.
func testAnimationTimeline(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	model, err := animationdoc.New([]byte(`{"name":"Lift","duration":1,"fps":60,"tracks":[
		{"property":"position","axis":"y","keys":[{"time":0,"value":0},{"time":0.5,"value":1},{"time":1,"value":0}]}
	]}`))
	must(err)
	w := new(animation_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	w.Publish(authoring.AnimationAsset{Model: model}, nil)
	host.Updater.AddUpdate(w.Update)
	host.SetFrameRateLimit(60)
	win := host.Window
	el := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			must(fmt.Errorf("missing animation control %q", id))
		}
		return e.UI
	}
	expect := func(action string, frames ...int) {
		var got []int
		for _, tr := range model.Clip().Tracks {
			for _, key := range tr.Keys {
				got = append(got, int(math.Round(60*key.Time)))
			}
		}
		if !slices.Equal(got, frames) {
			status, _ := w.Doc.GetElementById("animationStatus")
			must(fmt.Errorf("%s: got frames %v, want %v (%s)", action, got, frames, status.InnerLabel().Text()))
		}
	}
	point := func(frame int) image.Point {
		view := el("tlCanvas")
		center, size := view.PaintModel(), view.Layout().PixelSize()
		row := max(16, int(win.ScalePixels(23)))
		left := min(int(size[0])/3, 10*row)
		x := left + int(math.Round(float64(frame)*float64(int(size[0])-row/2-left)/60))
		return image.Pt(win.Width()/2+int(center[12]-size[0]/2)+x,
			win.Height()/2-int(center[13]+size[1]/2)+row+row/2)
	}
	move := func(frame int) {
		p := point(frame)
		win.Mouse.SetPosition(float32(p.X), float32(p.Y), float32(win.Width()), float32(win.Height()))
	}
	down := func() { win.Mouse.SetDown(hid.MouseButtonLeft) }
	up := func() { win.Mouse.SetUp(hid.MouseButtonLeft) }
	// Leave time for input delivery, deferred layout and the rendered frame.
	step := 8
	then := func(f func()) {
		host.RunAfterFrames(step, f)
		step += 4
	}
	modifier := hid.KeyboardKeyLeftCtrl
	if runtime.GOOS == "darwin" {
		modifier = hid.KeyboardKeyLeftMeta
	}
	kb := &win.Keyboard
	press := func(keys ...hid.KeyboardKey) {
		then(func() {
			for _, k := range keys {
				kb.SetKeyDown(k)
			}
		})
		then(func() {
			for _, k := range slices.Backward(keys) {
				kb.SetKeyUp(k)
			}
		})
	}
	seek := func(frame string) {
		then(func() {
			field := el("frame")
			field.ToInput().SetTextWithoutEvent(frame)
			field.ExecuteEvent(ui.EventTypeSubmit)
		})
	}
	jump := func(key hid.KeyboardKey, want string) {
		then(func() { kb.SetKeyDownUp(key) })
		then(func() {
			if got := el("frame").ToInput().Text(); got != want {
				must(fmt.Errorf("navigation key %d: frame %s, want %s", key, got, want))
			}
		})
	}
	// Check the visible diamonds on both sides of a mid-gesture modifier
	// change. Looking only at the model would miss a frozen drag preview.
	checkPreview := func(duplicate bool) {
		expect("before release", 0, 30, 60)
		img, err := captureScreenshotImage(host)
		must(err)
		name := "move"
		if duplicate {
			name = "duplicate"
		}
		must(os.MkdirAll(capturePath("animation"), 0755))
		must(writeScreenshotImage(img, capturePath("animation/drag-"+name+".png")))
		diamond := func(frame int) (gold, blue, cyan int) {
			p := point(frame)
			for y := p.Y - 7; y <= p.Y+7; y++ {
				for x := p.X - 7; x <= p.X+7; x++ {
					c := img.RGBAAt(x, y)
					switch {
					case c.R > 215 && c.G > 185 && c.B < 180:
						gold++
					case c.R < 175 && c.G >= 210 && c.B >= 210:
						cyan++
					case c.R < 180 && c.G >= 145 && c.B >= 210:
						blue++
					}
				}
			}
			return
		}
		g, b, _ := diamond(30)
		target, _, ghost := diamond(42)
		if duplicate && (g+b < 8 || ghost < 5) || !duplicate && (g+b > 0 || target < 8) {
			must(fmt.Errorf("%s preview: source pixels %d, moved %d, ghost %d", name, g+b, target, ghost))
		}
	}

	then(func() { move(30) })
	then(down)
	then(up)
	then(func() { moveToPaintedCenter(host, el("tlDelete")) })
	then(down)
	then(up)
	then(func() {
		expect("toolbar Delete", 0, 60)
		w.Undo()
		expect("undo Delete", 0, 30, 60)
	})
	then(func() { move(30) })
	then(down)
	then(func() { move(42) })
	then(func() { checkPreview(false); kb.SetKeyDown(modifier) })
	then(func() { checkPreview(true); kb.SetKeyUp(modifier) })
	then(func() { checkPreview(false); kb.SetKeyDown(modifier) })
	then(up)
	then(func() {
		kb.SetKeyUp(modifier)
		expect("duplicate", 0, 30, 42, 60)
		w.Undo()
		expect("undo duplicate", 0, 30, 60)
	})

	// Cancelling a move or dropping onto an occupied frame must leave the
	// clip and undo history alone.
	then(func() { move(30) })
	then(down)
	then(func() { move(18) })
	then(func() { kb.SetKeyDownUp(hid.KeyboardKeyEscape) })
	then(up)
	then(func() {
		expect("cancel drag", 0, 30, 60)
		move(30)
	})
	then(down)
	then(func() { move(60) })
	then(up)
	then(func() {
		expect("drop on existing key", 0, 30, 60)
		if model.CanUndo() {
			must(fmt.Errorf("cancelled or invalid drag created an undo entry"))
		}
	})

	then(func() { move(30) })
	then(down)
	then(up)
	// A complete shortcut may arrive between frames.
	then(func() {
		kb.SetKeyDown(modifier)
		kb.SetKeyDownUp(hid.KeyboardKeyC)
		kb.SetKeyUp(modifier)
	})
	seek("12")
	press(modifier, hid.KeyboardKeyV)
	then(func() { expect("copy/paste", 0, 12, 30, 60) })
	press(modifier, hid.KeyboardKeyRight)
	then(func() { expect("nudge pasted key", 0, 13, 30, 60) })
	press(modifier, hid.KeyboardKeyX)
	then(func() { expect("cut", 0, 30, 60) })
	seek("24")
	press(modifier, hid.KeyboardKeyV)
	then(func() {
		expect("paste after cut", 0, 24, 30, 60)
		el("clipName").ToInput().Focus()
	})
	press(hid.KeyboardKeyDelete)
	then(func() {
		expect("Delete while editing text", 0, 24, 30, 60)
		el("clipName").ToInput().RemoveFocus()
	})
	press(hid.KeyboardKeyDelete)
	then(func() {
		expect("keyboard Delete", 0, 30, 60)
		w.Undo()
		expect("undo keyboard Delete", 0, 24, 30, 60)
	})
	jump(hid.KeyboardKeyHome, "0")
	jump(hid.KeyboardKeyPeriod, "24")
	jump(hid.KeyboardKeyEnd, "60")
	jump(hid.KeyboardKeyComma, "30")
	// Space must leave playback alone both before and during a preview.
	expectTransport := func(want string) {
		then(func() {
			button, _ := w.Doc.GetElementById("playClip")
			if got := button.InnerLabel().Text(); got != want {
				must(fmt.Errorf("transport button shows %q, want %q", got, want))
			}
		})
	}
	press(hid.KeyboardKeySpace)
	expectTransport("Play")
	press(hid.KeyboardKeyLeftShift, hid.KeyboardKeySpace)
	expectTransport("Pause")
	press(hid.KeyboardKeySpace)
	expectTransport("Pause")
	then(func() {
		kb.SetKeyDown(hid.KeyboardKeyRightShift)
		kb.SetKeyDownUp(hid.KeyboardKeySpace)
		kb.SetKeyUp(hid.KeyboardKeyRightShift)
	})
	expectTransport("Play")
	press(modifier, hid.KeyboardKeyA)
	press(hid.KeyboardKeyBackspace)
	then(func() {
		expect("select all + Backspace")
		w.Undo()
		expect("undo entire deletion", 0, 24, 30, 60)
		w.Close()
		ed.cleanup()
		fmt.Println("animation-timeline passed")
		os.Exit(0)
	})
}
