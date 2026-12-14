package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-gpu-layers"] = vfxGPULayers }

// Exercise the actual descriptor offsets, compute pipeline selection and
// indirect draws for three distinct kernels. The event source has already
// expired before the first draw. Each visible layer owns a color channel.
func vfxGPULayers(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	host.PrimaryCamera().SetFOV(50)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	pulse := vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}}
	head := vfx.Ribbon("Trace")
	head.Motion, head.Rate, head.Radius, head.Emission = nil, 0, 0, pulse
	head.Lifetime, head.Offset, head.Velocity = matrix.Vec2{1, 1}, matrix.Vec3{-1, -.6, 0}, matrix.Vec3{0, 3, 0}
	head.Appearance.Size, head.Appearance.Color = []matrix.Float{.24}, []string{"#ff0000"}
	mesh := vfx.Mesh("Gem")
	mesh.Radius, mesh.Emission = 0, pulse
	mesh.Velocity, mesh.Spread, mesh.Acceleration = matrix.Vec3{}, matrix.Vec3{}, matrix.Vec3{}
	mesh.Appearance.Size, mesh.Appearance.Color = []matrix.Float{.7}, []string{"#00ff00"}
	parent := vfx.Layer{Name: "Parent", Capacity: 1, Emission: pulse, Offset: matrix.Vec3Right(),
		Lifetime: matrix.Vec2{.1, .1}, Appearance: vfx.Appearance{Shape: "glow", Blend: "additive", Size: []matrix.Float{.6}, Color: []string{"#0000ff"}}}
	child := parent.Clone("Afterglow")
	child.Offset, child.Lifetime, child.Emission = matrix.Vec3{}, matrix.Vec2{1, 1}, vfx.Emission{}
	child.Events = []vfx.Event{{On: "death", Source: parent.Name, Count: 1}}
	plan, err := vfx.Compile(vfx.NewEffect("GPU layer check", head, mesh, parent, child))
	if err != nil {
		panic(err)
	}
	pool, err := effects.ReserveGPU(host, plan, 1)
	if err != nil {
		panic(err)
	}
	p, ok := pool.Acquire()
	for i := range plan.Layers() {
		if !ok || !p.GPULayer(i) {
			panic("missing GPU layer " + plan.LayerName(i))
		}
	}
	for i := range 24 {
		p.Step(vfx.Tick, matrix.Vec3{.05 * matrix.Sin(matrix.Float(i)*.35), 0, 0})
	}
	for i, want := range []int{1, 1, 0, 1} {
		if n, dropped := p.LayerStats(i); n != want || dropped != 0 {
			panic(fmt.Sprintf("unexpected %s population %d drops %d", plan.LayerName(i), n, dropped))
		}
	}
	var check func(int)
	check = func(hidden int) {
		if hidden == 3 {
			pool.Close()
			os.Exit(0)
		}
		for channel, layer := range []int{0, 1, 3} {
			p.SetLayerVisible(layer, channel != hidden)
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			var pixels [3]int
			for i := 0; i < len(img.Pix); i += 4 {
				for j := range pixels {
					a, b, c := int(img.Pix[i+j]), int(img.Pix[i+(j+1)%3]), int(img.Pix[i+(j+2)%3])
					if a > max(b, c)+60 {
						pixels[j]++
					}
				}
			}
			fmt.Printf("VFX hidden %d, ribbon/mesh/event pixels %v\n", hidden, pixels)
			for channel, n := range pixels {
				if channel == hidden && n != 0 || channel != hidden && n < 100 {
					panic("incorrect GPU layer visibility")
				}
			}
			check(hidden + 1)
		})
	}
	check(-1)
}
