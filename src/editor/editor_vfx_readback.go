package editor

import (
	"context"
	"image"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/rendering"
)

// Read the active workspace's preview target independently of the UI composite.
func (l *liveAdapter) capturePreviewViewport(ctx context.Context, settle int) (*image.RGBA, error) {
	return authoring.CapturePreviewView(ctx, l.ed.host, settle, func() *rendering.RenderView {
		if w, ok := l.ed.currentWorkspace.(*vfx_workspace.Workspace); ok {
			return w.PreviewRenderView()
		}
		return l.ed.stageView.ViewportRenderView(editor_stage_view.StageViewportPerspective)
	})
}
