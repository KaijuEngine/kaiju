package automation

import (
	"context"
	"errors"
	"runtime"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	cameraData "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	spriteData "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// RenderStageThumbnail loads just the requested saved Stage in the isolated
// production worker. No live editor camera or game components are involved.
func RenderStageThumbnail(ctx context.Context, root, id string, cfg lighting.Config) ([]byte, error) {
	if id == "" {
		return nil, errors.New("stage thumbnail requires a saved stage")
	}
	frame, err := runProduction(ctx, productionRequest{
		Root: root, StageThumbnail: id, Width: 640, Height: 360, Frames: 1, Settle: 12,
		Profile: cfg.Resolve(id, runtime.GOOS), Bake: cfg.BakeFor(id, runtime.GOOS),
		Eye: matrix.Vec3{1, 1, 1}, Up: matrix.Vec3Up(), FOV: 55,
	})
	return frame.PNG, err
}

// As in the pinned Stage preview, the last main camera in load order wins.
func stageThumbnailCamera(entities []stages.EntityDescription) (string, error) {
	var camera string
	hasMesh := false
	var visit func([]stages.EntityDescription)
	visit = func(list []stages.EntityDescription) {
		for i := range list {
			e := &list[i]
			hasMesh = hasMesh || e.Mesh != ""
			for _, b := range e.DataBinding {
				hasMesh = hasMesh || b.RegistraionKey == spriteData.BindingKey() || b.RegistraionKey == grid.LayerBindingKey()
				if b.RegistraionKey == cameraData.BindingKey() && b.Fields["IsMainCamera"] == true {
					camera = e.Id
				}
			}
			visit(e.Children)
		}
	}
	visit(entities)
	if !hasMesh {
		return "", errors.New("stage has no mesh geometry")
	}
	return camera, nil
}

// Fit all eight corners at the thumbnail aspect, including their depth.
// Compute this after loading so instanced and nested meshes use runtime transforms.
func frameStageOverview(cam *cameras.StandardCamera, box geometry.AABB) {
	const fov = 55
	back := matrix.Vec3{1, .7, 1.5}.Normal()
	right := matrix.Vec3Up().Cross(back).Normal()
	up := back.Cross(right)
	tanY := matrix.Tan(matrix.Deg2Rad(fov / 2.0))
	tanX := tanY * cam.Width() / cam.Height()
	var distance matrix.Float
	for _, point := range box.Corners() {
		v := point.Subtract(box.Center)
		span := max(matrix.Abs(v.Dot(right))/tanX, matrix.Abs(v.Dot(up))/tanY)
		distance = max(distance, v.Dot(back)+span*1.1)
	}
	distance = max(.01, distance)
	cam.SetProperties(fov, distance*.001, distance*3, cam.Width(), cam.Height())
	cam.SetPositionAndLookAt(box.Center.Add(back.Scale(distance)), box.Center)
}
