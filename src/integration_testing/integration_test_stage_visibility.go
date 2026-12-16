//go:build debug && editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func init() { tests["stage-visibility"] = testStageVisibility }

// Load two linked copies of one GLB part from a serialized stage. Check pixels
// as well as entity flags so a stale draw cannot pass the pickup/retry test.
func testStageVisibility(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	verts, indexes := rendering.MeshQuadData()
	for i := range verts {
		verts[i].Color = matrix.ColorRed()
	}
	part := kaiju_mesh.KaijuMesh{Key: "key", Name: "Key", Verts: verts, Indexes: indexes}
	data, err := part.Serialize()
	must(err)
	file, err := os.CreateTemp("", "stage-visibility-*.glb")
	must(err)
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	must(file.Close())
	must(err)
	key := stages.EntityDescription{
		Mesh:     kaiju_mesh.MeshRefString(file.Name(), part.Key),
		Material: assets.MaterialDefinitionUnlit, Scale: matrix.Vec3One(),
	}
	left, right := key, key
	left.Position[0], right.Position[0] = -1, 1
	stage := stages.Stage{Entities: []stages.EntityDescription{{
		Scale: matrix.Vec3One(), Children: []stages.EntityDescription{left, right},
	}}}
	raw, err := json.Marshal(stage.ToMinimized())
	must(err)
	stage, err = stages.Deserialize(raw)
	must(err)
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	parent := stage.Load(host).Roots[0]
	pickup := parent.Children[0]
	steps := []struct {
		change func()
		want   [2]bool
	}{
		{nil, [2]bool{true, true}},
		{pickup.Deactivate, [2]bool{false, true}},
		{parent.Deactivate, [2]bool{false, false}},
		{parent.Activate, [2]bool{false, true}},
		{pickup.Activate, [2]bool{true, true}},
	}
	var run func(int)
	run = func(i int) {
		if i == len(steps) {
			fmt.Println("stage-visibility passed")
			os.Exit(0)
		}
		step := steps[i]
		if step.change != nil {
			step.change()
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			w, y := img.Bounds().Dx(), img.Bounds().Dy()/2
			var red [2]int
			for x := range w {
				p := img.RGBAAt(x, y)
				if p.R > 50 && p.G < p.R/2 && p.B < p.R/2 {
					red[x*2/w]++
				}
			}
			for side, visible := range step.want {
				if parent.Children[side].IsActive() != visible || (visible && red[side] < w/50) || (!visible && red[side] != 0) {
					panic(fmt.Sprintf("stage-visibility step %d: want %v, red pixels %v", i, step.want, red))
				}
			}
			run(i + 1)
		})
	}
	run(0)
}
