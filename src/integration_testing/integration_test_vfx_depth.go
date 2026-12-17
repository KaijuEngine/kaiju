package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-depth"] = vfxDepth }

// A rendered receiver has no physics body. Only a live depth read can
// reverse the velocity. Removing the receiver must expose free fall after
// restarting the same lease. This exercises additive and weighted passes.
func vfxDepth(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 2, 3}, matrix.Vec3{})
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	floor := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	floor.UVs = matrix.Vec4{0, 0, 1, 1}
	floor.Color = matrix.Color{0, 0, 0, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshPlane(host.MeshCache()), Material: mat, ShaderData: floor})
	drop := vfx.Layer{
		Name: "Bounce", Capacity: 1, Lifetime: matrix.Vec2{1, 1},
		Offset: matrix.Vec3{-.16, .23, 0}, Velocity: matrix.Vec3{0, -2, 0},
		Emission:   vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Collision:  vfx.Collision{Shape: "depth", Response: "bounce", Restitution: 1},
		Appearance: vfx.Appearance{Shape: "glow", Blend: "additive", Size: []matrix.Float{.11}, Color: []string{"#ff0000"}},
	}
	second := drop.Clone("Variable")
	second.Offset[0], second.Lifetime[0] = .16, .75
	second.Appearance.Blend, second.Appearance.Color[0] = "weighted", "#0000ff"
	plan, err := vfx.Compile(vfx.NewEffect("Depth", drop, second))
	must(err)
	fx, err := effects.New(host, plan)
	must(err)
	if !fx.GPULayer(0) || !fx.GPULayer(1) {
		panic("vfx-depth requires GPU depth collision support")
	}
	var run func(bool, bool)
	run = func(surface, scaled bool) {
		fx.Restart()
		for range 16 {
			fx.Step(vfx.Tick, matrix.Vec3{})
		}
		host.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			for _, channel := range []int{0, 2} {
				n, y := 0, 0
				for i := channel; i < len(img.Pix); i += 4 {
					if img.Pix[i] > 64 {
						y += i / img.Stride
						n++
					}
				}
				if n < 8 {
					panic(fmt.Sprintf("depth contact lost channel %d, %d pixels", channel, n))
				}
				y = y/n - img.Rect.Dy()/2
				fmt.Printf("Depth surface %t scaled %t channel %d center %+d px\n", surface, scaled, channel, y)
				if (surface && y >= -10) || (!surface && y <= 10) {
					panic("wrong VFX depth contact or stale depth")
				}
			}
			if surface {
				floor.Deactivate()
				run(false, scaled)
				return
			}
			if !scaled {
				floor.Activate()
				view.SetTemporalAA(true)
				must(view.SetTemporalScale(.5))
				run(true, true)
				return
			}
			fx.Close()
			floor.Destroy()
			os.Exit(0)
		})
	}
	run(true, false)
}
