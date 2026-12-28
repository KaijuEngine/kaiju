//go:build debug && editor

package integration_testing

import (
	"context"
	"fmt"
	"os"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["mesh-terrain-vt"] = func(h *engine.Host) { testTerrainVolume(h, false) }
	tests["mesh-terrain-vt-editor"] = func(h *engine.Host) { testTerrainVolume(h, true) }
}

type terrainVolumeStep struct {
	name   string
	before func()
}

// Keep an identical cover mesh over the writer. Switching its participation
// must affect the receiver while leaving the projected background unchanged.
func testTerrainVolume(h *engine.Host, editorPreview bool) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	d, err := authoring.Open(root, "")
	must(err)
	id := uuid.NewV7().String()
	state, err := ms.FromPreset("terrain-vt-receiver")
	must(err)
	raw, err := authoring.CookStudio(context.Background(), state, id)
	must(err)
	must(d.WriteStudio(context.Background(), "Content/Stone.material", id, "", raw))
	m, err := mt.Grid(8, 8, 8, 8)
	must(err)
	for range m.Positions {
		m.Colors = append(m.Colors, matrix.Color{.04, .6, .025, 1})
	}
	terrain, err := mt.New("Writer", m)
	must(err)
	compiled, err := publish.Compile(d, &terrain.Doc)
	must(err)
	database := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	database.Pfs = d.Files
	database.SetProjectContentIndex(d.Cache.List())
	binding := func(writer bool) []stages.EntityDataBinding {
		return []stages.EntityDataBinding{{RegistraionKey: component.TerrainVTKey(), Fields: map[string]any{"Writer": writer, "Receiver": !writer, "Enabled": true}}}
	}
	writer := stages.EntityDescription{Id: "writer", Mesh: compiled.Asset, Material: assets.MaterialDefinitionPBROpaque, Scale: matrix.Vec3One(), DataBinding: binding(true)}
	cover := writer
	cover.Id = "cover"
	cover.Position[1] = .015
	cover.DataBinding = nil
	rock := stages.EntityDescription{Id: "rock", Mesh: string(rendering.PrimitiveMeshSphere), Material: id, Scale: matrix.Vec3One(), Position: matrix.Vec3{0, .25, 0}, DataBinding: binding(false)}
	s := stages.Stage{Entities: []stages.EntityDescription{writer, cover, rock}}
	var steps []terrainVolumeStep
	prefix := "integration_test_mesh_terrain_vt_"
	if editorPreview {
		steps = previewTerrainVolume(h, s)
		prefix += "editor_"
	} else {
		result := s.Load(h)
		if len(result.Roots) != 3 {
			panic("failed to load terrain VT fixture")
		}
		active := result.Roots[0]
		steps = []terrainVolumeStep{{"on", nil}, {"off", active.Deactivate}, {"restored", active.Activate}}
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 1.6, 4}, matrix.Vec3{0, .52, 0})
	var scores []int
	var sample func(int)
	sample = func(i int) {
		if step := steps[i].before; step != nil {
			step()
		}
		h.RunAfterFrames(18, func() {
			shot, err := captureScreenshotImage(h)
			must(err)
			must(writeScreenshotImage(shot, prefix+steps[i].name+".png"))
			score := 0
			w, height := shot.Bounds().Dx(), shot.Bounds().Dy()
			for y := height / 3; y < height*2/3; y++ {
				for x := w * 2 / 5; x < w*3/5; x++ {
					c := shot.RGBAAt(x, y)
					if int(c.G) > int(c.R)+10 {
						score++
					}
				}
			}
			fmt.Println("VT", steps[i].name, "green pixels", score)
			scores = append(scores, score)
			if i == len(steps)-1 {
				for n := 1; n < len(scores); n++ {
					on, off := n-1, n
					if n%2 == 0 {
						on, off = off, on
					}
					if scores[on]-scores[off] < 500 {
						panic("terrain contact did not follow " + steps[n].name)
					}
				}
				d.Close()
				os.RemoveAll(root)
				fmt.Println("mesh-terrain-vt passed")
				os.Exit(0)
			}
			sample(i + 1)
		})
	}
	sample(0)
}
