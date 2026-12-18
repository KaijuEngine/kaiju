//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	stageui "kaijuengine.com/engine_entity_data/engine_entity_data_ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["ui-presentation"] = testPresentation }

func testPresentation(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			panic(fmt.Sprintf("presentation frame %d: %s", host.Frame(), msg))
		}
	}
	must(os.MkdirAll(".cache", 0755))
	var err error
	host.Input, err = hid.NewActionMap(hid.ActionConfig{
		{Name: "down", Bindings: []hid.Binding{{Button: "down"}}},
		{Name: "confirm", Bindings: []hid.Binding{{Button: "bottom"}}},
	})
	must(err)
	w := host.Window
	w.Gamepad.Connected(0)
	owner := engine.NewEntity(host.WorkGroup())
	cfg := stageui.UIDocumentEntityData{
		Document:    "integration_testing/html/presentation.kui",
		Data:        `{"message":"À bientôt ! Le train pour la côte arrive dans quelques minutes."}`,
		StartHidden: true, NextAction: "down", ConfirmAction: "confirm",
	}
	cfg.Init(owner, host)
	screen := stageui.Current(owner)
	check(screen != nil, "missing Stage UI")
	called := ""
	screen.OnAction.Add(func(action stageui.Action) { called = action.Name })
	p := screen
	check(!p.Document.IsActive(), "StartHidden still painted screen")
	check(p.ApplyPresentation("missing", "reveal", 0) != nil && !p.Document.IsActive(), "invalid target exposed screen")
	el := func(id string) *ui.UI {
		n, ok := screen.Document.GetElementById(id)
		check(ok, "missing "+id)
		return n.UI
	}
	msg := el("msg")
	frame := func(u *ui.UI) [2]matrix.Vec2 {
		pt := moveToPaintedCenter(host, u)
		return [2]matrix.Vec2{{float32(pt.X), float32(pt.Y)}, u.Layout().PixelSize()}
	}
	at := host.RunAfterFrames
	screenshot := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, ".cache/integration_test_presentation_"+name+".png"))
		return img
	}
	// Count white text above the buttons, separate from the warm and cool
	// portrait panels. This observes painted glyphs rather than source text.
	measure := func(name string) (int, int, int) {
		img := screenshot(name)
		white, warm, cool := 0, 0, 0
		for y := 0; y < img.Rect.Dy()*2/3; y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				c := img.RGBAAt(x, y)
				if c.R > 205 && c.G > 205 && c.B > 205 {
					white++
				}
				if c.R > 190 && c.G > 90 && c.B < 120 {
					warm++
				}
				if c.R < 150 && c.G > 170 && c.B > 180 {
					cool++
				}
			}
		}
		fmt.Println(name, white, warm, cool)
		return white, warm, cool
	}
	var box [2]matrix.Vec2
	var partial, full int
	must(p.ApplyPresentation("line", "reveal", 0))
	must(p.ApplyPresentation("face", "portrait", 0))
	at(8, func() {
		box = frame(msg)
		white, warm, cool := measure("start")
		check(white < 10 && warm > 1600 && cool < 500, "hidden line or first portrait incorrect")
		must(p.ApplyPresentation("line", "reveal", .45))
	})
	at(13, func() {
		check(box == frame(msg), "partial reveal moved the line")
		partial, _, _ = measure("partial")
		check(partial > 100, "missing partially revealed text")
		must(p.Complete("line"))
		must(p.ApplyPresentation("line", "reveal", .55))
		must(p.ApplyPresentation("face", "portrait", 1))
		w.Keyboard.SetKeyDownUp(hid.KeyboardKeyTab)
	})
	at(18, func() {
		check(box == frame(msg), "instant completion moved the line")
		n, warm, cool := measure("complete")
		full = n
		check(full > partial*3/2 && warm < 1600 && cool > 1600, "missing completion or portrait change")
		check(screen.Document.FocusedUI() == el("back"), "Tab missed first control")
		w.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
		must(p.ApplyPresentation("card", "opacity", .35))
	})
	at(23, func() {
		check(called == "review", "keyboard activation")
		n, _, _ := measure("fade")
		check(n < full/4, "opacity did not fade the group")
		must(p.ApplyPresentation("card", "opacity", 1))
		w.Gamepad.SetButtonDown(0, hid.GamepadButtonDown)
	})
	at(26, func() {
		w.Gamepad.SetButtonUp(0, hid.GamepadButtonDown)
		check(screen.Document.FocusedUI() == el("next"), "gamepad tab order")
		w.Gamepad.SetButtonDown(0, hid.GamepadButtonActionBottom)
	})
	at(30, func() {
		w.Gamepad.SetButtonUp(0, hid.GamepadButtonActionBottom)
		check(called == "next", "controller activation")
		w.SetSize(460, 680)
	})
	// A resize pauses window rendering until the platform settles. Wait for
	// presentation to resume instead of sampling a cleared swapchain.
	var settle func()
	settle = func() {
		if w.IsInLiveResize() {
			at(2, settle)
			return
		}
		at(8, func() {
			narrow := frame(msg)
			n, _, cool := measure("compact")
			check(n > 300 && cool > 1600, "compact view not rendered")
			check(narrow[0][1] > frame(el("face"))[0][1]+65, "compact breakpoint did not stack the portrait and message")
			check(narrow[0][0]+narrow[1][0]*.5 <= float32(w.Width()), "text extends past narrow viewport")
			must(p.ApplyPresentation("line", "reveal", 0))
		})
		at(15, func() {
			white, _, cool := measure("replay")
			check(white < 10 && cool > 1600, "replay did not reset the completed line")
			p.Restore()
			owner.Deactivate()
			check(!screen.Document.IsActive(), "screen active after Stage entity disabled")
			owner.Activate()
			check(screen.Document.IsActive(), "screen did not reactivate")
			host.DestroyEntity(owner)
		})
		at(23, func() {
			check(stageui.Current(owner) == nil, "screen was not released")
			fmt.Println("ui-presentation passed")
			os.Exit(0)
		})
	}
	at(38, settle)
}
