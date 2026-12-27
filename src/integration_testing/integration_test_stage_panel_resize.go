//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-panel-resize"] = testStagePanelResize }

type panelTestEditor struct {
	*workspaceTestEditor
	saves int
}

func (ed *panelTestEditor) UpdateSettings() {
	if err := ed.settings.Save(); err != nil {
		panic(err)
	}
	ed.saves++
}

// Drive the real handles from the viewport edges, independent of their markup.
// The second editor uses a separate project and the same isolated settings file.
func testStagePanelResize(host *engine.Host) {
	cleanup := isolateEditorSettings()
	win := host.Window
	win.EnableScriptedInput()
	var ed *panelTestEditor
	var w *stage_workspace.StageWorkspace
	open := func() {
		base, err := newWorkspaceTestEditor(host)
		if err != nil {
			panic(err)
		}
		ed = &panelTestEditor{workspaceTestEditor: base}
		if err := ed.settings.Load(); err != nil {
			panic(err)
		}
		ed.settings.ShowFirstTimePopups = false
		w = new(stage_workspace.StageWorkspace)
		if err := w.Initialize(ed); err != nil {
			panic(err)
		}
		w.Open()
	}
	open()
	host.Updater.AddUpdate(func(dt float64) { w.Update(dt) })
	var steps []func()
	then := func(f func()) { steps = append(steps, f) }
	var next func()
	var pending image.Point
	attempts := 0
	// The client size updates before the swapchain. Wait for the matching
	// rendered frame before checking layout or requesting another resize.
	next = func() {
		if pending != (image.Point{}) {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if img.Bounds().Size() != pending {
				attempts++
				if attempts > 100 {
					panic(fmt.Errorf("render size %v want %v", img.Bounds(), pending))
				}
				host.RunAfterFrames(4, next)
				return
			}
			pending = image.Point{}
			attempts = 0
		}
		steps[0]()
		steps = steps[1:]
		host.RunAfterFrames(4, next)
	}
	viewport := func() image.Rectangle {
		bar, _ := w.Doc.GetElementById("stageToolbar")
		r := elementBoundsRectangle(host, image.Rect(0, 0, win.Width(), win.Height()), bar.UI)
		r.Min.Y = r.Max.Y
		r.Max.Y += int(ed.StageView().ViewportSize().Y())
		return r
	}
	move := func(p image.Point) {
		win.Mouse.SetPosition(float32(p.X), float32(p.Y), float32(win.Width()), float32(win.Height()))
	}
	px := func(v int) int { return int(matrix.Round(win.ScalePixels(float32(v)))) }
	var want image.Rectangle
	then(func() { want = viewport() })
	for i := range 3 {
		var p image.Point
		then(func() {
			p = want.Min.Add(want.Max).Div(2)
			switch i {
			case 0:
				p.X = want.Min.X - px(2)
			case 1:
				p.X = want.Max.X + px(2)
			case 2:
				p.Y = want.Max.Y + px(2)
			}
			move(p)
		})
		then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		then(func() {
			switch i {
			case 0:
				p.X += px(36)
				want.Min.X += px(36)
			case 1:
				p.X -= px(48)
				want.Max.X -= px(48)
			case 2:
				p.Y -= px(60)
				want.Max.Y -= px(60)
			}
			move(p)
		})
		then(func() {
			if got := viewport(); got != want || ed.saves != i {
				panic(fmt.Errorf("drag %d at %v: viewport %v want %v, saves %d", i, p, got, want, ed.saves))
			}
			win.Mouse.SetUp(hid.MouseButtonLeft)
		})
		then(func() {
			if got := viewport(); got != want || ed.saves != i+1 {
				panic(fmt.Errorf("release %d: viewport %v want %v, saves %d", i, got, want, ed.saves))
			}
		})
	}
	then(func() {
		w.ToggleHierarchyPanel()
		w.ToggleDetailsPanel()
		w.ToggleContentPanel()
	})
	then(func() {
		if got := viewport(); got.Dx() != win.Width() || got.Max.Y <= want.Max.Y {
			panic(fmt.Errorf("hidden panels: %v", got))
		}
		w.ToggleHierarchyPanel()
		w.ToggleDetailsPanel()
		w.ToggleContentPanel()
	})
	expand := func() {
		button, _ := w.Doc.GetElementById("stageExpand")
		button.UI.ExecuteEvent(ui.EventTypeClick)
	}
	then(expand)
	then(func() {
		if got := viewport(); got.Dx() != win.Width() || got.Max.Y <= want.Max.Y {
			panic(fmt.Errorf("maximized viewport %v", got))
		}
		expand()
	})
	original := image.Pt(win.Width(), win.Height())
	then(func() { move(image.Pt(want.Min.X-px(2), want.Min.Y+px(75))) })
	then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	then(func() { move(image.Pt(win.Width()-1, want.Min.Y+px(75))) })
	then(func() {
		if got := viewport(); matrix.Abs(got.Dx()-px(400)) > 1 {
			panic(fmt.Errorf("drag limit: viewport %v", got))
		}
		if w.Doc.GetElementsByClass("stageTitle")[0].UI.IsActive() {
			panic("stage title overlaps tools at minimum viewport width")
		}
		takeScreenshotToFile(host, "integration_test_stage_limit.png")
		w.Blur()
		win.Mouse.SetUp(hid.MouseButtonLeft)
	})
	then(func() { w.Focus() })
	then(func() {
		if got := viewport(); got != want || ed.saves != 3 {
			panic(fmt.Errorf("restored viewport %v want %v", got, want))
		}
		pending = image.Pt(px(940), px(410))
		win.SetSize(pending.X, pending.Y)
	})
	then(func() {
		if got := viewport(); matrix.Abs(got.Dx()-px(400)) > 1 || matrix.Abs(got.Dy()-px(160)) > 1 || ed.saves != 3 {
			panic(fmt.Errorf("constrained viewport %v, saves %d", got, ed.saves))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_stage_constrained.png"); err != nil {
			panic(err)
		}
		pending = original
		win.SetSize(original.X, original.Y)
	})
	then(func() {
		if got := viewport(); got != want || ed.saves != 3 {
			panic(fmt.Errorf("after window resize got %v want %v, saves %d", got, want, ed.saves))
		}
		saved := editor_settings.StagePanelSizes{
			HierarchyWidth: int(matrix.Round(float32(want.Min.X) / host.UIScale())),
			DetailsWidth:   int(matrix.Round(float32(win.Width()-want.Max.X) / host.UIScale())),
			ContentHeight:  int(matrix.Round(float32(win.Height()-want.Max.Y)/host.UIScale())) - common_workspace.StatusBarHeight,
		}
		w.Close()
		w.Shutdown()
		ed.cleanup()
		open()
		if ed.settings.StagePanels != saved {
			panic(fmt.Errorf("loaded %+v want %+v", ed.settings.StagePanels, saved))
		}
	})
	then(func() {
		if got := viewport(); got != want {
			panic(fmt.Errorf("reopened viewport %v want %v", got, want))
		}
		createStageViewportSelectedSphere(host)
		w.ToggleViewportSplitFocus()
		move(image.Pt(0, 0))
	})
	then(func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_stage_panel_resize.png"); err != nil {
			panic(err)
		}
		bar, _ := w.Doc.GetElementById("stageToolbar")
		if err := assertStageWorkspaceRenderTargetsScreenshot(ed.StageView(), img, elementBoundsRectangle(host, img.Bounds(), bar.UI)); err != nil {
			panic(err)
		}
		ed.cleanup()
		cleanup()
		os.Exit(0)
	})
	host.RunAfterFrames(10, next)
}
