package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["ray-indirect"] = testRayIndirect }

// All the light comes from a textured emissive card behind the camera. A
// screen-space reflection or reuse of the visible color cannot see this card.
// Moving two identically shaped cards in turn verifies per-instance materials
// while sharing a single BLAS with the receiver.
func testRayIndirect(host *engine.Host) {
	mode := os.Getenv("KAIJU_RAY_TRACING")
	if mode != "reflections" && mode != "gi" {
		panic("ray-indirect requires KAIJU_RAY_TRACING=reflections or gi")
	}
	reflection := mode == "reflections"
	device := host.Window.GpuInstance.PrimaryDevice()
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 1.6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	quad := rendering.NewMeshQuad(host.MeshCache())
	tex := func(name string, c [4]byte) *rendering.Texture {
		pixels := make([]byte, 16*16*4)
		for i := range 16 * 16 {
			copy(pixels[i*4:], c[:])
		}
		t, err := host.TextureCache().InsertRawLinearTextureWithPriority("ray-"+name+".raw", pixels, 16, 16, textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
		if err != nil {
			panic(err)
		}
		return t
	}
	white := tex("orm", [4]byte{255, 255, 255, 255})
	wall, sd := newPBRTestSphereDrawing(host)
	wall.Mesh = quad
	wall.Transform.SetScale(matrix.Vec3{5, 4, 1})
	wall.SkipShadows = true
	sd.VertColors = matrix.ColorWhite()
	sd.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	if reflection {
		sd.MeRoEmAo = matrix.Vec4{1, .05, 0, 1}
	}
	slots := slices.Clone(wall.Material.Textures)
	slots[0], slots[2] = white, white
	wall.Material = wall.Material.CreateInstance(slots)
	host.Drawings.AddDrawing(wall)
	card := func(name string, c [4]byte) rendering.Drawing {
		d, p := newPBRTestSphereDrawing(host)
		d.Mesh = quad
		d.SkipShadows = true
		d.Transform.SetScale(matrix.Vec3{6, 6, 1})
		d.Transform.SetRotation(matrix.Vec3{0, 180, 0})
		d.Transform.SetPosition(matrix.Vec3{22, 0, 2.2})
		p.VertColors = matrix.ColorWhite()
		p.MeRoEmAo = matrix.Vec4{0, 1, 1, 1}
		slots := slices.Clone(d.Material.Textures)
		slots[3] = tex(name, c)
		d.Material = d.Material.CreateInstance(slots)
		host.Drawings.AddDrawing(d)
		return d
	}
	red := card("red", [4]byte{255, 0, 0, 255})
	green := card("green", [4]byte{0, 255, 0, 255})
	sample := func() [3]int {
		if err := host.WaitForRenderThread(); err != nil {
			panic(err)
		}
		s := device.RayTracingStats()
		if !s.Dispatched || s.Reflections != reflection || s.GlobalIllumination == reflection || s.DirectionalShadows || s.AmbientOcclusion ||
			!s.Denoised || s.IndirectHistoryBytes == 0 || s.IndirectOutputBytes == 0 || s.Materials < 3 || s.MaterialBytes == 0 ||
			s.Instances != 3 || s.BLASCount != 1 || s.BLASBuilds != 0 || s.TLASBuilds != 0 {
			panic(fmt.Sprintf("unexpected %s scene %+v", mode, s))
		}
		if s.SoftwareGI != (!reflection && (!device.LogicalDevice.RayQueriesEnabled() || os.Getenv("KAIJU_GI_SOFTWARE") == "1")) ||
			s.DedicatedPipeline != (!s.SoftwareGI && device.LogicalDevice.RayPipelineEnabled()) ||
			os.Getenv("KAIJU_RAY_PIPELINE") == "0" && s.DedicatedPipeline {
			panic("unexpected indirect tracing backend")
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		var rgb [3]int
		const half = 20
		for y := -half; y < half; y++ {
			for x := -half; x < half; x++ {
				c := img.RGBAAt(img.Rect.Dx()/2+x, img.Rect.Dy()/2+y)
				rgb[0] += int(c.R)
				rgb[1] += int(c.G)
				rgb[2] += int(c.B)
			}
		}
		for i := range rgb {
			rgb[i] /= 4 * half * half
		}
		return rgb
	}
	receiver := sd.MeRoEmAo
	var results [6][3]int
	var check func(int)
	check = func(i int) {
		results[i] = sample()
		center, side := matrix.Vec3{0, 0, 2.2}, matrix.Vec3{22, 0, 2.2}
		switch i {
		case 0:
			red.Transform.SetPosition(center)
		case 1:
			red.Transform.SetPosition(side)
			green.Transform.SetPosition(center)
		case 2:
			// Keep the green card in place. A fully rough metal exceeds the
			// reflection cutoff and has no diffuse lobe for GI.
			sd.MeRoEmAo = matrix.Vec4{1, 1, 0, 1}
		case 3:
			sd.MeRoEmAo = receiver
		case 4:
			green.Transform.SetPosition(side)
		case 5:
			fmt.Printf("%s software=%t dedicated=%t receiver RGB (miss, red, green, blocked, restored, miss) %v\n", mode, device.RayTracingStats().SoftwareGI, device.RayTracingStats().DedicatedPipeline, results)
			for channel := range 2 {
				hit := results[1+channel]
				if hit[channel] < max(results[0][channel], hit[1-channel], hit[2])+12 || results[5][channel] > results[0][channel]+5 {
					panic("indirect lighting did not follow the offscreen material or left stale history")
				}
			}
			if results[3][1] > max(results[3][0], results[3][2])+5 || results[4][1] < results[2][1]-5 {
				panic("indirect lighting did not follow receiver roughness or metallic")
			}
			os.Exit(0)
		}
		host.RunAfterFrames(32, func() { check(i + 1) })
	}
	host.RunAfterFrames(40, func() { check(0) })
}
