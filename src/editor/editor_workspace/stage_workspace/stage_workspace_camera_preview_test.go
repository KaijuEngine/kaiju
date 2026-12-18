package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/matrix"
)

func TestCameraPreviewGuidesFollowVisibleFrame(t *testing.T) {
	image := stageWorkspaceUIBounds{30, 50, 400, 300}
	status := editor_stage_view.CameraPreviewStatus{Viewport: matrix.Vec4{.1, .2, .8, .6}}
	empty := [8]stageWorkspaceUIBounds{}
	if got := previewGuides(image, status); got != empty {
		t.Fatalf("disabled guides: %v", got)
	}
	status.SafeArea = .1
	status.FrameGuides = true
	lines := previewGuides(image, status)
	if lines[2] != (stageWorkspaceUIBounds{70, 170, 320, 1}) || lines[3] != (stageWorkspaceUIBounds{70, 230, 320, 1}) || lines[4] != (stageWorkspaceUIBounds{102, 128, 1, 144}) || lines[7] != (stageWorkspaceUIBounds{102, 271, 256, 1}) {
		t.Fatal(lines)
	}
	status.FrameGuides = false
	if got := previewGuides(image, status); got[0] != empty[0] || got[7] != lines[7] {
		t.Fatalf("safe area must be independent: %v", got)
	}
}
