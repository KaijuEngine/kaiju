//go:build editor

package integration_testing

import (
	"bytes"
	"os"

	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/vfx"
)

func init() { tests["effect-preview"] = testEffectPreview }

// Exercise the actual workspace and its file watcher using an isolated project.
func testEffectPreview(host *engine.Host) {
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
	w := new(vfx_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	fs := ed.ProjectFileSystem()
	data, err := os.ReadFile("src/vfx/campfire.vfx")
	must(err)
	const path = "Content/fire.vfx"
	must(fs.MkdirAll("Content", 0755))
	must(fs.WriteFile(path, data, 0644))
	ed.Cache().IndexCachedContent(content_database.CachedContent{Path: path, Config: content_database.ContentConfig{ID: "fire", Name: "Fire", Type: "Effect"}})
	ed.Events().OnRequestOpenEffect.Execute("fire")
	// Let the offscreen viewport bind after rendering realizes its target.
	host.Updater.AddUpdate(func(float64) { w.Update(vfx.Tick) })
	label, _ := w.Doc.GetElementById("effectName")
	for range 90 {
		w.Update(vfx.Tick)
	}
	host.RunAfterFrames(7, func() {
		scrub, _ := w.Doc.GetElementById("scrub")
		scrub.UI.ToSlider().SetValue(.6)
		w.Update(vfx.Tick)
		held := scrub.UI.ToSlider().Value()
		must(fs.WriteFile(path, bytes.Replace(data, []byte("Windblown campfire"), []byte("Updated fire"), 1), 0644))
		for range 90 {
			w.Update(vfx.Tick)
		}
		if label.UI.ToInput().Text() != "Updated fire" || held != scrub.UI.ToSlider().Value() {
			ed.cleanup()
			panic("source did not reload at the paused playhead")
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, "effect-preview.png"))
			warm := 0
			for y := img.Bounds().Dy() / 4; y < img.Bounds().Dy()*2/3; y++ {
				for x := img.Bounds().Dx() / 3; x < img.Bounds().Dx()*2/3; x++ {
					c := img.RGBAAt(x, y)
					if c.R > 170 && int(c.R) > int(c.B)+60 {
						warm++
					}
				}
			}
			if warm < 150 {
				ed.cleanup()
				panic("no campfire in preview after reload")
			}
			// A second writer must not discard the artist's pending changes,
			// and Save must not overwrite the second writer's revision.
			label.UI.ToInput().SetTextWithoutEvent("Unsaved fire")
			label.UI.ExecuteEvent(ui.EventTypeSubmit)
			must(fs.WriteFile(path, data, 0644))
			for range 30 {
				w.Update(vfx.Tick)
			}
			if label.UI.ToInput().Text() != "Unsaved fire" || w.Save(false) == nil {
				ed.cleanup()
				panic("external edit did not conflict with unsaved changes")
			}
			disk, err := fs.ReadFile(path)
			must(err)
			if !bytes.Equal(disk, data) {
				ed.cleanup()
				panic("conflicting save overwrote external edits")
			}
			w.Close()
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		})
	})
}
