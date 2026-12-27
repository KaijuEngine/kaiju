//go:build editor

package integration_testing

import (
	"os"

	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["vfx-tooltips"] = testVFXTooltips }

func testVFXTooltips(host *engine.Host) {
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
	host.Updater.AddUpdate(func(float64) { w.Update(.05) })
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			panic("missing VFX element " + id)
		}
		return e
	}
	must(os.MkdirAll(capturePath("vfx"), 0755))
	check := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, capturePath("vfx/"+name+".png")))
		win := host.Window
		if _, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20))); width == 0 {
			ed.cleanup()
			panic("missing tooltip over " + name)
		}
	}
	// Hover help is deliberately suppressed in background windows.
	host.Window.Focus()
	host.RunAfterFrames(10, func() { moveToPaintedCenter(host, get("vfxSeed").UI) })
	host.RunAfterFrames(24, func() {
		check("seed")
		moveToPaintedCenter(host, get("fxRate").UI)
	})
	host.RunAfterFrames(38, func() {
		check("rate")
		moveToPaintedCenter(host, get("trackList").Children[1].Children[0].UI)
	})
	host.RunAfterFrames(52, func() {
		check("track")
		get("openGallery").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(62, func() {
		moveToPaintedCenter(host, get("galleryCards").Children[1].UI)
	})
	host.RunAfterFrames(76, func() {
		check("gallery")
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
