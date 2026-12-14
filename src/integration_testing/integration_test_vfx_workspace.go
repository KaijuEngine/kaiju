//go:build editor

package integration_testing

import (
	"bytes"
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-workspace"] = testVFXWorkspace }

// Drive native controls and the real StageView against a private project.
// Leave a complete UI capture of the charge and check the release as well.
func testVFXWorkspace(host *engine.Host) {
	ed, err := newRenderGraphWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) {
		ed.cleanup()
		panic("vfx-workspace: " + msg)
	}
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	raw, err := os.ReadFile("docs/examples/vfx/violet-ascension.vfx")
	must(err)
	original, err := vfx.Parse(raw)
	must(err)
	item, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/ascension.vfx", raw)
	must(err)
	w := new(vfx_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	ed.Events().OnRequestOpenEffect.Execute(item.Id())
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing control " + id)
		}
		return e
	}
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	checkLayers := func(want int) {
		if got := len(get("trackList").Children) - 1; got != want {
			fail(fmt.Sprintf("expected %d layers, got %d", want, got))
		}
	}
	// Use the fixed tick to avoid dependence on editor framerate. Leave time
	// between edits for deferred inspector rebuilds and renderer capture.
	layers := original.Layers()
	frame := 0
	var advance func()
	advance = func() {
		frame++
		w.Update(vfx.Tick)
		switch frame {
		case 8:
			checkLayers(layers)
			click("playback")
		case 10:
			if get("playback").InnerLabel().Text() != "Play" {
				fail("pause did not stop the preview")
			}
			click("duplicateLayer")
		case 13:
			checkLayers(layers + 1)
			click("undoEffect")
		case 16:
			checkLayers(layers)
			click("redoEffect")
		case 19:
			checkLayers(layers + 1)
			value := get("fxValue").UI
			value.ToInput().SetTextWithoutEvent("0.375")
			value.ExecuteEvent(ui.EventTypeSubmit)
		case 22:
			click("compare")
		case 23:
			if get("compare").InnerLabel().Text() != "Show edits" {
				fail("could not compare the original")
			}
			click("compare")
		case 24:
			click("saveEffect")
		case 25:
			data, err := fs.ReadFile(item.Path)
			must(err)
			saved, err := vfx.Decode(data)
			must(err)
			if len(saved.Layers) != layers+1 ||
				!bytes.Contains(data, []byte(`"recipes"`)) || !bytes.Contains(data, []byte(`"recipe"`)) {
				fail("saved source did not preserve the duplicate and recipe references")
			}
			edited := false
			for _, l := range saved.Layers {
				if l.Appearance.Size[0] == .375 {
					edited = true
				}
			}
			if !edited {
				fail("size curve key was not saved")
			}
			w.Close()
			w.Shutdown()
			w = new(vfx_workspace.Workspace)
			must(w.Initialize(ed))
			w.Open()
			ed.Events().OnRequestOpenEffect.Execute(item.Id())
		case 33:
			checkLayers(layers + 1)
			if get("effectName").UI.ToInput().Text() != original.Name() {
				fail("reopened the wrong effect")
			}
			get("scrub").UI.ToSlider().SetValue(.34)
		case 42:
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, "integration_test_vfx_workspace.png"))
			violet := 0
			for y := img.Bounds().Dy() / 4; y < img.Bounds().Dy()*2/3; y++ {
				for x := img.Bounds().Dx() / 3; x < img.Bounds().Dx()*2/3; x++ {
					c := img.RGBAAt(x, y)
					if c.B > 160 && int(c.B) > int(c.G)+50 {
						violet++
					}
				}
			}
			if violet < 200 {
				fail("no violet emission in preview")
			}
			get("scrub").UI.ToSlider().SetValue(.46)
		case 52:
			if got := get("vfxTime").InnerLabel().Text(); got != "2.30 / 5.00 s" {
				fail("expected paused preview at 2.30 s, got " + got)
			}
			w.Close()
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
