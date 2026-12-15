//go:build debug && editor

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["ui-design"] = integrationUIDesign }

// Run against the same temporary project as the live automation test. Drive
// the actual canvas pointer path and inspect the document the game will read.
func integrationUIDesign(host *engine.Host) {
	root := automationEditorFixture()
	studio, _, cleanup, err := editor.IntegrationUIStudio(host, root)
	if err != nil {
		panic(err)
	}
	deadline := time.Now().Add(90 * time.Second)
	element := func(id string) *document.Element {
		e, ok := studio.Doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return e
	}
	status := func() string { return element("status").InnerLabel().Text() }
	source := func() string {
		s, err := studio.StudioSnapshot()
		if err != nil {
			panic(err)
		}
		return s.Document.Source()
	}
	var steps []func() bool
	do := func(fn func()) { steps = append(steps, func() bool { fn(); return true }) }
	wait := func(prefix string) { steps = append(steps, func() bool { return strings.HasPrefix(status(), prefix) }) }
	click := func(id string) {
		do(func() {
			e := element(id)
			if !e.UI.IsActive() {
				panic("inactive " + id)
			}
			e.UI.ExecuteEvent(ui.EventTypeClick)
		})
	}
	shot := func(name string) {
		do(func() {
			dir := os.Getenv("KAIJU_UI_STUDIO_SHOTS")
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			area := img.Bounds()
			if name != "source" {
				area = elementBoundsRectangle(host, area, element("frame").UI)
			}
			if countSaturatedPixels(img, area) < 200 {
				panic("blank editor at " + name)
			}
			if dir != "" {
				if err := writeScreenshotImage(img, filepath.Join(dir, name+".png")); err != nil {
					panic(err)
				}
			}
		})
	}
	pointer := func(x, y float32, mode string) {
		do(func() {
			w := host.Window
			frame := elementBoundsRectangle(host, image.Rect(0, 0, w.Width(), w.Height()), element("frame").UI)
			if frame.Dx() < 200 || frame.Dy() < 100 {
				panic(fmt.Sprintf("empty canvas %v", frame))
			}
			w.Mouse.MoveTo(float32(frame.Min.X)+x*float32(frame.Dx()), float32(frame.Min.Y)+y*float32(frame.Dy()), float32(w.Width()), float32(w.Height()))
			if mode == "down" {
				w.Mouse.SetDown(hid.MouseButtonLeft)
			}
			if mode == "up" {
				w.Mouse.SetUp(hid.MouseButtonLeft)
			}
		})
	}
	var initial string
	wait("Vulkan")
	do(func() { initial = source() })
	shot("design")
	click("layerInsert")
	click("dsTabPaint")
	shot("paint")
	click("layerData")
	field := func(label string) *ui.UI {
		for _, row := range element("layerRows").Children {
			if row.HasClass("layerField") && row.UI.IsActive() && row.Children[0].InnerLabel().Text() == label {
				return row.Children[1].UI
			}
		}
		panic("missing data field " + label)
	}
	do(func() {
		field("Name").ToInput().SetTextWithoutEvent("difficulty")
		field("Type").ToSelect().PickOptionByLabel("enum")
	})
	do(func() { field("Options").ToInput().SetText("Easy, Medium, Hell on Earth") })
	do(func() {
		choice := field("Default").ToSelect()
		if choice.Value() != "Easy" {
			panic("enum did not select the first option")
		}
		choice.PickOptionByLabel("Hell on Earth")
		field("Options").ToInput().SetText("Easy, Medium, Hell on Earth,")
	})
	do(func() { field("Options").ToInput().SetText("Easy, Medium, Hard, Hell on Earth") })
	do(func() {
		if field("Default").ToSelect().Value() != "Hell on Earth" {
			panic("editing options lost the enum default")
		}
		for _, row := range element("layerRows").Children {
			if row.HasClass("layerAction") && row.InnerLabel().Text() == "+ Add field" {
				row.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		panic("missing Add field")
	})
	do(func() {
		if !strings.Contains(source(), `name="difficulty" type="enum" values="Easy, Medium, Hard, Hell on Earth" default="Hell on Earth"`) {
			panic("enum declaration failed: " + status())
		}
	})
	wait("Vulkan")
	click("undo")
	wait("Vulkan")
	click("dsTabStyles")
	shot("styles")
	do(func() {
		element("dsProperty").UI.ToInput().SetTextWithoutEvent("padding")
	})
	click("dsWhy")
	do(func() {
		if trace := element("dsTrace").UI.ToTextArea().Text(); !strings.Contains(trace, ".panel") || !strings.Contains(trace, "54px") {
			panic("missing matched style: " + trace)
		}
		element("dsTheme").UI.ToInput().SetTextWithoutEvent("sunset")
		element("dsToken").UI.ToInput().SetTextWithoutEvent("--accent")
		element("dsTokenValue").UI.ToInput().SetTextWithoutEvent("#ffc286")
	})
	click("dsSetToken")
	wait("Vulkan")
	click("dsActivateTheme")
	wait("Vulkan")
	shot("theme")
	do(func() {
		if !strings.Contains(source(), `data-ui-theme="sunset"`) || !strings.Contains(source(), "#ffc286") {
			panic("theme edit did not reach source")
		}
	})
	click("undo")
	wait("Vulkan")
	click("undo")
	wait("Vulkan")
	pointer(.3, .36, "move")
	click("dsPick")
	wait("Preview only")
	do(func() {
		if source() != initial {
			panic("brush preview changed source")
		}
	})
	pointer(.3, .36, "down")
	pointer(.3, .36, "up")
	click("dsStop")
	wait("Vulkan")
	do(func() {
		if !strings.Contains(source(), "ui-title-") || !strings.Contains(source(), "{location}") || strings.Count(source(), "linear-gradient") != 2 {
			panic("brush lost binding or surface: " + source())
		}
	})
	click("undo")
	wait("Vulkan")
	click("layerEvents")
	click("dsTabMotion")
	shot("motion")
	click("dsPop")
	wait("Vulkan")
	do(func() {
		if !strings.Contains(source(), "@keyframes") {
			panic("missing timeline")
		}
		markers := element("dsMarkers").Children
		if len(markers) != 3 {
			panic(fmt.Sprintf("expected 3 keyframe markers, found %d", len(markers)))
		}
		markers[1].UI.ExecuteEvent(ui.EventTypeClick)
	})
	do(func() {
		if element("dsOffset").UI.ToInput().Text() != "70%" || element("dsTrack").UI.ToInput().Text() != "transform" || element("dsKeyValue").UI.ToInput().Text() != "scale(1.04)" {
			panic("selecting a key did not load its transform")
		}
	})
	wait("Vulkan")
	shot("keyframes")
	click("undo")
	wait("Vulkan")
	do(func() {
		if source() != initial {
			panic("motion is not one transaction")
		}
	})
	click("dsTabLayout")
	click("layerLayers")
	click("drawPanel")
	pointer(.25, .77, "move")
	pointer(.25, .77, "down")
	pointer(.45, .91, "move")
	pointer(.45, .91, "up")
	wait("Vulkan")
	shot("draw")
	do(func() {
		if !strings.Contains(source(), `key="panel2"`) {
			panic("draw gesture lost: " + status())
		}
	})
	click("dsAt")
	click("dsRow")
	wait("Vulkan")
	do(func() {
		if !strings.Contains(source(), "max-width: 720px") && !strings.Contains(source(), "max-width:720px") {
			panic("no breakpoint: " + source())
		}
	})
	click("dsAt")
	click("undo")
	wait("Vulkan")
	click("undo")
	wait("Vulkan")
	do(func() {
		if source() != initial {
			panic("gesture undo failed")
		}
	})
	// Double-click the title. A hidden quick editor used to mirror its labels
	// even though their text and the buttons' bounds were correct.
	pointer(.3, .36, "move")
	for range 2 {
		pointer(.3, .36, "down")
		pointer(.3, .36, "up")
	}
	shot("quick-edit")
	do(func() {
		input := element("quickText").UI.ToInput()
		if !element("quickEdit").UI.IsActive() || input.Text() != "{location}" {
			panic("double-click did not open the title editor")
		}
		for _, label := range []*ui.Label{
			element("quickName").InnerLabel(), input.Label(),
			element("acceptText").InnerLabel(), element("cancelText").InnerLabel(),
		} {
			m := label.Base().Entity().Transform.WorldMatrix()
			if m.Right().X() <= 0 || m.Up().Y() <= 0 {
				panic("mirrored quick editor label: " + label.Text())
			}
		}
	})
	click("cancelText")
	click("codeMode")
	shot("source")
	// Mix wrapped and single-line rows. While idle, the same source text
	// must stay in the same place across frames.
	do(func() { studio.Doc.SetElementStyleProperty(element("codeMain"), "width", "360px") })
	area := element("source").UI.ToTextArea()
	var previous *image.RGBA
	for range 3 {
		do(func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if previous != nil {
				r := elementBoundsRectangle(host, img.Bounds(), area.Base()).Inset(10)
				for y := r.Min.Y; y < r.Max.Y; y++ {
					i, j := img.PixOffset(r.Min.X, y), img.PixOffset(r.Max.X, y)
					if !bytes.Equal(previous.Pix[i:j], img.Pix[i:j]) {
						panic(fmt.Sprintf("idle source text moved at y=%d", y))
					}
				}
			}
			previous = img
		})
	}
	do(func() { area.SetScrollY(125) })
	do(func() {
		if area.ScrollY() < 124 || area.ScrollY() > 126 {
			panic(fmt.Sprintf("source view lost its scroll position: %g", area.ScrollY()))
		}
		element("codeMain").RemoveAttribute("style")
		studio.Doc.ApplyStyles()
	})
	click("applyCode")
	wait("Vulkan")
	click("swap")
	wait("Vulkan")
	shot("portrait")
	click("swap")
	wait("Vulkan")
	click("playMode")
	do(func() { host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyTab) })
	do(func() { host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyTab) })
	wait("Play    Focus")
	do(func() { host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyReturn) })
	do(func() { host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyReturn) })
	wait("Action    viewRoute")
	click("playMode")
	wait("Paused")
	do(func() {
		if !element("leftDock").UI.IsActive() {
			panic("Play keys leaked to workspace controls")
		}
	})
	shot("paused")
	do(func() {
		if source() != initial {
			panic("playback changed source")
		}
		cleanup()
		os.RemoveAll(root)
		fmt.Println("ui-design passed")
		os.Exit(0)
	})
	var run func()
	index := 0
	run = func() {
		if time.Now().After(deadline) {
			panic(fmt.Sprintf("ui-design step %d timed out: %s", index, status()))
		}
		if steps[index]() {
			index++
		}
		host.RunAfterFrames(5, run)
	}
	host.RunAfterFrames(8, run)
}
