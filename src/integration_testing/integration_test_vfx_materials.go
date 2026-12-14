package integration_testing

import (
	"fmt"
	"image/color"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-materials"] = vfxMaterials }

// Probe one pixel against a black, depth-writing plane. The same particle
// moves from behind it to inside and then outside a 20 cm fade interval.
func vfxMaterials(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	sd.Color = matrix.Color{0, 0, 0, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshQuad(host.MeshCache()), Material: mat, ShaderData: sd})

	// Red, green, blue, transparent white. Verify both row order and alpha.
	const key = "vfx-probe"
	pixels := make([]byte, 8*8*4)
	for y := range 8 {
		for x := range 8 {
			i := 4 * (y*8 + x)
			cell := 2*(y/4) + x/4
			if cell < 3 {
				pixels[i+cell], pixels[i+3] = 255, 255
			} else {
				pixels[i], pixels[i+1], pixels[i+2] = 255, 255, 255
			}
		}
	}
	_, err = host.TextureCache().InsertRawTexture(key, pixels, 8, 8, textures.TextureFilterLinear)
	must(err)
	play := func(blend string) *effects.Playback {
		plan, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Depth test", Layers: []vfx.Layer{{
			Name: "Probe", Capacity: 1, Lifetime: matrix.Vec2{1, 1}, Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
			Appearance: vfx.Appearance{Shape: "sprite", Texture: key, Flipbook: vfx.Flipbook{Columns: 2, Rows: 2}, Size: []matrix.Float{.7}, Color: []string{"#ffffff"}, Opacity: []matrix.Float{.36}, Blend: blend, SoftDistance: .2},
		}}})
		must(err)
		p, err := effects.New(host, plan)
		must(err)
		return p
	}
	// Start with additive only. Add the weighted pass later to exercise pass
	// ordering when materials arrive in the opposite order from their draws.
	add, second := play("additive"), play("additive")
	var weighted *effects.Playback
	var samples [9]color.RGBA
	var run func(int)
	run = func(index int) {
		p := add
		if index >= 7 {
			if weighted == nil {
				add.SetVisible(false)
				weighted = play("weighted")
			}
			p = weighted
		}
		depth := [...]matrix.Float{-.05, .05, .4, .4, .4, .4, .4, .05, .4}[index]
		ticks := [...]int{1, 1, 1, 1, 16, 31, 46, 1, 1}[index]
		pos := matrix.Vec3{0, 0, depth}
		p.Restart()
		for range ticks {
			p.Step(vfx.Tick, pos)
		}
		second.Restart()
		if index == 3 {
			second.Step(vfx.Tick, pos)
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			samples[index] = img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			if index+1 < len(samples) {
				run(index + 1)
				return
			}
			fmt.Println("VFX material samples", samples)
			faded := func(a, b uint8) bool { return int(a) > 4 && int(b) > int(a)+10 }
			if samples[0].R > 4 || !faded(samples[1].R, samples[2].R) || !faded(samples[7].R, samples[8].R) {
				panic("opaque depth or particle fade failed")
			}
			if !faded(samples[2].R, samples[3].R) {
				panic("two overlapping lights did not add")
			}
			if samples[2].G > 4 || samples[4].G < 50 || samples[4].R > 4 || samples[5].B < 50 || samples[5].G > 4 || max(samples[6].R, samples[6].G, samples[6].B) > 4 {
				panic("flipbook order or texture alpha failed")
			}
			add.Close()
			second.Close()
			weighted.Close()
			sd.Destroy()
			os.Exit(0)
		})
	}
	run(0)
}
