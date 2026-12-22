package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestSVGStageDrop(t *testing.T) {
	const id = "heart-id"
	for _, tc := range []struct {
		mode     editor_controls.EditorCameraMode
		material string
		scale    matrix.Vec3
	}{
		{editor_controls.EditorCameraMode2d, assets.MaterialDefinitionUnlitTransparent, matrix.Vec3{1, 2, 1}},
		{editor_controls.EditorCameraMode3d, assets.MaterialDefinitionBasicTransparent, matrix.Vec3{1, 1, 2}},
	} {
		t.Run(tc.material, func(t *testing.T) {
			w, ed := newHierarchyWorkspace(t)
			h := w.Host
			source := assets.NewMockDB(map[string][]byte{
				id: []byte(`<svg viewBox="0 0 12 24"><rect width="12" height="24" fill="red"/></svg>`),
			})
			*h.TextureCache() = rendering.NewTextureCache(nil, source)
			*h.MeshCache() = rendering.NewMeshCache(nil, source)
			*h.MaterialCache() = rendering.NewMaterialCache(nil, source)
			root := h.MaterialCache().AddMaterial(&rendering.Material{Id: tc.material})
			camera := w.stageView.Camera()
			camera.SetViewportBounds(0, 0, 1280, 720)
			camera.SetModeForRenderView(tc.mode, h)
			mouse := hid.NewMouse()
			mouse.SetPosition(640, 360, 1280, 720)
			cc := content_database.CachedContent{
				Path:   "Content/Heart.svg",
				Config: content_database.ContentConfig{ID: id, Type: "SVG", Name: "Heart"},
			}
			w.spawnContentAtMouse(&cc, &mouse)
			man := w.stageView.Manager()
			if len(man.List()) != 1 {
				t.Fatalf("drop created %d entities", len(man.List()))
			}
			entity := man.List()[0]
			desc := entity.StageData.Description
			if desc.Material != tc.material || len(desc.Textures) != 1 || desc.Textures[0] != id || entity.Transform.Scale() != tc.scale {
				t.Fatalf("drop material=%s textures=%v scale=%v", desc.Material, desc.Textures, entity.Transform.Scale())
			}
			tex, ok := h.TextureCache().Find(id, textures.TextureFilterLinear)
			if !ok || tex.Width != 12 || tex.Height != 24 || len(root.Instances) != 1 {
				t.Fatalf("expected one 12x24 cached material instance for %s", id)
			}
			for _, instance := range root.Instances {
				if len(instance.Textures) != 1 || instance.Textures[0] != tex {
					t.Fatal("drop bypassed the project texture cache")
				}
			}
			source.AddFile(id, []byte(`<svg width="30" height="10"><rect width="30" height="10"/></svg>`))
			if err := h.TextureCache().ReloadTexture(id, textures.TextureFilterLinear); err != nil || tex.Width != 30 || tex.Height != 10 {
				t.Fatalf("reimport did not refresh bound texture: %v", err)
			}
			ed.History().Undo()
			if len(man.List()) != 0 {
				t.Fatal("undo did not remove the dropped SVG")
			}
			w.spawnContentAtPosition(&cc, matrix.Vec3Zero())
			if len(man.List()) != 1 || len(root.Instances) != 1 {
				t.Fatal("double-click placement did not reuse texture")
			}
			ed.History().Undo()

			// A native drop over the viewport uses the event location even
			// when the last mouse sample was outside the pane.
			w.stageViewport.area = stageWorkspaceUIBounds{left: 120, top: 60, width: 800, height: 400}
			camera.SetViewportBounds(120, 60, 800, 400)
			h.Window.Mouse.SetPosition(100, 20, 1280, 720)
			mouse.SetPosition(620, 315, 1280, 720)
			want, _ := w.contentDropTarget(&mouse)
			w.DropImportedSVG(&cc, 620, 315) // closed
			w.isOpen = true
			w.DropImportedSVG(&cc, 119, 315) // sidebar
			w.DropImportedSVG(&cc, 620, 460) // content shelf
			w.live.state = "streaming"
			w.DropImportedSVG(&cc, 620, 315)
			w.live.state = ""
			if len(man.List()) != 0 {
				t.Fatal("drop outside an editable Stage created an entity")
			}
			w.DropImportedSVG(&cc, 620, 315)
			if len(man.List()) != 1 || man.List()[0].Transform.Position() != want {
				t.Fatalf("expected one native drop at %v, got %v", want, man.List())
			}
			if h.Window.Mouse.ScreenPosition() != (matrix.Vec2{100, 20}) {
				t.Fatal("drop moved the window pointer")
			}
		})
	}
}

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
