package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() { tests["material-gameplay"] = testMaterialGameplay }

type gameplayGauge struct{ Charge matrix.Float }

// Exercise GPU uploads, the generated material ABI and live gameplay binding.
// A manual green override must survive both source removal and driver removal.
func testMaterialGameplay(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	d := materials.New("Gameplay", materials.DomainUnlit)
	d.Parameters = []materials.Parameter{{ID: "tint", Type: materials.Color, Default: []matrix.Float{1, 0, 0}}}
	d.Nodes = []materials.Node{{ID: "tint", Op: "param", Ref: "tint"}}
	d.Outputs["color"] = "tint"
	data, err := materialbuild.Build(context.Background(), d, materialbuild.Options{ID: "material-gameplay", IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src"})
	must(err)
	data.Program.Surface.Shader.Responses = []materials.Response{{ID: "charge", Type: "float", Tracks: []materials.ResponseTrack{{Parameter: "tint", Keys: []materials.ResponseKey{
		{Position: 0, Value: []matrix.Float{1, 0, 0}, Mode: "linear"},
		{Position: 1, Value: []matrix.Float{0, 0, 1}, Mode: "linear"},
	}}}}}
	raw, err := json.Marshal(data)
	must(err)
	var reopened rendering.MaterialData
	must(json.Unmarshal(raw, &reopened))
	mat, err := host.MaterialCache().InstallProgram(reopened)
	must(err)
	draw, err := mat.NewInstance()
	must(err)
	must(draw.SetColor("tint", matrix.ColorGreen()))
	e := host.NewEntity()
	e.StoreShaderData(draw)
	host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: rendering.NewMeshQuad(host.MeshCache()), ShaderData: draw})
	key := pod.QualifiedNameForLayout(gameplayGauge{})
	rawLink, err := response.Update("", response.Binding{Response: "charge", Component: key, Field: "Charge", Range: &[2]matrix.Float{0, 100}}, false)
	must(err)
	gauge := engine.AddComponent[gameplayGauge](e)
	engine.AddComponent(e, response.MaterialResponse{Bindings: rawLink})
	expected := []int{0, 2, 1, 0, 1}
	var next func(int)
	next = func(step int) {
		host.RunAfterFrames(7, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			pixel := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			rgb := []int{int(pixel.R), int(pixel.G), int(pixel.B)}
			i := expected[step]
			if rgb[i] < 50 || rgb[i] < max(rgb[(i+1)%3], rgb[(i+2)%3])+30 {
				panic(fmt.Sprintf("step %d expected channel %d at center, got %v", step, i, pixel))
			}
			switch step {
			case 0:
				gauge.Charge = 100
			case 1:
				engine.RemoveComponent[gameplayGauge](e)
			case 2:
				engine.AddComponent[gameplayGauge](e)
			case 3:
				engine.RemoveComponent[response.MaterialResponse](e)
			case 4:
				fmt.Println("material-gameplay passed, runtime colors and restoration verified")
				os.Exit(0)
			}
			next(step + 1)
		})
	}
	next(0)
}
