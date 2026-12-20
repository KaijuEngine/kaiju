package automation

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
)

func TestStageThumbnailCamera(t *testing.T) {
	type entity = stages.EntityDescription
	cam := func(id string, main bool) entity {
		return entity{Id: id, Name: "Camera", DataBinding: []stages.EntityDataBinding{{
			RegistraionKey: camera.BindingKey(), Fields: map[string]any{"IsMainCamera": main},
		}}}
	}
	if _, err := stageThumbnailCamera([]entity{cam("only", true)}); err == nil {
		t.Fatal("empty stage should keep its icon")
	}
	entities := []entity{{Children: []entity{{Mesh: "cube"}, cam("unmarked", false)}}}
	if id, err := stageThumbnailCamera(entities); err != nil || id != "" {
		t.Fatalf("expected an overview, got %q, %v", id, err)
	}
	entities = append(entities, cam("first", true), entity{Children: []entity{cam("last", true), cam("unused", false)}})
	if id, err := stageThumbnailCamera(entities); err != nil || id != "last" {
		t.Fatalf("expected nested main camera ID, got %q, %v", id, err)
	}
}

func TestStageThumbnailOverview(t *testing.T) {
	cam := cameras.NewStandardCamera(640, 360, 640, 360, matrix.Vec3Zero())
	for _, extent := range []matrix.Vec3{{4, 1, 2}, {0, 15, 0}, {5000, 1, 6000}, {.01, .01, .01}} {
		box := geometry.NewAABB(matrix.Vec3{10, 25, -40}, extent)
		frameStageOverview(cam, box)
		if cam.Position()[1] <= box.Center[1] {
			t.Fatal("expected an elevated overview")
		}
		for _, corner := range box.Corners() {
			pos := cam.View().TransformPoint(corner)
			proj := cam.Projection()
			if -pos[2] <= matrix.Float(cam.NearPlane()) || -pos[2] >= matrix.Float(cam.FarPlane()) ||
				matrix.Abs(pos[0]*proj[0]) > -pos[2] || matrix.Abs(pos[1]*proj[5]) > -pos[2] {
				t.Fatalf("overview clips %v for extent %v at %v", corner, extent, pos)
			}
		}
	}
}
