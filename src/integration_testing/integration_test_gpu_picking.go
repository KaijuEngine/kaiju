//go:build editor

/******************************************************************************/
/* integration_test_gpu_picking.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"os"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

const gpuPickingRenderName = "integration-gpu-picking"

func init() {
	tests["gpu-picking-visible-pixels"] = IntegrationTestGPUPickingVisiblePixels
	tests["gpu-picking-sprites"] = testGPUPickingSprites
}

func IntegrationTestGPUPickingVisiblePixels(host *engine.Host) {
	history := &memento.History{}
	history.Initialize(128)
	manager := &editor_stage_manager.StageManager{}
	manager.Initialize(host, history, nil)

	material, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
	if err != nil {
		gpuPickingIntegrationFail("load picking material", err)
	}
	back := createPickingCube(host, manager, material, "back-occluded",
		matrix.NewVec3(0, 0, -0.45), matrix.NewVec3(1, 1, 1))
	front := createPickingCube(host, manager, material, "front-visible",
		matrix.NewVec3(0, 0, 0.2), matrix.NewVec3(1.3, 1.3, 1.3))
	side := createPickingCube(host, manager, material, "side-visible",
		matrix.NewVec3(1.8, 0, 0), matrix.NewVec3(0.85, 0.85, 0.85))

	host.PrimaryCamera().SetPositionAndLookAt(
		matrix.NewVec3(0, 0, 5),
		matrix.NewVec3(0, 0, 0),
	)
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name:   gpuPickingRenderName,
		Width:  max(1, host.Window.Width()),
		Height: max(1, host.Window.Height()),
		Depth:  true,
	})
	if err != nil {
		gpuPickingIntegrationFail("create picking render target", err)
	}
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{
		Name:      gpuPickingRenderName,
		Target:    target,
		Camera:    host.PrimaryCamera(),
		LayerMask: rendering.RenderLayerEditorPicking,
		Clear:     true,
		Sort:      -90,
	})
	if err != nil {
		gpuPickingIntegrationFail("create picking render view", err)
	}

	host.RunAfterFrames(12, func() {
		visibleIDs, centerID, err := readVisiblePickingIDs(host, material)
		if err != nil {
			gpuPickingIntegrationFail("read picking attachment", err)
		}
		if centerID != front.PickID {
			gpuPickingIntegrationFail("center click picked wrong entity",
				fmt.Errorf("center pick ID = %d, want front ID %d", centerID, front.PickID))
		}
		centerEntities := manager.EntitiesByPickIDs([]uint32{centerID})
		manager.SelectEntities(centerEntities, editor_stage_manager.SelectionModeReplace)
		assertSelectionOrder(manager, []*editor_stage_manager.StageEntity{front}, "center click")

		visibleEntities := manager.EntitiesByPickIDs(visibleIDs)
		manager.SelectEntities(visibleEntities, editor_stage_manager.SelectionModeReplace)
		assertSelectionOrder(manager, []*editor_stage_manager.StageEntity{front, side}, "box select")
		if manager.IsSelected(back) {
			gpuPickingIntegrationFail("occluded entity selected", nil)
		}
		os.Exit(0)
	})
}

func testGPUPickingSprites(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		gpuPickingIntegrationFail("create sprite test editor", err)
	}
	view := ed.StageView()
	view.OpenStage()
	view.Camera().SetMode(editor_controls.EditorCameraMode2d, host)
	win := host.Window
	host.Updater.AddUpdate(func(dt float64) {
		// Keep native cursor motion from turning the click into a box select.
		w, h := float32(win.Width()), float32(win.Height())
		win.Mouse.SetPosition(w/2, h/2, w, h)
		view.Update(dt, ed.Project())
	})
	manager := view.Manager()
	wh := weak.Make(host)
	g := codegen.GeneratedTypeFromValue(sprite.BindingKey(), sprite.SpriteEntityData{})
	back := manager.AddEntity("background", matrix.Vec3{0, 0, -1})
	front := manager.AddEntity("foreground", matrix.Vec3{0.75, 0, 0})
	for _, e := range []*editor_stage_manager.StageEntity{back, front} {
		entry := manager.AttachEntityData(e, g)
		if err := entry.LoadSaved(g, 1, map[string]any{
			"TextureId": assets.TextureSquare, "Width": 2.0, "Height": 2.0,
		}, false); err != nil {
			gpuPickingIntegrationFail("load sprite binding", err)
		}
		if e == front {
			// No opaque pixels in the foreground can supply an outline.
			entry.SetFieldByName("Color", matrix.Color{1, 1, 1, .4})
		}
		data_binding_renderer.Attached(entry, wh, manager, e)
	}
	entry := front.DataBindings()[0]
	// Click through StageView so the test exercises the on-demand picking pass.
	frame := 8
	then := func(f func()) {
		host.RunAfterFrames(frame, f)
		frame += 4
	}
	checkOutline := func(name string, visible bool) int {
		img, err := captureScreenshotImage(host)
		if err != nil {
			gpuPickingIntegrationFail(name, err)
		}
		pixels := countOutlinePixels(img, img.Bounds())
		if visible && pixels < 100 || !visible && pixels != 0 {
			gpuPickingIntegrationFail(name, fmt.Errorf("got %d outline pixels, want visible=%t", pixels, visible))
		}
		return pixels
	}
	click := func(name string, want *editor_stage_manager.StageEntity) {
		then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		then(func() {
			assertSelectionOrder(manager, []*editor_stage_manager.StageEntity{want}, name)
			checkOutline(name, true)
			manager.ClearSelection()
		})
		then(func() { checkOutline(name+" deselected", false) })
	}
	then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	then(func() { assertSelectionOrder(manager, []*editor_stage_manager.StageEntity{front}, "first sprite") })
	then(func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	then(func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	then(func() { assertSelectionOrder(manager, []*editor_stage_manager.StageEntity{back}, "covered sprite") })
	click("wrap sprite", front)
	then(front.Deactivate)
	click("deactivate", back)
	then(front.Activate)
	click("reactivate", front)
	then(func() {
		entry.SetFieldByName("Width", float32(1))
		data_binding_renderer.Updated(entry, wh, front)
	})
	click("resize", back)
	then(func() {
		front.Transform.SetPosition(matrix.Vec3Zero())
		data_binding_renderer.ReloadSprites(host, manager, assets.TextureSquare)
	})
	click("move and reload", front)
	then(func() { manager.SelectEntity(front) })
	then(func() { data_binding_renderer.ReloadSprites(host, manager, assets.TextureSquare) })
	then(func() { checkOutline("reload while selected", true) })
	// An opaque sprite over the selected background must not add an inner
	// outline around itself. Compare the same selection with it hidden.
	then(func() {
		entry.SetFieldByName("Height", float32(1))
		entry.SetFieldByName("Color", matrix.ColorWhite())
		data_binding_renderer.Updated(entry, wh, front)
		manager.ClearSelection()
		manager.SelectEntity(back)
	})
	var covered int
	then(func() {
		covered = checkOutline("covered background", true)
		front.Deactivate()
	})
	then(func() {
		if uncovered := checkOutline("uncovered background", true); uncovered != covered {
			gpuPickingIntegrationFail("foreground changed background outline", fmt.Errorf("%d vs %d pixels", covered, uncovered))
		}
		front.Activate()
		manager.ClearSelection()
		manager.SelectEntity(front)
	})
	then(func() { data_binding_renderer.Detatched(entry, wh, manager, front) })
	then(func() { checkOutline("detach while selected", false) })
	click("detach", back)
	then(func() {
		ed.cleanup()
		os.Exit(0)
	})
}

func createPickingCube(host *engine.Host, manager *editor_stage_manager.StageManager,
	material *rendering.Material, name string, position, scale matrix.Vec3) *editor_stage_manager.StageEntity {
	e := manager.AddEntity(name, position)
	e.Transform.SetScale(scale)
	mesh := rendering.NewMeshCube(host.MeshCache())
	e.StageData.Mesh = mesh
	pickID := manager.AssignPickID(e)
	sd := shader_data_registry.Create("editor_pick")
	sd.(*shader_data_registry.ShaderDataEditorPicking).PickID = pickID
	e.StageData.PickingShaderData = sd
	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   material,
		Mesh:       mesh,
		ShaderData: sd,
		Transform:  &e.Transform,
		ViewCuller: &host.Cameras.Primary,
		Layer:      rendering.RenderLayerEditorPicking,
	})
	return e
}

func readVisiblePickingIDs(host *engine.Host, material *rendering.Material) ([]uint32, uint32, error) {
	tex := material.RenderPass().Texture(0)
	if tex == nil || !tex.IsValid() {
		return nil, 0, fmt.Errorf("picking texture is not ready")
	}
	w := tex.Width
	h := tex.Height
	var allData []byte
	var centerData []byte
	var err error
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		allData, err = device.TextureReadRegion(tex, matrix.Vec4i{0, 0, int32(w), int32(h)})
		if err != nil {
			return
		}
		centerData, err = device.TextureReadRegion(tex, matrix.Vec4i{int32(w / 2), int32(h / 2), 1, 1})
	})
	if err != nil {
		return nil, 0, err
	}
	centerID := uint32(0)
	if len(centerData) >= 4 {
		centerID = binary.LittleEndian.Uint32(centerData[:4])
	}
	return decodeIntegrationPickIDs(allData), centerID, nil
}

func decodeIntegrationPickIDs(data []byte) []uint32 {
	ids := make([]uint32, 0)
	for i := 0; i+4 <= len(data); i += 4 {
		id := binary.LittleEndian.Uint32(data[i : i+4])
		if id == 0 || containsIntegrationPickID(ids, id) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func containsIntegrationPickID(ids []uint32, id uint32) bool {
	for i := range ids {
		if ids[i] == id {
			return true
		}
	}
	return false
}

func assertSelectionOrder(manager *editor_stage_manager.StageManager,
	want []*editor_stage_manager.StageEntity, label string) {
	got := manager.Selection()
	if len(got) != len(want) {
		gpuPickingIntegrationFail(label+" selection count",
			fmt.Errorf("got %d, want %d", len(got), len(want)))
	}
	for i := range want {
		if got[i] != want[i] {
			gpuPickingIntegrationFail(label+" selection order",
				fmt.Errorf("entity %d = %s, want %s", i, got[i].Name(), want[i].Name()))
		}
	}
}

func gpuPickingIntegrationFail(message string, err error) {
	if err != nil {
		slog.Error("GPU picking integration test failed", "message", message, "error", err)
	} else {
		slog.Error("GPU picking integration test failed", "message", message)
	}
	os.Exit(1)
}
