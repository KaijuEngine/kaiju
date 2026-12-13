//go:build editor

/******************************************************************************/
/* integration_test_stage_workspace_render_targets.go                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
)

const stageWorkspaceRenderTargetsScreenshotOutput = "integration_test_stage_workspace_render_targets.png"

func init() {
	tests["stage-workspace-render-targets"] = IntegrationTestStageWorkspaceRenderTargets
}

// The stage owns four native image widgets. Verify their real render targets
// and sample the expected pane centers independently of the widget positions.
func IntegrationTestStageWorkspaceRenderTargets(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	w := new(stage_workspace.StageWorkspace)
	if err := w.Initialize(ed); err != nil {
		ed.cleanup()
		panic(err)
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	createStageViewportSelectedSphere(host)
	host.RunAfterFrames(8, func() { w.ToggleViewportSplitFocus() })
	host.RunAfterFrames(24, func() {
		img, err := captureScreenshotImage(host)
		if err == nil {
			err = writeScreenshotImage(img, stageWorkspaceRenderTargetsScreenshotOutput)
		}
		if err == nil {
			toolbar, _ := w.Doc.GetElementById("stageToolbar")
			bar := elementBoundsRectangle(host, img.Bounds(), toolbar.UI)
			err = assertStageWorkspaceRenderTargetsScreenshot(ed.StageView(), img, bar)
		}
		ed.cleanup()
		if err != nil {
			panic(err)
		}
		os.Exit(0)
	})
}

func assertStageWorkspaceRenderTargetsScreenshot(view *editor_stage_view.StageView, img *image.RGBA, bar image.Rectangle) error {
	size := view.ViewportSize()
	width, height := int(size.X()), int(size.Y())
	if width < 1 || height < 1 || bar.Dx()-2*width > 2 || 2*width-bar.Dx() > 2 {
		return fmt.Errorf("invalid quad viewport size %v below toolbar %v", size, bar)
	}
	for i, kind := range editor_stage_view.StageViewportKinds() {
		renderView := view.ViewportRenderView(kind)
		if renderView == nil || !renderView.Enabled() || renderView.Target() == nil {
			return fmt.Errorf("missing active render target for %s", kind.Label())
		}
		tw, th := renderView.Target().Size()
		if tw < 1 || th < 1 {
			return fmt.Errorf("%s has invalid target size %dx%d", kind.Label(), tw, th)
		}
		origin := image.Pt(bar.Min.X+(i%2)*width, bar.Max.Y+(i/2)*height)
		center := image.Rect(width/4, height/4, 3*width/4, 3*height/4).Add(origin)
		if pixels := countSaturatedPixels(img, center); pixels < 80 {
			return fmt.Errorf("%s viewport did not show rendered content, saturated pixels %d at %v, target %dx%d",
				kind.Label(), pixels, center, tw, th)
		}
	}
	return nil
}
