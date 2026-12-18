//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"slices"
	"strings"
	"time"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/engine_entity_data/content_id"
	sprites "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["mixed-2d-profile"] = mixed2DProfile }

// Reorder transparent layers, alternate materials on a shared atlas, then
// restore the original content. Use a single view and sample completed GPU
// timestamps separately from capture readbacks and material compilation.
func mixed2DProfile(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, why any) {
		if !ok {
			panic(fmt.Sprint("mixed-2d-profile: ", why))
		}
	}
	ed, err := newWorkspaceTestEditor(h)
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()
	must(fs.MkdirAll("Content", 0755))
	atlas := image.NewNRGBA(image.Rect(0, 0, 48, 16))
	for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		draw.Draw(atlas, image.Rect(16*i, 0, 16*i+16, 16), image.NewUniform(c), image.Point{}, draw.Src)
	}
	var pngData bytes.Buffer
	must(png.Encode(&pngData, atlas))
	must(fs.WriteFile("Content/Strip.png", pngData.Bytes(), 0644))
	must(cache.Build(fs))
	sheet, err := authoring.NewSprite(fs, cache, "Content/Strip.png", "Content/Strip.sprite")
	must(err)
	doc := sheet.Document()
	doc.PixelsPerUnit, doc.Regions = 16, nil
	for i, id := range []string{"red", "green", "blue"} {
		f := visual2d.Frame{Source: matrix.Vec4i{int32(16 * i), 0, 16, 16}, Size: matrix.Vec2i{16, 16}, Pivot: matrix.Vec2{8, 8}}
		doc.Regions = append(doc.Regions, visual2d.Region{ID: id, Name: id, Frame: f})
	}
	doc.Tiles = []visual2d.Tile{{ID: "grass", Name: "Grass", Region: "green", Pivot: matrix.Vec2{8, 8}}}
	must(sheet.Edit(doc))
	must(sheet.Save())
	must(cache.SetFolder("Content"))
	state, err := ms.FromPreset("sprite-unlit")
	must(err)
	materialID := uuid.NewV7().String()
	raw, err := authoring.CookStudio(context.Background(), state, materialID)
	must(err)
	_, err = db.SaveDocument(state.Doc.Name, materialID, raw, db.Material{}, fs, cache)
	must(err)
	database := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	database.Pfs = fs
	database.SetProjectContentIndex(cache.List())

	cam := cameras.NewStandardCameraOrthographic(8, 4.5, float32(h.Window.Width()), float32(h.Window.Height()), matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	h.Cameras.Primary.Camera = cam
	view, ok := h.RenderViews.Default()
	check(ok, "missing default view")
	view.SetCamera(cam)
	view.SetLayerMask(rendering.RenderLayerWorld)
	view.SetTemporalAA(false)
	// The two halves of the strip occupy chunks -1 and 0.
	cells := tilemap.Cells{}
	for x := -5; x <= 4; x++ {
		cells[tilemap.Coord{X: x}] = tilemap.Cell{X: x, Tile: "grass"}
	}
	encoded, err := cells.Encode()
	must(err)
	ground := grid.NewLayer(h, h.NewEntity(), "Ground")
	id := content_id.Sprite(doc.ContentID)
	must(ground.Refresh(grid.GridEntityData{CellSize: matrix.Vec2{1, 1}, Origin: matrix.Vec2{0, -2.25}}, grid.LayerEntityData{Visible: true, Tileset: id, SortingLayer: -1, Cells: encoded}))
	check(len(ground.Drawings()) == 2, "expected two terrain batches")
	opaque, err := h.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	must(err)
	cube := h.NewEntity()
	cube.Transform.SetPosition(matrix.Vec3{2.5, 1.5, -1})
	cube.Transform.SetScale(matrix.Vec3{.8, .8, .8})
	data := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	data.Color = matrix.Color{1, 1, 0, 1}
	data.UVs = matrix.Vec4{0, 0, 1, 1}
	h.Drawings.AddDrawing(rendering.Drawing{Transform: &cube.Transform, Mesh: rendering.NewMeshCube(h.MeshCache()), Material: opaque, ShaderData: data})
	layer := vfx.Layer{Name: "Spark", Capacity: 1, Lifetime: matrix.Vec2{6, 6}, Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 1}}},
		Appearance: vfx.Appearance{Shape: "sprite", Texture: doc.Texture, Blend: "weighted", Size: []matrix.Float{.7}, Color: []string{"#ffffff"}}}
	plan, err := vfx.Compile(vfx.NewEffect("Spark", layer))
	must(err)
	fx, err := effects.New2D(h, plan, effects.SpriteOptions{Sprite: doc.ContentID, Region: "green", Order: rendering.DrawOrder{Entity: "Spark", Order: 150}})
	must(err)
	fx.Step(vfx.Tick, matrix.Vec3{-2.5, 1.5, 0})
	var scene []rendering.Drawing
	var entities [98]*engine.Entity
	for i := range entities {
		entities[i] = h.NewEntity()
	}
	set := func(reverse, alternate bool) {
		for _, d := range scene {
			sprite.ReleaseDrawing(h, d)
		}
		scene = scene[:0]
		for i, e := range entities {
			name := fmt.Sprintf("sprite-%02d", i)
			s := sprites.SpriteRendererEntityData{Sprite: id, Region: "red", Tint: matrix.ColorWhite(), Opacity: .65, Parallax: matrix.Vec2{1, 1}, Order: int32(i), Size: matrix.Vec2{.49, .20}}
			if i%2 == 1 {
				s.Region = "blue"
			}
			if i < 96 {
				e.Transform.SetPosition(matrix.Vec3{matrix.Float(i%12)*.6 - 3.3, matrix.Float(i/12)*.25 - .9, 0})
				if alternate && i%2 == 1 {
					s.Material = content_id.Material(materialID)
				}
			} else {
				e.Transform.SetPosition(matrix.Vec3{0, 1.5, 0})
				s.Size = matrix.Vec2{.8, .8}
				if reverse {
					s.Order = 193 - s.Order
				}
			}
			draws, _, err := s.Drawings(e, h, name)
			must(err)
			scene = append(scene, draws...)
		}
		h.Drawings.AddDrawings(scene)
	}
	device := h.Window.GpuInstance.PrimaryDevice()
	fmt.Printf("mixed-2d-profile GPU %s, %dx%d\n", device.PhysicalDevice.Properties.DeviceName, h.Window.Width(), h.Window.Height())
	stop := device.ObserveGPUTiming()
	must(os.MkdirAll(".cache", 0755))
	var original *image.RGBA
	var baseline int
	cases := []string{"common", "reversed", "alternating", "restored"}
	var run func(idx int)
	run = func(idx int) {
		if idx == len(cases) {
			stop()
			fx.Close()
			ground.Close()
			ed.cleanup()
			fmt.Println("mixed-2d-profile passed")
			os.Exit(0)
		}
		name := cases[idx]
		set(idx == 1, idx == 2)
		var samples []time.Duration
		var sequence uint64
		start := time.Now()
		var tick func()
		tick = func() {
			timing := device.GPUTiming()
			check(time.Since(start) < 15*time.Second, "GPU timestamps unavailable")
			if timing.Supported && timing.Sequence != sequence && timing.Duration > 0 {
				sequence = timing.Sequence
				samples = append(samples, timing.Duration)
			}
			if len(samples) < 40 {
				h.RunAfterFrames(1, tick)
				return
			}
			rows := h.Drawings.WorldBatches(view, 0)
			switches, ordered, particles, meshes, tiles := 0, 0, 0, 0, 0
			var prev *rendering.DrawOrder
			for i, b := range rows {
				if i > 0 && rows[i-1].Binding != b.Binding {
					switches++
				}
				if b.Order != nil {
					check(b.Transparent, "ordered group missing blending")
				}
				if b.Order == nil {
					meshes++
					continue
				}
				if prev != nil {
					check(rendering.CompareDrawOrder(prev, b.Order) <= 0, fmt.Sprintf("order %+v before %+v", prev, b.Order))
				}
				prev = b.Order
				if strings.HasPrefix(b.Order.Entity, "sprite-") {
					ordered++
				}
				if b.VFX {
					particles += b.Instances
				}
				if b.Order.Entity == "Ground" {
					tiles++
				}
			}
			samples = samples[8:]
			slices.Sort(samples)
			fmt.Printf("mixed-2d-profile %s: samples=%d GPU p50=%s p95=%s batches=%d switches=%d sprites=%d particles=%d terrain=%d meshes=%d\n", name, len(samples), samples[len(samples)/2], samples[30], len(rows), switches, ordered, particles, tiles, meshes)
			check(ordered == 98 && particles == 1 && meshes == 1 && tiles == 2, "unexpected visible scene")
			if idx == 0 {
				baseline = switches
			} else if idx == 2 {
				check(switches >= baseline+94, "missing material transitions")
			} else {
				check(switches == baseline, "unexpected material transitions")
			}
			img, err := captureScreenshotImage(h)
			must(err)
			must(writeScreenshotImage(img, ".cache/mixed-2d-"+name+".png"))
			width, height := img.Rect.Dx(), img.Rect.Dy()
			y := height / 6
			if img.RGBAAt(3*width/16, y).G < 150 {
				y = height - 1 - y
			}
			center := img.RGBAAt(width/2, y)
			green := img.RGBAAt(width*3/16, y)
			yellow := img.RGBAAt(width*13/16, y)
			check(green.G > 150 && green.R < 50 && green.B < 50, fmt.Sprintf("missing effect %v", green))
			check(yellow.R > 150 && yellow.G > 150 && yellow.B < 60, fmt.Sprintf("missing cube %v", yellow))
			delta := int(center.R) - int(center.B)
			check(idx == 1 && delta > 20 || idx != 1 && delta < -20, fmt.Sprintf("alpha order %s %v", name, center))
			seam := height * 8 / 9
			if y != height/6 {
				seam = height - 1 - seam
			}
			for x := 0; x < width; x++ {
				p := img.RGBAAt(x, seam)
				check(p.G >= 245 && p.R <= 10 && p.B <= 10, fmt.Sprintf("seam or bleed at %d: %v", x, p))
			}
			if idx == 0 {
				original = img
			} else if idx == 3 {
				check(bytes.Equal(original.Pix, img.Pix), "restored frame changed")
			}
			run(idx + 1)
		}
		h.RunAfterFrames(10, tick)
	}
	run(0)
}
