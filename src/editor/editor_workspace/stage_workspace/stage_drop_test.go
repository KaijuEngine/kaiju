package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func TestContentDropInsideMeshBounds(t *testing.T) {
	var man editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(8)
	man.Initialize(engine.NewHost("drop", nil, nil), &history, nil)
	// The camera is inside the sloping triangle's box, above its surface.
	verts := []rendering.Vertex{{Position: matrix.Vec3{-2, -2, -2}}, {Position: matrix.Vec3{2, -2, -2}}, {Position: matrix.Vec3{0, 2, 2}}}
	slope := man.AddEntity("slope", matrix.Vec3Zero())
	slope.StageData.Mesh = rendering.NewMesh("slope", verts, []uint32{0, 1, 2})
	box := slope.StageData.Mesh.Bounds()
	slope.StageData.Bvh = geometry.NewBVH([]geometry.HitObject{box}, &slope.Transform, slope)
	man.AddBVH(slope)
	ray := geometry.Ray{Origin: matrix.Vec3{.25, .5, 1}, Direction: matrix.Vec3Forward()}
	if _, hit, ok := man.TryHitEntity(ray); !ok || hit != ray.Origin {
		t.Fatalf("expected a bounds hit at the camera, got %v", hit)
	}
	hit, target := contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if target != slope || !matrix.Vec3Approx(hit, matrix.Vec3{.25, .5, .5}) {
		t.Fatalf("expected drop on the slope, got %v", hit)
	}
	// A nearer surface inside the same box wins, even when selected.
	front := man.AddEntity("front", matrix.Vec3{0, 0, .25})
	front.StageData.Mesh = slope.StageData.Mesh
	man.SelectEntity(front)
	hit, target = contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if target != front || !matrix.Vec3Approx(hit, matrix.Vec3{.25, .5, .75}) {
		t.Fatalf("expected nearest surface, got %v", hit)
	}
}

func TestContentDropGridAndFallback(t *testing.T) {
	var man editor_stage_manager.StageManager
	ray := geometry.Ray{Origin: matrix.Vec3{0, 0, 3}, Direction: matrix.Vec3{1, -1, -1}.Normal()}
	hit, _ := contentDropTarget(&man, ray, rendering.GridXZ, .1, 100)
	if !matrix.Vec3Approx(hit, ray.Point(maxContentDropDistance)) {
		t.Fatalf("grid at the camera should fall back along the cursor ray, got %v", hit)
	}
	var camera editor_controls.EditorCamera
	camera.SetViewportBounds(100, 80, 400, 400)
	camera.SetModeForRenderView(editor_controls.EditorCameraModeTop, nil)
	mouse := hid.NewMouse()
	mouse.SetPosition(400, 180, 800, 600)
	hit, _ = contentDropTarget(&man, camera.RayCast(&mouse), rendering.GridXZ, -1, 100)
	if !matrix.Vec3Approx(hit, matrix.Vec3{5, 0, -5}) {
		t.Fatalf("upper-right drop in top view = %v", hit)
	}
}
