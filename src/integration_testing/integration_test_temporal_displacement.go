package integration_testing

import (
	"context"

	"kaijuengine.com/engine"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

// The upper pair moves solely with shader time. The lower pair moves
// solely by per-instance graph parameters. The center card combines
// local stretching and parameter changes with a moving joint. All five
// share a static quad.
func newTemporalDisplacedCards(host *engine.Host, unit matrix.Float, main, pane *rendering.RenderView) ([]*matrix.Transform, func(int)) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	build := func(skinned bool) *rendering.Material {
		doc := materials.New("Temporal displacement", materials.DomainUnlit)
		doc.Parameters = []materials.Parameter{{ID: "shift", Type: materials.Vec3, Default: []matrix.Float{0, 0, 0}}}
		doc.Nodes = []materials.Node{
			{ID: "delta", Op: "param", Ref: "shift"},
			materials.Apply("base", "position"),
			materials.Apply("uv", "uv"), materials.Apply("u", "x", "uv"),
			materials.Constant("half", materials.Float, .5),
			materials.Constant("zero", materials.Float, 0),
			materials.Constant("one", materials.Float, 1),
			materials.Apply("left", "step", "u", "half"),
			materials.Apply("split", "color", "left", "one", "zero"),
		}
		doc.Outputs = map[string]string{"position": "displaced", "color": "split"}
		offset := "delta"
		if skinned {
			doc.Domain = materials.DomainSurface
			doc.Parameters = append(doc.Parameters, materials.Parameter{ID: "stretch", Type: materials.Float, Default: []matrix.Float{0}})
			doc.Nodes = append(doc.Nodes,
				materials.Constant("black", materials.Color, 0, 0, 0),
				materials.Node{ID: "amount", Op: "param", Ref: "stretch"},
				materials.Apply("x", "x", "base"),
				materials.Apply("width", "mul", "x", "amount"),
				materials.Apply("warp", "vec3", "width", "zero", "zero"),
				materials.Apply("shape", "add", "delta", "warp"),
			)
			offset = "shape"
			doc.Outputs["color"], doc.Outputs["emission"] = "black", "split"
		} else {
			doc.Nodes = append(doc.Nodes, materials.Apply("clock", "time"), materials.Apply("travel", "mul", "delta", "clock"))
			offset = "travel"
		}
		doc.Nodes = append(doc.Nodes, materials.Apply("displaced", "add", "base", offset))
		data, err := materialbuild.Build(context.Background(), doc, materialbuild.Options{
			ID: "temporal-displacement", IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src",
			Skinned: skinned, PBR: skinned,
		})
		must(err)
		mat, err := host.MaterialCache().InstallProgram(data)
		must(err)
		return mat
	}
	verts, indices := rendering.MeshQuadData()
	for i := range verts {
		verts[i].JointWeights[0] = 1
	}
	mesh := host.MeshCache().Mesh("temporal-displacement", verts, indices)
	var instances [5]*rendering.PropertyDrawInstance
	cards := make([]*matrix.Transform, len(instances))
	mat := build(false)
	for i := range instances {
		if i == 2 {
			mat = build(true)
		}
		instance, err := mat.NewInstance()
		must(err)
		instances[i] = instance
		host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: instance})
		cards[i] = new(matrix.Transform)
		cards[i].SetupRawTransform()
	}
	var start [2]matrix.Vec3
	return cards, func(frame int) {
		main.SetShaderTime(matrix.Float(frame))
		pane.SetShaderTime(matrix.Float(frame) * 1.5)
		for i, d := range instances {
			model := cards[i].WorldMatrix()
			center := cards[i].Position()
			if i < 2 {
				if frame == 0 {
					start[i] = center
				}
				model[12], model[13] = start[i][0], start[i][1]
				d.SetModel(model)
				// Transform just the velocity into the quad's local space.
				model[12], model[13] = 0, 0
				model.Inverse()
				velocity := matrix.Vec3{matrix.Float(1-2*i) * 6 * unit, 0, 0}
				must(d.SetVec3("shift", model.TransformPoint(velocity)))
				continue
			}
			model[12], model[13] = 0, 0
			if i == 4 {
				model[12] = center[0] * .5
				must(d.SetFloat("stretch", .15*matrix.Sin(matrix.Float(frame)*.25)))
			}
			if !d.SkinningHeader().SetSkinPalette([]matrix.Mat4{model}) {
				panic("cannot set displaced material's palette")
			}
			model.Inverse()
			must(d.SetVec3("shift", model.TransformPoint(center)))
		}
	}
}
