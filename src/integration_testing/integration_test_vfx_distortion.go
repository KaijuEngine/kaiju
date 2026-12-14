package integration_testing

import (
	"fmt"
	"image"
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

func init() { tests["vfx-distortion"] = vfxDistortion }

// A refractor over a grayscale checkerboard must shift existing pixels in
// both directions without tinting them. It must leave no residual offsets
// behind an opaque receiver, after muting or on deterministic replay.
func vfxDistortion(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	const side = 64
	pixels := make([]byte, side*side*4)
	for i := range side * side {
		v := byte(((i/side/4 + i%side/4) % 2) * 255)
		copy(pixels[i*4:], []byte{v, v, v, 255})
	}
	tex, err := host.TextureCache().InsertRawTexture("vfx-checker", pixels, side, side, textures.TextureFilterLinear)
	must(err)
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.UVs = matrix.Vec4{0, 0, 1, 1}
	sd.Color = matrix.ColorWhite()
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: rendering.NewMeshQuad(host.MeshCache()), ShaderData: sd,
		Material: mat.CreateInstance([]*rendering.Texture{tex}),
	})
	plan, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Refraction", Layers: []vfx.Layer{{
		Name: "Waves", Capacity: 1, Lifetime: matrix.Vec2{1, 1},
		Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Appearance: vfx.Appearance{Shape: "distortion", Color: []string{"#ff0000"},
			Size: []matrix.Float{.8}, Emission: 12, SoftDistance: .1},
	}}})
	must(err)
	play, err := effects.New(host, plan)
	must(err)
	var shots [5]*image.RGBA
	var run func(int)
	run = func(i int) {
		play.Restart()
		play.SetVisible(i != 0 && i != 3)
		z := matrix.Float(.2)
		if i == 1 {
			z = -.2
		}
		play.Step(vfx.Tick, matrix.Vec3{0, 0, z})
		host.RunAfterFrames(6, func() {
			shots[i], err = captureScreenshotImage(host)
			must(err)
			if i+1 < len(shots) {
				run(i + 1)
				return
			}
			checkDistortion(shots)
			play.Close()
			sd.Destroy()
			os.Exit(0)
		})
	}
	run(0)
}

func checkDistortion(shots [5]*image.RGBA) {
	bounds := shots[0].Bounds()
	mid := bounds.Max.Div(2)
	r := min(mid.X, mid.Y) / 6
	var lighter, darker, leaked, changed int
	for y := mid.Y - r; y < mid.Y+r; y++ {
		for x := mid.X - r; x < mid.X+r; x++ {
			before := int(shots[0].RGBAAt(x, y).R)
			active := shots[2].RGBAAt(x, y)
			if active.R != active.G || active.G != active.B {
				panic("distortion tinted the scene")
			}
			if int(active.R) > before+24 {
				lighter++
			} else if int(active.R) < before-24 {
				darker++
			}
			if matrix.Abs(int(shots[1].RGBAAt(x, y).R)-before) > 2 || matrix.Abs(int(shots[3].RGBAAt(x, y).R)-before) > 2 {
				leaked++
			}
			if active != shots[4].RGBAAt(x, y) {
				changed++
			}
		}
	}
	area := 4 * r * r
	fmt.Printf("VFX distortion, %d samples: lighter %d darker %d leaked %d replay differences %d\n", area, lighter, darker, leaked, changed)
	if min(lighter, darker) <= area/30 || leaked > area/1000 || changed > 0 {
		panic("distortion sampling, depth rejection, muting or replay failed")
	}
}
