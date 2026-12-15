package integration_testing

import (
	"context"
	"encoding/binary"
	"fmt"
	"image/color"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() { tests["material-runtime"] = testMaterialRuntime }

// Exercise the real shader cache, GPU instance uploads and pipeline reload.
// The center of the quad is sampled after the frames in flight have drained.
func testMaterialRuntime(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	doc := materials.New("Probe", materials.DomainUnlit)
	doc.Parameters = []materials.Parameter{
		{ID: "tint", Type: materials.Color, Default: []matrix.Float{1, 0, 0}},
		{ID: "opacity", Type: materials.Float, Default: []matrix.Float{1}},
	}
	doc.Nodes = []materials.Node{{ID: "rgb", Op: "param", Ref: "tint"}, {ID: "alpha", Op: "param", Ref: "opacity"}}
	doc.Outputs = map[string]string{"color": "rgb", "opacity": "alpha"}
	opt := materialbuild.Options{ID: "probe", IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src", Blend: "masked", CastShadows: true, Picking: true}
	build := func() rendering.MaterialData {
		data, err := materialbuild.Build(context.Background(), doc, opt)
		must(err)
		return data
	}
	mat, err := host.MaterialCache().InstallProgram(build())
	must(err)
	instance, err := mat.NewInstance()
	must(err)
	opacity, err := instance.FloatParameter("opacity")
	must(err)
	mesh := rendering.NewMeshQuad(host.MeshCache())
	host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: instance})
	pick, pickData := instance.PickingInstance(73)
	if pick == nil {
		panic("missing editor picking variant")
	}
	ids := pick.RenderPass().Texture(0)
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "material-pick", Width: ids.Width, Height: ids.Height})
	must(err)
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: "material-pick", Target: target, Camera: host.PrimaryCamera(), LayerMask: rendering.RenderLayerEditorPicking, Clear: true, Sort: -90})
	must(err)
	host.Drawings.AddDrawing(rendering.Drawing{Material: pick, Mesh: mesh, ShaderData: pickData, Layer: rendering.RenderLayerEditorPicking})

	opt.Skinned = true
	skinned, err := host.MaterialCache().InstallProgram(build())
	must(err)
	skin, err := skinned.NewInstance()
	must(err)
	must(skin.SetColor("tint", matrix.ColorBlue()))
	skin.Deactivate()
	vertices, indices := rendering.MeshQuadData()
	for i := range vertices {
		vertices[i].JointWeights[0] = 1
	}
	host.Drawings.AddDrawing(rendering.Drawing{Material: skinned, Mesh: host.MeshCache().Mesh("material-rig", vertices, indices), ShaderData: skin})
	opt.Skinned = false

	var samples []color.RGBA
	var check func(int)
	check = func(step int) {
		host.RunAfterFrames(7, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			c := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			samples = append(samples, c)
			if step == 0 || step == 2 || step == 4 {
				var data []byte
				host.RunOnRenderThread(func(g *rendering.GPUDevice) {
					data, err = g.TextureReadRegion(ids, matrix.Vec4i{int32(ids.Width / 2), int32(ids.Height / 2), 1, 1})
				})
				must(err)
				want := uint32(73)
				if step == 4 {
					want = 0
				}
				if actual := binary.LittleEndian.Uint32(data); actual != want {
					panic(fmt.Sprintf("step %d: pick ID %d, expected %d", step, actual, want))
				}
			}
			switch step {
			case 0:
				must(instance.SetColor("tint", matrix.ColorGreen()))
			case 1:
				// Swap both visible code and defaults. The explicit green
				// override must survive. Quarter brightness proves new code ran.
				doc.Parameters[0].Default = []matrix.Float{0, 0, 1}
				doc.Nodes = append(doc.Nodes, materials.Constant("half", materials.Float, .25), materials.Apply("dim", "mul", "rgb", "half"))
				doc.Outputs["color"] = "dim"
				must(mat.ReloadProgram(host.ShaderCache(), build()))
			case 2:
				must(instance.ResetProperty("tint"))
			case 3:
				must(opacity.Set(0))
			case 4:
				skin.Activate()
			case 5:
				// Read the opaque skin behind the translucent quad. The red
				// channel comes from its depth, green from its blue channel.
				doc = materials.New("Scene read", materials.DomainUnlit)
				doc.Nodes = []materials.Node{
					materials.Apply("uv", "uv"), materials.Apply("bg", "scene_color", "uv"),
					materials.Apply("depth", "scene_depth", "uv"), materials.Apply("blue", "z", "bg"),
					materials.Constant("zero", materials.Float, 0), materials.Constant("alpha", materials.Float, .75),
					materials.Apply("color", "color", "depth", "blue", "zero"),
				}
				doc.Outputs = map[string]string{"color": "color", "opacity": "alpha"}
				opt.Blend, opt.CastShadows = "transparent", false
				glass, err := host.MaterialCache().InstallProgram(build())
				must(err)
				front, err := glass.NewInstance()
				must(err)
				model := matrix.Mat4Identity()
				model.Translate(matrix.Vec3{0, 0, .4})
				front.SetModel(model)
				host.Drawings.AddDrawing(rendering.Drawing{Material: glass, Mesh: mesh, ShaderData: front})
			case 6:
				fmt.Println("material runtime samples", samples)
				a, b, d, e, f, g := samples[0], samples[1], samples[2], samples[3], samples[4], samples[5]
				if c.R < 120 || c.G < 120 || c.B > 100 || a.R < 100 || a.G > 10 || b.G < 100 || b.R > 10 || d.G < 25 || d.G+5 >= b.G || d.B > 10 ||
					e.B < 25 || e.G > 10 || f.B >= e.B || g.B < 100 || g.R > 10 || g.G > 10 {
					fmt.Fprintln(os.Stderr, "unexpected material runtime samples")
					os.Exit(1)
				}
				os.Exit(0)
			}
			check(step + 1)
		})
	}
	check(0)
}
