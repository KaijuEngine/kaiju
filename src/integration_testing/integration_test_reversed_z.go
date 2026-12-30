//go:build debug && editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() { tests["reversed-z"] = testReversedZ }

// Swap two overlapping surfaces without changing submission order. At
// 1,000 units the close pair falls into a single forward D24 depth bin.
func testReversedZ(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3Zero(), matrix.Vec3ViewForward())
	cam.SetProperties(60, .01, 10000, float32(host.Window.Width()), float32(host.Window.Height()))
	reversed := host.Window.GpuInstance.PrimaryDevice().ReversedZ()
	if !reversed && os.Getenv("KAIJU_REVERSED_Z") != "0" {
		panic("reversed-z requires a sampleable D32 camera attachment")
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	panel := func(color matrix.Color) *engine.Entity {
		e := engine.NewEntity(host.WorkGroup())
		sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
		sd.UVs = matrix.Vec4{0, 0, 1, 1}
		sd.Color = color
		host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshUnitQuad(host.MeshCache()),
			Material: mat, ShaderData: sd, Transform: &e.Transform})
		return e
	}
	red, green := panel(matrix.ColorRed()), panel(matrix.ColorGreen())
	gap := matrix.Float(.1)
	if !reversed {
		gap = 100
	}
	cases := []struct {
		red, green matrix.Float
		wantRed    bool
	}{
		{1000, 1000 + gap, true},
		{1000 + gap, 1000, false},
		{.009, .011, false},
		{.015, .02, true},
		{10001, 9000, false},
	}
	var step func(int)
	step = func(i int) {
		tc := cases[i]
		move := func(e *engine.Entity, d matrix.Float) {
			e.Transform.SetScale(matrix.Vec3{d * .25, d * .25, 1})
			e.Transform.SetPosition(matrix.Vec3{0, 0, -d})
		}
		move(red, tc.red)
		move(green, tc.green)
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			p := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			if p.R == p.G || (p.R > p.G) != tc.wantRed {
				panic(fmt.Sprintf("reversed=%t depths=%+v center=%v", reversed, tc, p))
			}
			if i+1 == len(cases) {
				fmt.Printf("Camera depth ordering passed (reversed=%t)\n", reversed)
				os.Exit(0)
			}
			step(i + 1)
		})
	}
	step(0)
}
