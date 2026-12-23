package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-colors"] = testSpriteColors }

// Render a native-size swatch chart through both the game and editor composites.
// The first three colors fall below Neutral's shoulder, so include highlights too.
func testSpriteColors(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	type rgb [3]byte
	chart := []rgb{{100, 146, 211}, {217, 204, 171}, {63, 67, 93}, {250, 180, 80}, {255, 255, 255}, {0, 10, 11}}
	w, h := host.Window.Width(), host.Window.Height()
	pixels := make([]byte, w*h*4)
	for x := range w {
		c := chart[x*len(chart)/w]
		copy(pixels[x*4:], []byte{c[0], c[1], c[2], 255})
	}
	for y := 1; y < h; y++ {
		copy(pixels[y*w*4:], pixels[:w*4])
	}
	tex, err := host.TextureCache().InsertRawTexture("chart.raw", pixels, w, h, textures.TextureFilterNearest)
	must(err)
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	width, height := float32(w)/100, float32(h)/100
	verts, indices := rendering.MeshSpriteQuadData(width, height, [2]float32{.5, .5}, 0, 0, 1, 1, false, false, false)
	e := host.NewEntity()
	sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	sd.Color, sd.UVs = matrix.ColorWhite(), matrix.Vec4{0, 0, 1, 1}
	e.OnDestroy.Add(sd.Destroy)
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: host.MeshCache().Mesh("chart", verts, indices),
		ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary,
	})
	view, _ := host.RenderViews.Default()
	cam := cameras.NewStandardCameraOrthographic(width, height, float32(w), float32(h), matrix.Vec3{0, 0, 4})
	host.Cameras.Primary.ChangeCamera(cam)
	view.SetCamera(cam)
	view.SetTemporalAA(false)
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: 1})
	display, err := rendering.ViewportPreset("production")
	must(err)
	device := host.Window.GpuInstance.PrimaryDevice()
	stopTiming := device.ObserveGPUTiming()
	p, err := lighting.Preset("2d")
	must(err)
	stack := p
	pass, err := lighting.NewCameraPass("identity", "filmGrain")
	must(err)
	pass.Values[0] = 0
	stack.Post.Passes[0] = pass
	manual, err := lighting.Preset("off")
	must(err)
	manual.Post.Enabled, manual.Post.ToneMap = true, "none"
	exposed, neutral, aces, reinhard, disabled := p, p, p, p, p
	exposed.Post.Exposure = 2
	neutral.Post.ToneMap, aces.Post.ToneMap, reinhard.Post.ToneMap = "neutral", "aces", "reinhard"
	disabled.Post.Enabled = false
	// White is linear 1.0. Its display bytes under Neutral, ACES and
	// Reinhard are sRGB(.875), sRGB(.804) and sRGB(.5), respectively.
	cases := []struct {
		name    string
		profile lighting.Profile
		editor  bool
		first   int
		want    []rgb
	}{
		{"2d", p, false, 0, chart},
		{"none", manual, false, 0, chart},
		{"stack", stack, false, 0, chart},
		{"editor-2d", p, true, 0, chart},
		{"editor-none", manual, true, 0, chart},
		{"editor-stack", stack, true, 0, chart},
		{"exposure", exposed, false, 0, []rgb{{138, 200, 255}}},
		{"neutral", neutral, false, 4, []rgb{{240, 240, 240}}},
		{"aces", aces, false, 4, []rgb{{232, 232, 232}}},
		{"reinhard", reinhard, false, 4, []rgb{{188, 188, 188}}},
		{"disabled", disabled, false, 4, []rgb{{232, 232, 232}}},
	}
	var next func(int)
	next = func(i int) {
		if i == len(cases) {
			stopTiming()
			fmt.Println("Sprite color checks passed")
			os.Exit(0)
		}
		tc := cases[i]
		if tc.editor {
			must(view.SetViewportDisplay(display, rendering.GridXY, 1))
		} else {
			view.ClearViewportDisplay()
		}
		must(view.SetLighting(tc.profile))
		host.RunAfterFrames(16, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			if timing := device.GPUTiming(); tc.profile.Post.Passes[0].ID != "" && timing.Supported {
				found := false
				for _, pass := range timing.Passes[:timing.Count] {
					found = found || pass.Name == "camera passes"
				}
				if !found {
					panic(tc.name + ": camera pass did not run")
				}
			}
			for n, want := range tc.want {
				slot := tc.first + n
				x := (2*slot + 1) * img.Rect.Dx() / (2 * len(chart))
				c := img.RGBAAt(x, img.Rect.Dy()/2)
				got := rgb{c.R, c.G, c.B}
				delta := 0
				for k := range got {
					d := int(got[k]) - int(want[k])
					delta = max(delta, d, -d)
				}
				if delta > 1 {
					panic(fmt.Sprintf("%s %s source %v got %v want %v max error %d", os.Getenv("KAIJU_RENDERER"), tc.name, chart[slot], got, want, delta))
				}
			}
			next(i + 1)
		})
	}
	next(0)
}
