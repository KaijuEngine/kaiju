//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"runtime"

	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-name-prompt"] = testStageNamePrompt }

// A prompt owns its own UI manager. Closing it must not require another
// update from that manager to erase its last frame.
func testStageNamePrompt(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(message string) { ed.cleanup(); panic("stage-name-prompt: " + message) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	var stage stage_workspace.StageWorkspace
	must(stage.Initialize(ed))
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	sm := ed.StageView().Manager()
	sm.AddEntity("Table", matrix.Vec3Zero())
	win := host.Window
	shot := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_stage_prompt_"+name+".png"))
		return img
	}
	saved, canceled := 0, 0
	show := func(button string) {
		stage.Blur()
		var doc *document.Document
		previous := markup.InspectDocument
		markup.InspectDocument = func(path string, d *document.Document) { doc = d }
		_, err := input_prompt.Show(host, input_prompt.Config{
			Title: "Name stage", Description: "What would you like to name your stage?",
			Value: "New Stage", ConfirmText: "Save", CancelText: "Cancel",
			OnCancel: func() {
				stage.Focus()
				canceled++
				host.RunNextFrame(runtime.GC)
			},
			OnConfirm: func(name string) {
				stage.Focus()
				if name != "main" {
					fail("unexpected name " + name)
				}
				must(sm.SetStageId(name, ed.Cache()))
				must(sm.SaveStage(ed.Cache(), ed.ProjectFileSystem()))
				saved++
				// The build allocates heavily. Collect between entity teardown
				// and the next UI pass to make the lifetime issue deterministic.
				host.RunNextFrame(runtime.GC)
			},
		})
		markup.InspectDocument = previous
		must(err)
		host.RunAfterFrames(6, func() {
			input, _ := doc.GetElementById("input")
			input.UI.ToInput().SetText("main")
			if button != "enter" {
				moveToPaintedCenter(host, doc.GetElementsByClass(button)[0].UI)
			}
		})
		var title image.Rectangle
		bright := func(img *image.RGBA) int {
			n := 0
			for y := title.Min.Y; y < title.Max.Y; y++ {
				for x := title.Min.X; x < title.Max.X; x++ {
					if img.RGBAAt(x, y).R > 190 {
						n++
					}
				}
			}
			return n
		}
		host.RunAfterFrames(12, func() {
			img := shot(button + "_open")
			heading := doc.GetElementsByTagName("h1")[0].UI
			model := heading.PaintModel()
			center := img.Bounds().Max.Div(2).Add(image.Pt(int(model[12]), -int(model[13])))
			size := heading.Layout().PixelSize()
			half := image.Pt(int(size.X()/2), int(size.Y()/2))
			title = image.Rectangle{Min: center.Sub(half), Max: center.Add(half)}
			if bright(img) < 80 {
				fail("missing prompt before " + button)
			}
			doc = nil
			if button == "enter" {
				win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
			} else {
				win.Mouse.SetDown(hid.MouseButtonLeft)
			}
		})
		if button != "enter" {
			host.RunAfterFrames(14, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		}
		host.RunAfterFrames(23, func() {
			if stage.IsBlurred || bright(shot(button+"_closed")) > 40 {
				fail("prompt still present after " + button)
			}
		})
	}
	host.RunAfterFrames(8, func() { show("cancel") })
	host.RunAfterFrames(36, func() {
		if canceled != 1 || saved != 0 || !sm.IsNew() {
			fail("unexpected stage state after cancel")
		}
		show("confirm")
	})
	host.RunAfterFrames(64, func() {
		if saved != 1 || canceled != 1 || sm.StageName() != "main" {
			fail("first save did not complete once")
		}
		show("enter")
	})
	host.RunAfterFrames(92, func() {
		if saved != 2 || canceled != 1 {
			fail("Enter did not confirm once")
		}
		ed.cleanup()
		fmt.Println("stage-name-prompt passed")
		os.Exit(0)
	})
}
