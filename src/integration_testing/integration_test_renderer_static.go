//go:build (debug || rendererbench) && editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func benchmarkSun(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	profile := lighting.Default().Default
	profile.Stable, profile.Distance = true, 48
	if err := view.SetLighting(profile); err != nil {
		panic(err)
	}
	view.SetTemporalAA(true)
	view.SetStaticShadowCache(true)
	view.SetIncrementalShadows(true)
	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{1, -1, -1}.Normal())
	light.SetIntensity(3)
	light.SetCastsShadows(true)
	host.Lighting().Lights.Add(&sun.Transform, light)
	wall, _ := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{20, 12, 1})
	wall.SkipShadows = true
	host.Drawings.AddDrawing(wall)
}

// Use the lighting grid with 95 immutable placements sharing a material.
// One moving caster continues to invalidate part of the shadow map.
func benchmarkStatic(host *engine.Host) func(int) {
	benchmarkSun(host)
	sphere, sd := newPBRTestSphereDrawing(host)
	sd.VertColors = matrix.Color{.16, .6, .82, 1}
	models := make([]matrix.Mat4, 0, 95)
	for j := range 96 {
		if j == 42 {
			continue
		}
		model := matrix.Mat4Identity()
		model.Scale(matrix.Vec3{.37, .37, .37})
		model.Translate(matrix.Vec3{matrix.Float(j%12) - 5.5, matrix.Float(j/12) - 3.5, 1})
		models = append(models, model)
	}
	instances, err := rendering.NewStaticInstances(sphere.Mesh, models)
	if err != nil {
		panic(err)
	}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: sphere.Mesh, Material: sphere.Material, ShaderData: sd, Static: instances})
	moving, md := newPBRTestSphereDrawing(host)
	md.VertColors = matrix.Color{.16, .53, .82, 1}
	moving.Transform.SetScale(matrix.Vec3{.37, .37, .37})
	moving.Transform.SetPosition(matrix.Vec3{.5, -.5, 1})
	host.Drawings.AddDrawing(moving)
	return func(i int) { moving.Transform.SetPosition(matrix.Vec3{2 * matrix.Sin(matrix.Float(i)*.035), 0, 2}) }
}
