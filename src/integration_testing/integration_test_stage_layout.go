//go:build editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/global_interface/menu_bar"
	"kaijuengine.com/editor/global_interface/status_bar"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["stage-layout"] = testStageLayout }

// Exercise the same independently loaded documents, selection events and
// native render targets as the editor, using only a temporary project.
func testStageLayout(host *engine.Host) {
	runStageLayout(host, "")
}

func runStageLayout(host *engine.Host, design string) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(format string, args ...any) { ed.cleanup(); panic(fmt.Sprintf(format, args...)) }
	must := func(err error) {
		if err != nil {
			fail("%v", err)
		}
	}
	ed.settings.ShowGrid = true
	ed.settings.Gizmo = editor_settings.DefaultGizmoSettings()
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content/Environment", 0755))
	must(ed.Cache().SetFolder("Content/Environment"))
	var ids []string
	for _, name := range []string{"cube", "cone", "ico_sphere", "torus", "cylinder", "sphere", "plane"} {
		path, err := filepath.Abs("src/editor/editor_embedded_content/editor_content/editor/meshes/" + name + ".glb")
		must(err)
		files, err := content_database.Import(path, fs, ed.Cache(), "")
		must(err)
		ids = append(ids, files[0].Id)
		cc, err := ed.Cache().Read(files[0].Id)
		must(err)
		cc.Config.AddTag("Primitives")
		must(content_database.WriteConfig(cc.Path, cc.Config, fs))
		ed.Cache().IndexCachedContent(cc)
	}
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	menu := new(menuTestHandler)
	must(menu.bar.Initialize(host, menu))
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, d *document.Document) { docs[filepath.Base(path)] = d }
	menu.bar.RebuildWorkspaceTabs([]menu_bar.WorkspaceTab{
		{ID: "stage", DisplayName: "Stage"},
		{ID: "content", DisplayName: "Content"},
		{ID: "vfx", DisplayName: "VFX"},
		{ID: "settings", DisplayName: "Settings"},
	}, "content")
	menu.bar.SetActiveTab("stage")
	status := new(status_bar.StatusBar)
	logs := new(editor_logging.Logging)
	must(status.Initialize(host, logs, ed))
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = nil
	w.Open()
	host.Updater.AddUpdate(w.Update)
	ed.Events().OnContentAdded.Execute(ids)
	el := func(id string) *document.Element {
		for _, doc := range docs {
			if e, ok := doc.GetElementById(id); ok {
				return e
			}
		}
		fail("missing #%s", id)
		return nil
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	shot := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		if design != "" {
			name = design + "_" + name
		}
		must(writeScreenshotImage(img, "integration_test_stage_"+name+".png"))
		return img
	}
	bounds := func(e *document.Element) image.Rectangle {
		return elementBoundsRectangle(host, image.Rect(0, 0, host.Window.Width(), host.Window.Height()), e.UI)
	}
	rect := func(id string) image.Rectangle { return bounds(el(id)) }
	near := func(a, b int) bool { return a >= b-2 && a <= b+2 }
	check := func(quad bool) {
		tree, toolbar, details, shelf := rect("hierarchyArea"), rect("stageToolbar"), rect("detailsArea"), rect("contentArea")
		size := ed.StageView().ViewportSize()
		n := 1
		if quad {
			n = 2
		}
		if !near(tree.Max.X, toolbar.Min.X) || !near(toolbar.Max.X, details.Min.X) || !near(details.Min.X, shelf.Max.X) || !near(tree.Max.Y, shelf.Min.Y) || !near(shelf.Max.Y, details.Max.Y) || !near(n*int(size.X()), toolbar.Dx()) || !near(n*int(size.Y()), shelf.Min.Y-toolbar.Max.Y) {
			fail("hierarchy %v toolbar %v viewport %v quad %v details %v shelf %v", tree, toolbar, size, quad, details, shelf)
		}
	}
	m := ed.StageView().Manager()
	var cubeID string
	host.RunAfterFrames(6, func() {
		host.Window.Mouse.SetPosition(2, 2, float32(host.Window.Width()), float32(host.Window.Height()))
		root := m.AddEntity("Environment", matrix.Vec3Zero())
		for _, name := range []string{"Stone steps", "Lantern", "Pines"} {
			child := m.AddEntity(name, matrix.Vec3Zero())
			m.SetEntityParent(child, root)
			if name == "Pines" {
				m.SetEntityLocked(child, true)
			}
		}
		m.AddEntity("Main camera", matrix.Vec3Zero())
		cube, ok := w.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
		if !ok {
			fail("create primitive")
		}
		cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
		cam.SetYawPitchZoom(35, -22, 3.5)
		cam.SetLookAt(matrix.NewVec3(0, 0.5, 0))
		cubeID = cube.StageData.Description.Id
		cube.Transform.SetPosition(matrix.NewVec3(0, 0.5, 0))
		properties := entity_data_binding.ToDataBinding("Surface", &struct {
			Friction float32
			IsSensor bool
			Extent   matrix.Vec3
			UVScale  matrix.Vec2
			Weights  matrix.Vec4
			Mode     int
		}{0.6, true, matrix.Vec3One(), matrix.Vec2{1, 1}, matrix.Vec4{1, 0, 0, 0}, 1})
		properties.Fields[5].Schema.Enum = map[string]json.RawMessage{
			"ModeStatic": json.RawMessage("0"), "ModeDynamic": json.RawMessage("1"), "ModeKinematic": json.RawMessage("2"),
		}
		cube.AddDataBinding(&properties)
		m.ClearSelection()
		m.SelectEntity(cube)
		ed.StageView().EnableTransformTool(editor_stage_view.ToolStateMove)
	})
	// The move gizmo's white center sits over the middle of the component list.
	centerBright := func(img *image.RGBA) bool {
		left, top, width, height := ed.StageView().ViewportRect()
		p := img.RGBAAt(int(left+width/2)*img.Bounds().Dx()/host.Window.Width(),
			int(top+height/2)*img.Bounds().Dy()/host.Window.Height())
		return min(p.R, p.G, p.B) > 160
	}
	host.RunAfterFrames(11, func() {
		img, err := captureScreenshotImage(host)
		must(err)
		if !centerBright(img) {
			fail("missing move gizmo before opening Add Component")
		}
		details := docs["stage_workspace_details.go.html"]
		details.GetElementsByClass("addEntityDataButton")[0].UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(15, func() {
		img := shot("add_component")
		if !el("entityDataSelectorOverlay").UI.IsActive() || centerBright(img) {
			fail("Add Component did not cover the move gizmo")
		}
		search := el("entityDataSearch").UI.ToInput()
		if !search.IsFocused() {
			fail("Add Component did not focus search")
		}
		search.SetText("camera")
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(19, func() {
		img, err := captureScreenshotImage(host)
		must(err)
		if el("entityDataSelectorOverlay").UI.IsActive() || w.IsFocusedOnInput() || !centerBright(img) {
			fail("Escape did not dismiss Add Component and reveal the gizmo")
		}
		ed.StageView().EnableTransformTool(editor_stage_view.ToolStateNone)
	})
	host.RunAfterFrames(20, func() {
		rows := el("boundEntityDataList").Children[1].Children[1]
		var mode *ui.Select
		for _, field := range rows.Children {
			if field.HasClass("entityDataField") && field.Children[0].InnerLabel().Text() == "Mode" {
				mode = field.Children[7].Children[0].UI.ToSelect()
			}
		}
		if mode == nil || mode.Value() != "1" {
			fail("missing enum or incorrect initial value")
		}
		mode.Base().ExecuteEvent(ui.EventTypeClick)
		host.RunAfterFrames(5, func() {
			shot("properties")
			accent, ok := mode.Base().ToPanel().AccentColor()
			if !mode.IsOpen() || !ok || accent != editor_theme.Hot || mode.OptionsPanel().Color() != editor_theme.Panel {
				fail("unexpected enum popup: open=%v accent=%v panel=%v", mode.IsOpen(), accent, mode.OptionsPanel().Color())
			}
			mode.Base().ExecuteEvent(ui.EventTypeClick)
		})
	})
	host.RunAfterFrames(30, func() {
		shot("layout")
		if float32(host.Window.Width())/host.UIScale() > 1100 && !near(rect("runStage").Max.X, host.Window.Width()-int(12*host.UIScale())) {
			fail("run button not aligned to menu edge %v", rect("runStage"))
		}
		check(false)
		if el("detailsName").UI.ToInput().Text() != "Cube" {
			fail("selection not reflected in details")
		}
		row := el("shaderInstanceDataList").Children[1].Children[1].Children[0]
		if row.UIPanel.Color().A() != 0 {
			fail("cloned border-only row has nontransparent fill %v", row.UIPanel.Color())
		}
		if len(el("contentPreviewArea").Children) != len(ids)+1 {
			fail("shelf assets missing")
		}
		click("pinDetails")
		m.ClearSelection()
		m.SelectEntity(m.List()[0])
		el("detailsPosX").UI.ToInput().SetText("1.25")
		binding := el("boundEntityDataList").Children[1]
		rows := binding.Children[1]
		for _, field := range rows.Children {
			if !field.HasClass("entityDataField") {
				continue
			}
			switch field.Children[0].InnerLabel().Text() {
			case "Friction":
				field.Children[1].Children[0].UI.ToInput().SetText("0.75")
			case "Extent":
				// Cloned component rows and the static transform row must
				// present the same input grid without extra binding children.
				for _, vector := range field.Children {
					if !vector.HasClass("edVector") || !vector.UI.IsActive() {
						continue
					}
					if len(vector.Children) != 3 {
						fail("Extent has %d components", len(vector.Children))
					}
					var previous image.Rectangle
					for i, axis := range vector.Children {
						r := elementBoundsRectangle(host, image.Rect(0, 0, host.Window.Width(), host.Window.Height()), axis.UI)
						if r.Empty() || !near(r.Dy(), rect("detailsPosX").Dy()) || i > 0 && (!near(r.Min.X, previous.Max.X) || !near(r.Dx(), previous.Dx())) {
							fail("misaligned Extent component %d: %v after %v", i, r, previous)
						}
						previous = r
					}
					vector.Children[1].UI.ToInput().SetText("2.5")
				}
			}
		}
		binding.Children[0].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
		if rows.UI.IsActive() {
			fail("property group did not collapse")
		}
		binding.Children[0].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
		click("listView")
		click("stageSplit")
	})
	host.RunAfterFrames(33, func() {
		logs.OnNewLog(editor_logging.Message{Time: "12:00:00", Category: "info", Message: "Opened stage"})
		click("log")
	})
	host.RunAfterFrames(39, func() {
		img := shot("log")
		popup, bar := rect("logPopup"), rect("bar")
		if !el("logPopup").UI.IsActive() || !near(popup.Min.X, bar.Min.X) || !near(popup.Max.Y, bar.Min.Y) {
			fail("editor log %v should open above the left edge of the status bar %v", popup, bar)
		}
		// The empty log background must cover the Content header without a seam.
		header := bounds(el("contentArea").Children[0])
		overlap := header.Intersect(rect("logList"))
		x, y := overlap.Min.X+overlap.Dx()/2, overlap.Min.Y+overlap.Dy()/2
		if overlap.Empty() || img.RGBAAt(x, y) != img.RGBAAt(x, y-header.Dy()) {
			fail("Content header %v showing through editor log %v", header, popup)
		}
		click("closeLog")
	})
	host.RunAfterFrames(43, func() {
		shot("split")
		check(true)
		cube, _ := m.EntityById(cubeID)
		if cube.DataBindings()[0].FieldNumber(0) != 0.75 {
			fail("pinned data binding was not edited")
		}
		if extent := cube.DataBindings()[0].FieldValueByName("Extent"); extent != matrix.NewVec3(1, 2.5, 1) {
			fail("pinned vector edit changed the wrong component: %v", extent)
		}
		if cube.Transform.Position().X() != 1.25 || m.LastSelected().Transform.Position().X() != 0 {
			fail("pinned edit went to the wrong entity")
		}
		click("pinDetails")
		click("stageSplit")
		moveToPaintedCenter(host, el("filterToggle").UI)
	})
	host.RunAfterFrames(46, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(48, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(53, func() {
		shot("filters")
		if !el("filterArea").UI.IsActive() {
			fail("missing filter popover")
		}
		search := el("filterSearch").UI.ToInput()
		if !search.IsFocused() || !rect("filterSearch").In(rect("filterArea")) || rect("filterSearch").Min.Y < rect("tagFilterList").Max.Y {
			fail("filter search missing focus or misplaced at %v", rect("filterSearch"))
		}
		search.SetText("RiMi")
	})
	host.RunAfterFrames(56, func() {
		if el("typeFilterList").UI.IsActive() || !el("tagFilterList").Children[1].UI.IsActive() || el("tagTemplate").UI.IsActive() {
			fail("filter search did not isolate the Primitives tag")
		}
		el("filterSearch").UI.ToInput().SetText("zz-no-match")
	})
	host.RunAfterFrames(58, func() {
		if el("filterHeading").InnerLabel().Text() != "No matching filters" {
			fail("missing empty filter search message")
		}
		el("filterSearch").UI.ToInput().SetText("eXtU")
	})
	host.RunAfterFrames(61, func() {
		filters := docs["stage_workspace_content.go.html"].GetElementsByClass("filterBtn")
		var texture *document.Element
		for _, filter := range filters {
			isTexture := filter.Attribute("data-type") == "Texture"
			if filter.UI.IsActive() != isTexture {
				fail("unexpected filter match for %q", filter.InnerLabel().Text())
			}
			if isTexture {
				texture = filter
			}
		}
		if texture == nil || el("filterToggle").HasClass("active") || el("shelfEmpty").UI.IsActive() {
			fail("searching filters changed the shelf or lost the Texture filter")
		}
		row := bounds(texture)
		if row.Empty() || !row.In(rect("typeFilterList").Inset(-1)) {
			fail("matching Texture row %v outside filter list %v", row, rect("typeFilterList"))
		}
		texture.UI.ExecuteEvent(ui.EventTypeClick)
		if !el("shelfEmpty").UI.IsActive() || !el("filterToggle").HasClass("active") {
			fail("texture filter did not exclude mesh entries")
		}
		click("filterToggle")
		click("filterToggle")
		if el("filterSearch").UI.ToInput().Text() != "" || !el("tagFilterList").UI.IsActive() || !texture.HasClass("selected") {
			fail("reopening filters should reset only the search")
		}
		texture.UI.ExecuteEvent(ui.EventTypeClick)
		if el("shelfEmpty").UI.IsActive() || el("filterToggle").HasClass("active") {
			fail("clearing type filter did not restore the shelf")
		}
		texture.UI.ExecuteEvent(ui.EventTypeClick)
		tag := el("tagFilterList").Children[1]
		host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
		tag.UI.ExecuteEvent(ui.EventTypeClick)
		host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftAlt)
		if !tag.HasClass("inverted") {
			fail("tag exclusion missing")
		}
		el("shelfSearch").UI.ToInput().SetTextWithoutEvent("no results")
		el("shelfSearch").UI.ExecuteEvent(ui.EventTypeChange)
		click("clearShelfFilters")
		if texture.HasClass("selected") || tag.HasClass("inverted") || el("shelfSearch").UI.ToInput().Text() != "" || el("shelfEmpty").UI.IsActive() || el("clearShelfFilters").UI.IsActive() {
			fail("Clear filters did not reset the query and both filter modes")
		}
		w.ToggleContentPanel()
	})
	host.RunAfterFrames(63, func() {
		check(false)
		w.ToggleDetailsPanel()
		w.ToggleHierarchyPanel()
	})
	host.RunAfterFrames(73, func() {
		if !near(rect("contentArea").Dx(), host.Window.Width()) || !near(rect("stageToolbar").Dx(), host.Window.Width()) {
			fail("hidden panels still reserve space")
		}
		w.ToggleHierarchyPanel()
		w.ToggleDetailsPanel()
		w.ToggleContentPanel()
		click("gridView")
		click("stageExpand")
	})
	host.RunAfterFrames(80, func() {
		if el("contentArea").UI.IsActive() || !near(rect("stageToolbar").Dx(), host.Window.Width()) {
			fail("maximized viewport did not hide the shelf and sidebars")
		}
		click("stageExpand")
		cube, _ := m.EntityById(cubeID)
		m.ClearSelection()
		m.SelectEntity(cube)
		if design != "" {
			composeStagePreview(ed.StageView(), w, cube, el("detailsName"))
		}
		host.Window.SetSize(1060, 710)
	})
	var finish func()
	size, name := image.Pt(1060, 710), "resized"
	deadline := time.Now().Add(15 * time.Second)
	finish = func() {
		if img := shot(name); img.Bounds().Size() != size {
			if time.Now().After(deadline) {
				fail("resize timed out at %v", img.Bounds())
			}
			host.RunAfterFrames(5, finish)
			return
		}
		check(false)
		if design != "" {
			fmt.Printf("%s %s viewport %v\n", design, name, ed.StageView().ViewportSize())
		}
		if name == "resized" {
			size, name = image.Pt(1440, 900), "wide"
			host.Window.SetSize(size.X, size.Y)
			host.RunAfterFrames(20, finish)
			return
		}
		if design == "" && name == "wide" {
			m.SelectEntity(m.List()[0])
			name = "mixed"
			host.RunAfterFrames(5, finish)
			return
		}
		if name == "mixed" {
			x := el("detailsPosX").UI.ToInput()
			if x.Text() != "" || x.Placeholder().Text() != "—" || el("detailsMultiSelect").InnerLabel().Text() != "2 entities selected" {
				fail("mixed selection missing")
			}
			x.Focus()
			x.SetTextWithoutEvent("1e")
			x.Base().ExecuteEvent(ui.EventTypeChange)
			if !el("detailsPosX").HasClass("invalidNumber") {
				fail("invalid number not highlighted")
			}
			x.Base().ExecuteEvent(ui.EventTypeSubmit)
			cube, _ := m.EntityById(cubeID)
			if cube.Transform.Position().X() != 1.25 || m.List()[0].Transform.Position().X() != 0 || x.Text() != "" {
				fail("invalid transform changed mixed selection")
			}
			x.SetTextWithoutEvent("-3.5")
			x.Base().ExecuteEvent(ui.EventTypeSubmit)
			if cube.Transform.Position().X() != -3.5 || m.List()[0].Transform.Position().X() != -3.5 {
				fail("multi-edit failed")
			}
			ed.History().Undo()
			if cube.Transform.Position().X() != 1.25 || m.List()[0].Transform.Position().X() != 0 {
				fail("multi-edit undo failed")
			}
		}
		runtime.KeepAlive(menu)
		runtime.KeepAlive(status)
		ed.cleanup()
		os.Exit(0)
	}
	host.RunAfterFrames(95, finish)
}
