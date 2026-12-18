//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["stage-thumbnails"] = testStageThumbnails }

func testStageThumbnails(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("stage-thumbnails: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.WriteFile(pfs.ProjectConfigFile, []byte("{}"), 0644))
	must(fs.MkdirAll("Content", 0755))
	must(ed.Cache().SetFolder("Content"))
	mat := uuid.NewV7().String()
	material := func(preset string) {
		state, err := ms.FromPreset(preset)
		must(err)
		raw, err := authoring.CookStudio(context.Background(), state, mat)
		must(err)
		_, err = db.SaveDocument("Glaze", mat, raw, db.Material{}, fs, ed.Cache())
		must(err)
	}
	material("plastic")
	swatch := func(c color.RGBA) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		var buf bytes.Buffer
		must(png.Encode(&buf, img))
		return buf.Bytes()
	}
	tex, err := db.CreateDocumentAt(fs, ed.Cache(), "Content/Wall.png", swatch(color.RGBA{25, 75, 156, 255}))
	must(err)
	const modelPath = "Content/Backdrop.glb"
	writeMesh := func(width matrix.Float) {
		verts, indices, _ := rendering.BuiltInMeshData("cube")
		for i := range verts {
			verts[i].Position[0] *= width
		}
		data, err := (kaiju_mesh.KaijuMesh{Name: "Backdrop", Verts: verts, Indexes: indices}).Serialize()
		must(err)
		must(fs.WriteFile(modelPath, data, 0644))
	}
	writeMesh(1)
	_, err = db.Import(modelPath, fs, ed.Cache(), "")
	must(err)
	mesh, err := ed.Cache().Resolve(modelPath)
	must(err)
	type entity = stages.EntityDescription
	wall := entity{Id: "wall", Name: "Wall", Mesh: mesh.Id(), Material: "basic.material", Textures: []string{tex.Id()},
		Position: matrix.Vec3{0, 0, -2}, Scale: matrix.Vec3{10, 6, .3}}
	orb := entity{Id: "orb", Name: "Orb", Mesh: string(rendering.PrimitiveMeshSphere), Material: mat, Scale: matrix.Vec3One()}
	rig := entity{Id: "rig", Name: "Rig", Scale: matrix.Vec3One(), Position: matrix.Vec3{0, 0, 5}, Children: []entity{
		{Id: "main", Name: "Camera", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{
			RegistraionKey: camera.BindingKey(), Fields: map[string]any{"IsMainCamera": true, "Type": 1, "Width": 7, "Height": 4, "FitViewport": true, "NearPlane": .05, "FarPlane": 50, "FOV": 60},
		}}},
	}}
	save := func(name, id string, entities ...entity) string {
		scene := stages.Stage{Entities: entities}
		raw, err := json.Marshal(scene.ToMinimized())
		must(err)
		item, err := db.SaveDocument(name, id, raw, db.Stage{}, fs, ed.Cache())
		must(err)
		return item.Id()
	}
	id := save("Atrium", "", rig, wall, orb)
	// The second Stage is outside the default camera's frustum.
	platform := entity{Id: "base", Name: "Platform", Position: matrix.Vec3{42, -1, 15}, Scale: matrix.Vec3{5, .3, 4}, Mesh: "cube", Material: "basic.material"}
	column := entity{Id: "column", Name: "Column", Position: matrix.Vec3{41, 0, 15}, Scale: matrix.Vec3{1, 2, 1}, Mesh: "cube", Material: "basic.material"}
	top := orb
	top.Position = matrix.Vec3{43, .2, 15}
	other := save("Lookout", "", platform, column, top)
	assets := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	assets.Pfs = fs
	assets.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, doc *document.Document) { docs[filepath.Base(path)] = doc }
	stage := new(stage_workspace.StageWorkspace)
	must(stage.Initialize(ed))
	library := new(content_workspace.ContentWorkspace)
	must(library.Initialize(ed))
	library.Close()
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	host.SetFrameRateLimit(60)
	m := ed.StageView().Manager()
	draft := m.AddEntity("Unsaved", matrix.Vec3{2, 3, 4})
	m.SelectEntity(draft)
	view := ed.StageView().Camera().Camera().View()
	var selected string
	_, err = content_selector.Show(ed, "Stage", func(key string) { selected = key }, nil)
	must(err)
	markup.InspectDocument = nil
	el := func(doc *document.Document, key string) *document.Element {
		e, ok := doc.GetElementById(key)
		if !ok {
			fail("missing " + key)
		}
		return e
	}
	picker := docs["content_selector_overlay.go.html"]
	art := el(picker, "preview-"+id)
	shot := func(name string) { takeScreenshotToFile(host, "integration_test_stage_thumbnails_"+name+".png") }
	var original *rendering.Texture
	var before *image.RGBA
	var step int
	start := time.Now()
	var check func()
	check = func() {
		if time.Since(start) > 60*time.Second {
			fail(fmt.Sprintf("timeout at step %d", step))
		}
		if step == 6 {
			if el(library.Doc, other).Children[0].HasClass("ready") || el(library.Doc, "hero").HasClass("ready") {
				host.RunAfterFrames(4, check)
				return
			}
			if _, err := ed.contentPreview.LoadPreviewImage(other); err == nil {
				fail("empty Stage still shows its previous rendering")
			}
			ed.cleanup()
			os.Exit(0)
		}
		for _, key := range []string{id, other} {
			preview := el(picker, "preview-"+key)
			if !preview.HasClass("ready") {
				host.RunAfterFrames(4, check)
				return
			}
			tex := preview.Children[0].UIPanel.Background()
			tile := el(library.Doc, key).Children[0]
			shelf := el(docs["stage_workspace_content.go.html"], key)
			if tex == nil || tex.Width != 320 || tex.Height != 180 || !tile.HasClass("ready") ||
				tile.Children[0].UIPanel.Background() != tex || shelf.Children[0].UIPanel.Background() != tex {
				fail("missing or inconsistent Stage preview " + key)
			}
		}
		panel := art.Children[0]
		img, err := captureScreenshotImage(host)
		must(err)
		model := panel.UI.PaintModel()
		x, y := host.Window.Width()/2+int(model[12]), host.Window.Height()/2-int(model[13])
		if before != nil {
			changed := 0
			for j := y - 16; j < y+16; j++ {
				for i := x - 32; i < x+32; i++ {
					if !isColorNear(img.RGBAAt(i, j), before.RGBAAt(i, j), 30) {
						changed++
					}
				}
			}
			if changed < 75 {
				host.RunAfterFrames(5, check)
				return
			}
			if panel.UIPanel.Background() != original {
				fail("replaced live thumbnail texture")
			}
		}
		before = img
		if !m.IsNew() || len(m.List()) != 1 || len(m.Selection()) != 1 || m.Selection()[0] != draft ||
			draft.Transform.Position() != (matrix.Vec3{2, 3, 4}) || ed.StageView().Camera().Camera().View() != view {
			fail("preview changed the unsaved Stage, camera or selection")
		}
		switch step {
		case 0:
			c := img.RGBAAt(x, y)
			overview := el(picker, "preview-"+other).Children[0].UI.PaintModel()
			orbColor := img.RGBAAt(host.Window.Width()/2+int(overview[12])+6, host.Window.Height()/2-int(overview[13]))
			if int(c.R) < int(c.G)+25 || int(orbColor.R) < int(orbColor.G)+25 {
				host.RunAfterFrames(5, check)
				before = nil
				return
			}
			original = panel.UIPanel.Background()
			shot("picker")
			orb.Position[0] = 1.4
			save("Atrium", id, rig, wall, orb)
			ed.Events().OnContentChangesSaved.Execute(id)
		case 1:
			material("clear-coat")
			ed.Events().OnContentChangesSaved.Execute(mat)
		case 2:
			must(ed.Cache().WriteDocument(fs, tex.Id(), swatch(color.RGBA{190, 80, 28, 255})))
			must(host.TextureCache().ReloadTexture(tex.Id(), textures.TextureFilterLinear))
			ed.Events().OnContentChangesSaved.Execute(tex.Id())
		case 3:
			writeMesh(.4)
			_, err := db.Reimport(mesh.Id(), fs, ed.Cache())
			must(err)
			ed.Events().OnContentChangesSaved.Execute(mesh.Id())
		case 4:
			config := lighting.Default()
			profile := config.Default
			profile.Post.Exposure = .2
			doc := authoring.Document{Files: fs}
			must(doc.SaveLighting(config, config.With(id, "", profile, false)))
			ed.contentPreview.LightingSaved()
		case 5:
			art.Parent.Value().UI.ExecuteEvent(ui.EventTypeClick)
			if selected != id {
				fail("picker returned wrong Stage")
			}
			host.RunAfterFrames(6, func() {
				shot("stage")
				stage.Close()
				library.Open()
				el(library.Doc, other).UI.ExecuteEvent(ui.EventTypeClick)
			})
			host.RunAfterFrames(15, func() {
				if el(library.Doc, "detailPreview").UIPanel.Background() != el(library.Doc, other).Children[0].Children[0].UIPanel.Background() {
					fail("wrong details preview")
				}
				shot("browser")
				save("Lookout", other)
				ed.Events().OnContentChangesSaved.Execute(other)
				step++
				host.RunAfterFrames(5, check)
			})
			return
		}
		step++
		host.RunAfterFrames(10, check)
	}
	host.RunAfterFrames(12, check)
}
