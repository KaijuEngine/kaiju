//go:build debug && editor

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func init() { tests["mesh-rvt-material"] = testRVTMaterial }

// A neutral mesh covers the writer. Only its virtual texture can change the
// receiver. The projection lies entirely outside the legacy volume and has a
// non-default tile size, border, physical pool and virtual extent.
func testRVTMaterial(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	ctx := context.Background()
	d, err := authoring.Open(root, "")
	must(err)
	validate := func(count int) {
		report, err := d.ValidateProject(ctx)
		must(err)
		if !report.Valid || report.EditableMaterials != count || report.Materials != count {
			panic(fmt.Sprintf("RVT authoring validation: %+v", report))
		}
		fmt.Printf("RVT validation passed: %d/%d editable materials\n", report.EditableMaterials, report.Materials)
	}
	validate(0)
	cfg := vt.DefaultAsset()
	cfg.Layout, cfg.VirtualSide, cfg.TileSize, cfg.PhysicalSide, cfg.Border = vt.LayoutExtended, 16, 32, 3, 3
	result, err := d.SaveRVT(ctx, authoring.RVTSource{Path: "Content/Surface.rvt", Settings: cfg})
	must(err)
	asset := result["id"].(string)
	save := func(preset string) string {
		id := uuid.NewV7().String()
		state, err := ms.FromPreset(preset)
		must(err)
		field := "roughness"
		if preset == "rvt-receiver" {
			field = "vtDistance"
			// Display a second set of attributes as RGB on request so that the
			// test is independent of scene lighting and specular highlight angle.
			doc := &state.Doc
			doc.Parameters = append(doc.Parameters, m.Parameter{ID: "probe", Type: m.Float, Default: []matrix.Float{0}})
			doc.Nodes = append(doc.Nodes, m.Node{ID: "probe", Op: "param", Ref: "probe"},
				m.Apply("ny", "y", "rvtNormal"), m.Apply("channels", "color", "rvtRoughness", "rvtSpecular", "ny"),
				m.Apply("preview", "mix", "albedo", "channels", "probe"))
			// A .008 height offset cannot be distinguished from zero with
			// an 8-bit code in this volume. Report blue on a precise hit.
			doc.Parameters = append(doc.Parameters, m.Parameter{ID: "extra", Type: m.Float, Default: []matrix.Float{0}})
			doc.Nodes = append(doc.Nodes, m.Node{ID: "extra", Op: "param", Ref: "extra"},
				m.Constant("expected", m.Float, 5.008), m.Constant("precision", m.Float, .0002),
				m.Apply("error", "sub", "rvtHeight", "expected"), m.Apply("delta", "abs", "error"),
				m.Apply("precise", "step", "delta", "precision"), m.Apply("details", "color", "rvtMask", "rvtDisplacement", "precise"),
				m.Apply("display", "mix", "preview", "details", "extra"))
			doc.Outputs["emission"] = "display"
		} else {
			doc := &state.Doc
			doc.Parameters = append(doc.Parameters, m.Parameter{ID: "tilt", Type: m.Vec3, Default: []matrix.Float{0, 1, 0}})
			doc.Nodes = append(doc.Nodes, m.Node{ID: "tilt", Op: "param", Ref: "tilt"}, m.Apply("projectedNormal", "rvt_world_normal", "tilt"))
			doc.Outputs["rvt_normal"] = "projectedNormal"
		}
		base := ""
		value := ms.Parameter(&state.Doc, field).Default[0]
		for _, v := range []matrix.Float{value, .23, value} {
			ms.Parameter(&state.Doc, field).Default[0] = v
			raw, err := authoring.CookStudio(ctx, state, id)
			must(err)
			var data rendering.MaterialData
			must(json.Unmarshal(raw, &data))
			if data.Program == nil || preset == "rvt-receiver" && data.Program.VirtualFeedback == nil || preset == "rvt-writer" && data.Program.RVTWriter == nil {
				panic("RVT asset missing cooked runtime payload")
			}
			must(d.WriteStudio(ctx, "Content/"+preset+".material", id, base, raw))
			saved, _, _, err := d.OpenStudio(id)
			must(err)
			if ms.Revision(saved) != ms.Revision(state) || ms.Parameter(&saved.Doc, field).Default[0] != v {
				panic("RVT graph changed after save")
			}
			state, base = saved, ms.Revision(saved)
		}
		return id
	}
	output, receiver := save("rvt-writer"), save("rvt-receiver")
	validate(2)
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = d.Files
	db.SetProjectContentIndex(d.Cache.List())
	mesh := func(writer bool) []stages.EntityDataBinding {
		return []stages.EntityDataBinding{{RegistraionKey: component.TerrainVTKey(), Fields: map[string]any{"Asset": asset, "Writer": writer, "Receiver": !writer, "Enabled": true}}}
	}
	volume := stages.EntityDescription{Id: "volume", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: component.RVTVolumeKey(), Fields: map[string]any{"Asset": asset, "Minimum": matrix.Vec3{39, 1, -4}, "Maximum": matrix.Vec3{47, 9, 4}, "Enabled": true}}}}
	writer := stages.EntityDescription{Id: "writer", Mesh: "plane", Material: output, Scale: matrix.Vec3{8, 1, 8}, Position: matrix.Vec3{43, 5, 0}, DataBinding: mesh(true)}
	cover := writer
	cover.Id, cover.Material, cover.DataBinding = "cover", assets.MaterialDefinitionPBROpaque, nil
	cover.Position[1] += .025
	rock := stages.EntityDescription{Id: "receiver", Mesh: string(rendering.PrimitiveMeshSphere), Material: receiver, Scale: matrix.Vec3One(), Position: matrix.Vec3{43, 5.25, 0}, DataBinding: mesh(false)}
	scene := stages.Stage{Entities: []stages.EntityDescription{volume, writer, cover, rock}}
	loaded := scene.Load(h)
	if len(loaded.Roots) != 4 {
		panic("RVT fixture did not load")
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{43, 6.6, 4}, matrix.Vec3{43, 5.52, 0})
	source := loaded.Roots[1].ShaderData().(*rendering.PropertyDrawInstance)
	target := loaded.Roots[3].ShaderData().(*rendering.PropertyDrawInstance)
	steps := []string{"color", "override", "height", "roughness", "specular", "normal", "mask", "displacement"}
	must(os.MkdirAll(".cache", 0755))
	var sample func(int)
	sample = func(i int) {
		h.RunAfterFrames(20, func() {
			stats, ok := component.RVTStats(h, asset)
			if !ok || stats.Resident == 0 || stats.Capacity != 9 || stats.MipPages == 0 {
				panic(fmt.Sprintf("empty RVT cache: %+v", stats))
			}
			if h.Window.GpuInstance.PrimaryDevice().SupportsVirtualTextureFeedback() && (stats.FeedbackID == 0 || stats.FeedbackRequests == 0) {
				panic(fmt.Sprintf("missing RVT feedback: %+v", stats))
			}
			shot, err := captureScreenshotImage(h)
			must(err)
			must(writeScreenshotImage(shot, ".cache/mesh-rvt-material-"+steps[i]+".png"))
			w, hgt := shot.Bounds().Dx(), shot.Bounds().Dy()
			red, green, blue := 0, 0, 0
			for y := hgt * 54 / 100; y < hgt*60/100; y++ {
				for x := w * 47 / 100; x < w*53/100; x++ {
					c := shot.RGBAAt(x, y)
					if c.B > 100 {
						blue++
					}
					if int(c.G) > int(c.R)+18 {
						green++
					}
					if int(c.R) > int(c.G)+18 {
						red++
					}
				}
			}
			fmt.Println("RVT", steps[i], "pixels red", red, "green", green, "blue", blue, "resident", stats.Resident, "mip", stats.MipPages, "feedback", stats.FeedbackID, stats.FeedbackRequests)
			switch i {
			case 0:
				if green < 500 {
					panic("missing writer base color")
				}
				must(source.SetColor("base", matrix.Color{.88, .01, .02, 1}))
			case 1:
				if red < 500 {
					panic("material change did not invalidate writer")
				}
				must(source.SetFloat("elevation", -2))
			case 2:
				if green+red > 200 {
					panic("height output did not remove contact")
				}
				must(source.SetFloat("elevation", 0))
				must(target.SetFloat("probe", 1))
				must(source.SetFloat("roughness", 1))
				must(source.SetFloat("specular", 0))
			case 3:
				if red < 500 {
					panic("RVT missing roughness")
				}
				must(source.SetFloat("roughness", 0))
				must(source.SetFloat("specular", 1))
			case 4:
				if green < 500 || blue < 500 {
					panic("RVT missing specular")
				}
				must(source.SetProperty("tilt", matrix.Vec3{1, 0, 0}))
			case 5:
				if blue > 200 {
					panic("RVT normal did not follow writer override")
				}
				must(target.SetFloat("extra", 1))
				must(source.SetFloat("elevation", .008))
			case 6:
				if red < 500 || blue < 500 {
					panic("missing RVT mask or high precision height")
				}
				must(source.SetFloat("mask", 0))
				must(source.SetFloat("displacement", 1))
			case 7:
				if green < 500 || blue < 500 {
					panic("RVT mask or displacement did not follow writer")
				}
				d.Close()
				os.RemoveAll(root)
				fmt.Println("mesh-rvt-material passed")
				os.Exit(0)
			}
			sample(i + 1)
		})
	}
	sample(0)
}
