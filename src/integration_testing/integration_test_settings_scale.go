//go:build editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() {
	tests["settings-scale"] = testSettingsScale
	tests["settings-scale-4k"] = testSettingsScale
}

func testSettingsScale(host *engine.Host) {
	win := host.Window
	win.EnableScriptedInput()
	automatic := win.UIScale()
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	w := new(settings_workspace.SettingsWorkspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	get := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return e.UI
	}
	sel := get("UIScalePercent").ToSelect()
	input := get("customScalePercent").ToInput()
	if err := os.MkdirAll(".cache/settings", 0755); err != nil {
		panic(err)
	}
	check := func(percent int) {
		want := float32(percent) / 100
		if percent == 0 || rendering.HasUIScaleOverride() {
			want = automatic
		}
		if ed.settings.UIScalePercent != percent || win.UIScale() != want {
			panic(fmt.Sprintf("expected %d%%, got %d%% with scale %g", percent, ed.settings.UIScalePercent, win.UIScale()))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, fmt.Sprintf(".cache/settings/scale-%d-%d.png", win.Width(), percent)); err != nil {
			panic(err)
		}
		x, y, width, height := sel.Base().ScreenBounds()
		if x < 0 || y < 0 || x+width > float32(win.Width()) || y+height > float32(win.Height()) || width < 75*want || height < 16*want {
			panic(fmt.Sprintf("unreachable scale selector at %d%%: %g %g %g %g", percent, x, y, width, height))
		}
		if size := sel.Caption().FontSize(); size < 12*want-0.5 || size > 12*want+0.5 {
			panic(fmt.Sprintf("unexpected caption size %g at %d%%", size, percent))
		}
	}
	host.RunAfterFrames(6, func() { get("navEditor").ExecuteEvent(ui.EventTypeClick) })
	host.RunAfterFrames(12, func() {
		if sel.Name() != "Automatic" || input.Base().IsActive() {
			panic("incorrect initial scale controls")
		}
		sel.PickOptionByLabel("175%")
	})
	host.RunAfterFrames(21, func() {
		check(175)
		sel.PickOptionByLabel("Custom")
		input.SetText("160")
	})
	host.RunAfterFrames(25, func() {
		if ed.settings.UIScalePercent != 175 || !input.IsFocused() {
			panic("custom scale should wait for submission")
		}
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(34, func() {
		check(160)
		if len(w.UnsavedChanges()) != 1 {
			panic("scale change did not mark editor preferences dirty")
		}
		w.Close()
		w.RequestReload()
		w.Open()
		get("navEditor").ExecuteEvent(ui.EventTypeClick)
		sel = get("UIScalePercent").ToSelect()
		input = get("customScalePercent").ToInput()
		if sel.Name() != "Custom" || !input.Base().IsActive() || input.Text() != "160" {
			panic("reopened Settings did not restore the custom percentage")
		}
	})
	host.RunAfterFrames(37, func() {
		input.Focus()
		input.SetText("301")
		input.RemoveFocus()
	})
	host.RunAfterFrames(39, func() {
		if ed.settings.UIScalePercent != 160 || !get("scaleError").IsActive() || input.Text() != "160" {
			panic("invalid scale changed the preference or lacked feedback")
		}
		input.Focus()
		input.SetText("190")
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(44, func() {
		if ed.settings.UIScalePercent != 160 || input.Text() != "160" {
			panic("escape did not cancel the scale edit")
		}
		input.Focus()
		input.SetText("300")
		input.RemoveFocus()
	})
	host.RunAfterFrames(54, func() {
		check(300)
		moveToPaintedCenter(host, sel.Base())
	})
	host.RunAfterFrames(57, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(59, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(64, func() {
		if !sel.IsOpen() {
			panic("scaled dropdown did not respond to click")
		}
		takeScreenshotToFile(host, fmt.Sprintf(".cache/settings/scale-%d-dropdown.png", win.Width()))
		sel.PickOptionByLabel("Automatic")
	})
	host.RunAfterFrames(74, func() {
		check(0)
		if input.Base().IsActive() {
			panic("custom input remained visible")
		}
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
