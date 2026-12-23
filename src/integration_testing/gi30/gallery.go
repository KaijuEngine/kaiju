package gi30

import (
	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

func GalleryPose(distance, phase, yaw matrix.Float) (gi.Lighting, raster.Camera) {
	eye := matrix.Vec3{.065 * yaw, 1.65, 4.9 - distance}
	return gi.Lighting{Points: []gi.Light{{Position: matrix.Vec3{-.8 + 2.2*matrix.Sin(phase), 2.3, 1.1 + 1.3*(matrix.Cos(phase)-1)}, Power: matrix.Vec3{16, 14, 12}}}}, raster.Camera{Eye: eye, Target: matrix.Vec3{-.02 * yaw, .35, -1.5}, FovY: 55}
}

func Gallery(path string) ([]gi.Triangle, error) {
	scene, _, _, _, err := meshgi.Demo(path)
	if err != nil {
		return nil, err
	}
	faces := make([]gi.Triangle, 0, scene.Triangles)
	for _, item := range scene.Instances {
		m := item.Mesh
		count := len(m.Indices)
		if count == 0 {
			count = len(m.Positions)
		}
		for i := 0; i+2 < count; i += 3 {
			var t gi.Triangle
			for j := range 3 {
				index := i + j
				if len(m.Indices) > 0 {
					index = int(m.Indices[index])
				}
				t.P[j] = item.Transform.TransformPoint(m.Positions[index])
				if len(m.Colors) > 0 {
					t.Albedo.AddAssign(m.Colors[index].Scale(1.0 / 3))
				} else {
					t.Albedo = m.Albedo
				}
			}
			if t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0])).LengthSquared() >= 1e-20 {
				faces = append(faces, t)
			}
		}
	}

	return faces, nil
}
