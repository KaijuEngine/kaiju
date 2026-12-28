//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() {
	tests["mesh-terrain"] = func(host *engine.Host) { integrationMeshTerrain(host, false) }
	tests["mesh-terrain-weights"] = func(host *engine.Host) { integrationMeshTerrain(host, true) }
}

func integrationMeshTerrain(host *engine.Host, weights bool) {
	root := automationEditorFixture()
	ed, w, h, cleanup, err := editor.IntegrationMeshTerrain(host, root)
	if err != nil {
		panic(err)
	}
	script, err := os.ReadFile("docs/examples/automation/mesh_terrain.lua")
	if err != nil {
		panic(err)
	}
	tree := terrainTestPlant(ed)
	params := map[string]string{"step": "apply", "tree": tree}
	if weights {
		state, err := ms.FromPreset("terrain-weights")
		if err != nil {
			panic(err)
		}
		id := uuid.NewV7().String()
		raw, err := authoring.CookStudio(context.Background(), state, id)
		if err != nil {
			panic(err)
		}
		d := &authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache()}
		if err := d.WriteStudio(context.Background(), "Content/Slopes.material", id, "", raw); err != nil {
			panic(err)
		}
		ed.Events().OnContentAdded.Execute([]string{id})
		params["weights"] = id
	}
	req, err := json.Marshal(map[string]any{"script": string(script), "params": params})
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(6, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if _, err := h(ctx, "execute", req); err != nil {
				panic(err)
			}
			path := "integration_test_mesh_terrain_view.png"
			if weights {
				path = "integration_test_mesh_terrain_weights.png"
				host.RunAfterTime(5*time.Second, func() {
					if ready, _ := w.AutomationPreviewStatus(); !ready {
						status, _ := w.Doc.GetElementById("status")
						fmt.Println("Waiting for Shaded section cook:", status.Attribute("title"))
					}
				})
				for {
					if _, err := h(ctx, "execute", json.RawMessage(`{"script":"assert(kaiju.capture.targets().terrain.ready)"}`)); err == nil {
						break
					}
					if ctx.Err() != nil {
						panic("timed out waiting for terrain weight textures")
					}
					time.Sleep(25 * time.Millisecond)
				}
			}
			captureTerrainPreview(ctx, h, "Shaded", path)
			host.RunOnMainThread(func() {
				host.RunAfterFrames(4, func() {
					s, err := w.TerrainSnapshot()
					if err != nil || len(s.Mesh.Indices) != 8192*3 || len(s.Mesh.Weights["grass"]) != 4225 {
						panic(fmt.Sprintf("terrain preview failed: %v", err))
					}
					w.Undo()
					if u, err := w.TerrainSnapshot(); err != nil || len(u.Mesh.Indices) != 0 {
						panic("terrain apply was not a single undo step")
					}
					w.Redo()
					if r, err := w.TerrainSnapshot(); err != nil || len(r.Mesh.Indices) != 8192*3 {
						panic("terrain redo failed")
					}
					checkTerrainRoundTrip(ed, w)
					deadline := time.Now().Add(30 * time.Second)
					var waitForShaded func()
					waitForShaded = func() {
						if weights && time.Now().Before(deadline) {
							ready, _ := w.AutomationPreviewStatus()
							if !ready || w.PreviewRenderView().GeometryStats().SourceTriangles < 8192 {
								host.RunAfterFrames(1, waitForShaded)
								return
							}
						}
						checkTerrainFoliage(host, w, tree)
						shot, err := captureScreenshotImage(host)
						if err != nil {
							panic(err)
						}
						if err := writeScreenshotImage(shot, "integration_test_mesh_terrain.png"); err != nil {
							panic(err)
						}
						checkTerrainClusters(host, w, func() {
							checkTerrainStage(ed, w, root)
							host.RunAfterFrames(16, func() {
								checkTerrainStageCapture(ed)
								cleanup()
								os.RemoveAll(root)
								fmt.Println("mesh-terrain passed")
								os.Exit(0)
							})
						})
					}
					host.RunAfterFrames(10, waitForShaded)
				})
			})
		}()
	})
}

func checkTerrainFoliage(host *engine.Host, w *mesh_terrain_workspace.Workspace, tree string) {
	mesh, ok := host.MeshCache().FindMesh(tree)
	if !ok || !mesh.IsReady() {
		panic("shaded terrain preview did not load the compiled fir mesh")
	}
	// With weight maps the ground also contributes virtualized geometry.
	stats := w.PreviewRenderView().GeometryStats()
	s, err := w.TerrainSnapshot()
	if err != nil {
		panic(err)
	}
	if stats.Static.Placements == 0 && (stats.SourceTriangles == 0 || s.Doc.TextureChannels != "" && stats.SourceTriangles <= 8192) {
		panic(fmt.Sprintf("no rendered foliage in shaded terrain preview: %+v", stats))
	}
	fmt.Printf("Mesh Terrain foliage submitted %d static placements, %d virtualized source triangles\n", stats.Static.Placements, stats.SourceTriangles)
}

// Request the actual render target on the automation goroutine. A blank
// frame or an editor composite is not a usable terrain preview.
func captureTerrainPreview(ctx context.Context, h mcp.Handler, mode, path string) []byte {
	if _, err := h(ctx, "execute", json.RawMessage(`{"script":"assert(kaiju.capture.targets().terrain.ready)"}`)); err != nil {
		panic(err)
	}
	r, err := h(ctx, "capture", json.RawMessage(`{"target":"terrain","settle":6}`))
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		panic(err)
	}
	b := img.Bounds()
	meta, ok := r.Data.(map[string]any)
	if !ok || meta["target"] != "terrain" || meta["mode"] != mode || meta["width"] != b.Dx() || meta["height"] != b.Dy() || b.Dx() < 160 || b.Dy() < 90 {
		panic(fmt.Sprintf("invalid terrain capture metadata %v for %v", r.Data, b))
	}
	colors := map[[3]uint32]bool{}
	for y := b.Min.Y; y < b.Max.Y; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			r, g, b, a := img.At(x, y).RGBA()
			if a != 0 {
				colors[[3]uint32{r, g, b}] = true
			}
		}
	}
	if len(colors) < 32 {
		panic("empty terrain preview PNG")
	}
	if err := os.WriteFile(path, r.PNG, 0600); err != nil {
		panic(err)
	}
	fmt.Printf("Mesh Terrain %s capture %dx%d, %d sampled colors\n", mode, b.Dx(), b.Dy(), len(colors))
	return r.PNG
}

// Use a real, locally compiled project mesh to exercise both the batched
// preview and the editable foliage children created when publishing.
func terrainTestPlant(ed *editor.Editor) string {
	s, err := mt.New("Fir", mt.Mesh{})
	if err != nil {
		panic(err)
	}
	for i, size := range []matrix.Vec3{{.15, 1, .15}, {1.15, 1.35, 1.15}, {.88, 1.25, .88}, {.6, 1, .6}} {
		kind := "cone"
		if i == 0 {
			kind = "cylinder"
		}
		if err := s.Apply(mt.Operation{Tool: kind, Size: size, Segments: 9, Center: matrix.Vec3{0, .4 + matrix.Float(i)*.49, 0}}); err != nil {
			panic(err)
		}
	}
	for i, c := range []matrix.Color{{.14, .064, .026, 1}, {.011, .072, .037, 1}, {.02, .105, .052, 1}, {.042, .144, .08, 1}} {
		if err := s.Apply(mt.Operation{Tool: "vertexPaint", Mode: "section", Brush: mt.BrushOptions{HitFace: 1 + firstTerrainFace(&s.Mesh, i)}, Strength: 1, Color: c}); err != nil {
			panic(err)
		}
	}
	if err := s.Apply(mt.Operation{Tool: "merge"}); err != nil {
		panic(err)
	}
	if err := s.Apply(mt.Operation{Tool: "pivot"}); err != nil {
		panic(err)
	}
	d := &authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache()}
	compiled, err := publish.Compile(d, &s.Doc)
	if err != nil {
		panic(err)
	}
	return compiled.Asset
}

func firstTerrainFace(m *mt.Mesh, section int) int {
	for i, id := range m.Sections {
		if id == section {
			return i
		}
	}
	panic("missing section in foliage prototype")
}

func checkTerrainClusters(host *engine.Host, w *mesh_terrain_workspace.Workspace, next func()) {
	display, ok := w.Doc.GetElementById("display")
	if !ok {
		panic("missing terrain display picker")
	}
	for range 5 {
		display.UI.ExecuteEvent(ui.EventTypeClick)
	}
	// Virtualized geometry builds off the UI thread. Wait for rendered
	// clusters, rather than assuming the cook takes a fixed frame count.
	deadline := time.Now().Add(30 * time.Second)
	var poll func()
	poll = func() {
		stats := w.PreviewRenderView().GeometryStats()
		if stats.Clusters == 0 || stats.SourceTriangles < 8192 {
			if time.Now().After(deadline) {
				panic(fmt.Sprintf("terrain cluster preview timed out: %+v", stats))
			}
			host.RunAfterFrames(1, poll)
			return
		}
		host.RunAfterFrames(3, func() {
			shot, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err = writeScreenshotImage(shot, "integration_test_mesh_terrain_clusters.png"); err != nil {
				panic(err)
			}
			fmt.Printf("Mesh Terrain preview submitted %d/%d triangles, %d clusters\n", stats.Triangles, stats.SourceTriangles, stats.Clusters)
			// Render each sculpt visualization and verify the mode reported
			// to the attached terrain capture target before returning to Stage.
			modes := []string{"Diffuse", "Grey", "Soft", "Normals", "Shaded"}
			var advance func()
			advance = func() {
				display.UI.ExecuteEvent(ui.EventTypeClick)
				var waitFrame func()
				waitFrame = func() {
					if ready, _ := w.AutomationPreviewStatus(); !ready && time.Now().Before(deadline) {
						host.RunAfterFrames(1, waitFrame)
						return
					}
					frame, err := w.TerrainCaptureFrame()
					if err != nil || frame.Mode != modes[0] {
						panic(fmt.Sprintf("terrain display %s, got %q: %v", modes[0], frame.Mode, err))
					}
					modes = modes[1:]
					if len(modes) > 0 {
						advance()
					} else {
						next()
					}
				}
				host.RunAfterFrames(3, waitFrame)
			}
			advance()
		})
	}
	host.RunAfterFrames(1, poll)
}

func checkTerrainStage(ed *editor.Editor, w *mesh_terrain_workspace.Workspace, root string) {
	manager := ed.StageView().Manager()
	s, err := w.TerrainSnapshot()
	if err != nil || len(s.Placements) == 0 {
		panic("missing foliage on reopened terrain")
	}
	expected := 2 + len(s.Placements)
	collision, ok := w.Doc.GetElementById("docCollision")
	if !ok {
		panic("missing terrain collision setting")
	}
	collision.UI.ToCheckbox().SetCheckedWithoutEvent(true)
	collision.UI.ExecuteEvent(ui.EventTypeChange)
	button, ok := w.Doc.GetElementById("publish")
	if !ok {
		panic("missing terrain publish button")
	}
	button.UI.ExecuteEvent(ui.EventTypeClick)
	if len(manager.List()) != expected {
		status, _ := w.Doc.GetElementById("status")
		panic("terrain publish failed: " + status.Attribute("title"))
	}
	ed.History().Undo()
	if len(manager.List()) != 0 {
		panic("terrain publication did not undo in one step")
	}
	ed.History().Redo()
	if len(manager.List()) != expected {
		panic("terrain publication redo failed")
	}
	if err := ed.SelectWorkspace("stage"); err != nil {
		panic(err)
	}
	manager.ClearSelection()
	if err := manager.SetStageId("Hills", ed.Cache()); err != nil {
		panic(err)
	}
	if err := manager.SaveStage(ed.Cache(), ed.ProjectFileSystem()); err != nil {
		panic(err)
	}
	d, err := authoring.Open(root, manager.StageId())
	if err != nil {
		panic(err)
	}
	defer d.Close()
	d.Bindings = ed.Project().EntityData()
	report, err := d.ValidateProject(context.Background())
	if s.Doc.TextureChannels != "" && (report.Materials != 1 || report.EditableMaterials != 1) {
		panic(fmt.Sprintf("missing editable terrain material: %+v %v", report, err))
	}
	if err != nil || !report.Valid || report.Entities != expected || report.Terrains != 1 || report.Components != 1 {
		panic(fmt.Sprintf("invalid published terrain: %+v %v", report, err))
	}
	fmt.Printf("Published terrain validated: %d entities, %d components, %d/%d editable materials\n", report.Entities, report.Components, report.EditableMaterials, report.Materials)
	cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(24, -32, 52)
	cam.SetLookAt(matrix.NewVec3(0, 1, 0))
	ed.StageView().SetGridVisible(false)
}

func checkTerrainStageCapture(ed *editor.Editor) {
	viewport := ed.StageView().ViewportRenderView(editor_stage_view.StageViewportPerspective)
	stats := viewport.GeometryStats()
	if stats.SourceTriangles < 8192 || stats.Triangles == 0 || stats.Clusters == 0 {
		panic(fmt.Sprintf("missing virtualized terrain in Stage: %+v", stats))
	}
	fmt.Printf("Terrain Stage submitted %d/%d triangles, %d clusters\n", stats.Triangles, stats.SourceTriangles, stats.Clusters)
	shot, err := captureScreenshotImage(ed.Host())
	if err != nil {
		panic(err)
	}
	if err := writeScreenshotImage(shot, "integration_test_mesh_terrain_stage.png"); err != nil {
		panic(err)
	}
}

// Exercise the workspace controls, including the actual document switch.
// A stale form value or a change that never reaches replay must fail.
func checkTerrainRoundTrip(ed *editor.Editor, w *mesh_terrain_workspace.Workspace) {
	control := func(id string) *ui.UI {
		el, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing Mesh Terrain control " + id)
		}
		return el.UI
	}
	var assetID string
	for _, want := range []matrix.Float{.5, 1} {
		field := control("layerOpacity")
		field.ToInput().SetTextWithoutEvent(fmt.Sprint(want))
		field.ExecuteEvent(ui.EventTypeSubmit)
		s, err := w.TerrainSnapshot()
		if err != nil || !s.Dirty || s.Layer(s.Active).Opacity != want {
			panic("terrain opacity input failed")
		}
		control("save").ExecuteEvent(ui.EventTypeClick)
		saved, err := w.TerrainSnapshot()
		if err != nil || saved.Dirty || saved.Path == "" {
			panic("Mesh Terrain Save failed")
		}
		control("new").ExecuteEvent(ui.EventTypeClick)
		if empty, err := w.TerrainSnapshot(); err != nil || len(empty.Mesh.Indices) != 0 {
			panic("Mesh Terrain New failed")
		}
		id := pickTerrainSource(ed, control("open"), saved.Path)
		if assetID != "" && id != assetID {
			panic("terrain save changed the Content asset ID")
		}
		assetID = id
		s, err = w.TerrainSnapshot()
		if err != nil || s.Path != saved.Path || s.Doc.ID != saved.Doc.ID || s.Dirty || len(s.Layers()) != 3 || s.Layer(s.Active).Opacity != want || control("layerOpacity").ToInput().Text() != fmt.Sprint(want) {
			panic("Mesh Terrain reopen lost layer opacity")
		}
		var peak matrix.Float
		for _, value := range s.Mesh.Weights["grass"] {
			peak = max(peak, value)
		}
		if matrix.Abs(peak-want) > .001 {
			panic(fmt.Sprintf("replayed grass weight %g, expected %g", peak, want))
		}
		fmt.Printf("Mesh Terrain reopened %s at opacity %g, grass peak %g\n", s.Path, want, peak)
	}
}

func pickTerrainSource(ed *editor.Editor, open *ui.UI, path string) string {
	asset, err := ed.Cache().Resolve(path)
	if err != nil || asset.Missing || asset.Config.Type != "Terrain" || asset.Id() == "" {
		panic(fmt.Sprintf("missing terrain asset %s: %v", path, err))
	}
	var picker *document.Document
	previous := markup.InspectDocument
	defer func() { markup.InspectDocument = previous }()
	markup.InspectDocument = func(asset string, doc *document.Document) {
		if filepath.Base(asset) == "content_selector_overlay.go.html" {
			picker = doc
		}
	}
	open.ExecuteEvent(ui.EventTypeClick)
	if picker == nil {
		panic("Open Terrain did not show the content picker")
	}
	for _, entry := range picker.GetElementsByClass("entry") {
		if entry.Attribute("data-id") == asset.Id() {
			if _, ok := picker.GetElementById("preview-" + asset.Id()); !ok {
				panic("terrain picker entry missing thumbnail: " + path)
			}
			entry.UI.ExecuteEvent(ui.EventTypeClick)
			return asset.Id()
		}
	}
	panic("missing terrain source in picker: " + path)
}
