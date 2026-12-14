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

func init() { tests["vfx-projection"] = vfxProjection }

// Probe a red/green projector and a blue mesh against an opaque black
// floor. Moving just the projection volume must not leave a floating quad.
func vfxProjection(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 2, 3}, matrix.Vec3{})
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	sd.Color = matrix.Color{0, 0, 0, 1}
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: rendering.NewMeshPlane(host.MeshCache()), Material: mat, ShaderData: sd})
	const tex = "vfx-decal-test"
	_, err = host.TextureCache().InsertRawTexture(tex, []byte{255, 0, 0, 255, 0, 255, 0, 255}, 2, 1, textures.TextureFilterLinear)
	must(err)

	play := func(a vfx.Appearance) *effects.Playback {
		l := vfx.Layer{Name: a.Shape, Capacity: 1, Lifetime: matrix.Vec2{1, 1},
			Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}}, Appearance: a}
		p, err := vfx.Compile(vfx.NewEffect("Projection", l))
		must(err)
		b, err := effects.New(host, p)
		must(err)
		return b
	}
	decal := play(vfx.Appearance{Shape: "decal", Blend: "additive", Size: []matrix.Float{1}, Aspect: .2,
		Texture: tex, Flipbook: vfx.Flipbook{Columns: 2, Rows: 1}, Color: []string{"#ffffff"}})
	mesh := play(vfx.Appearance{Shape: "mesh", Mesh: "texturable_cube", Size: []matrix.Float{.7}, Color: []string{"#0000ff"}})
	var sample [7]color.RGBA
	var step func(int)
	step = func(i int) {
		switch i {
		case 0:
			decal.Step(vfx.Tick, matrix.Vec3{})
		case 1:
			for range 32 {
				decal.Step(vfx.Tick, matrix.Vec3{})
			}
		case 2:
			decal.Restart()
			decal.Step(vfx.Tick, matrix.Vec3{0, .18, 0})
		case 3:
			sd.Deactivate()
			decal.SetVisible(false)
		case 4:
			decal.Restart()
			decal.Step(vfx.Tick, matrix.Vec3{})
			decal.SetVisible(true)
		case 5:
			sd.Activate()
			decal.SetVisible(false)
			// Directly along the center ray behind the plane. The mesh
			// should only appear when the plane is removed.
			mesh.Step(vfx.Tick, matrix.Vec3{0, -.4, -.6})
		case 6:
			sd.Deactivate()
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			sample[i] = img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			if i+1 < len(sample) {
				step(i + 1)
				return
			}
			fmt.Println("VFX projection samples", sample)
			if sample[0].R < 50 || sample[0].G > 4 || sample[1].G < 50 || sample[1].R > 4 {
				panic("projected decal or flipbook failed")
			}
			if sample[2].R > 4 || sample[3] != sample[4] {
				panic("decal leaked outside its volume or onto the background")
			}
			if sample[5].B > 4 || int(sample[6].B) < int(sample[6].R)+30 {
				panic("particle mesh depth or shading failed")
			}
			mesh.Close()
			decal.Close()
			sd.Destroy()
			os.Exit(0)
		})
	}
	step(0)
}
