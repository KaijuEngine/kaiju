//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func init() {
	tests["virtualized-geometry-settings"] = testVirtualizedGeometrySettings
}

// Drive both inspectors against a temporary project and read the actual
// converted mesh after each change. Nothing should modify the authoring mesh.
func testVirtualizedGeometrySettings(host *engine.Host) {
	ed, err := newRenderGraphWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(message string) {
		ed.cleanup()
		panic("virtualized-geometry-settings: " + message)
	}
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	ed.actions = editor_action.NewService()
	ed.project.Settings.Name = "Geometry Test"
	for _, path := range []string{"Content", "database/stock", "src"} {
		must(fs.MkdirAll(path, 0755))
	}
	ed.project.Settings.VirtualizedGeometry = vg.DefaultSettings()
	must(ed.project.Settings.Save(fs))
	verts, indices := fixture.Arch(128, 0)
	raw, err := (kaiju_mesh.KaijuMeshSet{Meshes: []kaiju_mesh.KaijuMesh{
		{Key: "arch", Name: "Arch", Verts: verts, Indexes: indices},
	}}).Serialize()
	must(err)
	must(fs.WriteFile("Content/Arch.glb", raw, 0644))
	must(ed.Cache().Build(fs))
	cc, err := ed.Cache().Resolve("Arch.glb")
	must(err)
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	check := func(mode string, cooked bool) {
		cc, err := ed.Cache().Resolve("Arch.glb")
		must(err)
		mesh, err := kaiju_mesh.ReadMesh(cc.Id(), host)
		must(err)
		if cc.Config.Mesh.VirtualizedGeometry != mode || (mesh.VirtualizedGeometry != nil) != cooked {
			fail(fmt.Sprintf("expected %q cooked=%t, got %q cooked=%t", mode, cooked, cc.Config.Mesh.VirtualizedGeometry, mesh.VirtualizedGeometry != nil))
		}
	}
	check("", true)
	// Keep the mesh live while settings change to exercise the refresh path.
	loaded, err := kaiju_mesh.ReadMesh(cc.Id(), host)
	must(err)
	host.MeshCache().MeshWithGeometry(cc.Id(), loaded.Verts, loaded.Indexes, loaded.VirtualizedGeometry)
	must(ed.contentPreview.Initialize(ed))
	settings := new(settings_workspace.SettingsWorkspace)
	must(settings.Initialize(ed))
	settings.Open()
	control := func(doc *document.Document, id string) *ui.UI {
		el, ok := doc.GetElementById(id)
		if !ok || !el.UI.IsActive() {
			fail("missing control " + id)
		}
		return el.UI
	}
	host.RunAfterFrames(8, func() {
		takeScreenshotToFile(host, "integration_test_virtualized_geometry_settings.png")
		control(settings.Doc, "VirtualizedGeometry.Enabled").ToCheckbox().SetChecked(false)
		control(settings.Doc, "VirtualizedGeometry.PixelError").ToInput().SetText("2")
	})
	folderEditor := &folderTestEditor{renderGraphWorkspaceTestEditor: ed}
	content := &folderEditor.content
	host.RunAfterFrames(12, func() {
		settings.Close()
		if s := host.MeshCache().GeometrySettings(); s.Enabled || s.PixelError != 2 {
			fail(fmt.Sprintf("settings did not reach the renderer: %+v", s))
		}
		check("", false)
		must(content.Initialize(folderEditor))
		content.Open()
	})
	host.RunAfterFrames(24, func() { ed.Events().OnFocusContent.Execute(cc.Id()) })
	pick := func(mode string) {
		control(content.Doc, "meshGeometryMode").ToSelect().PickOptionByLabel(mode)
	}
	host.RunAfterFrames(30, func() { pick("Enabled") })
	host.RunAfterFrames(36, func() {
		check("Enabled", true)
		takeScreenshotToFile(host, "integration_test_virtualized_geometry_asset.png")
		pick("Disabled")
	})
	host.RunAfterFrames(42, func() {
		check("Disabled", false)
		pick("Inherit")
	})
	host.RunAfterFrames(48, func() {
		check("", false)
	})
	// With the project off, an inherited asset follows the folder. Changing
	// that default must recook the product without writing an asset override.
	var modal *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "folder_settings.go.html" {
			modal = doc
		}
	}
	click := func(frame int, target func() *ui.UI) {
		var button *ui.UI
		host.RunAfterFrames(frame, func() {
			button = target()
			moveToPaintedCenter(host, button)
		})
		host.RunAfterFrames(frame+2, func() {
			moveToPaintedCenter(host, button)
			host.Window.Mouse.SetDown(hid.MouseButtonLeft)
		})
		host.RunAfterFrames(frame+4, func() {
			moveToPaintedCenter(host, button)
			host.Window.Mouse.SetUp(hid.MouseButtonLeft)
		})
	}
	open := func() *ui.UI {
		modal = nil // The previous document is destroyed on save.
		return control(content.Doc, "folderSettings")
	}
	option := func(index int) *document.Element {
		if modal == nil {
			fail("folder settings did not open")
		}
		row, ok := modal.GetElementById("geometryOptions")
		if !ok || len(row.Children) <= index {
			fail("folder settings missing geometry options")
		}
		return row.Children[index]
	}
	save := func() *ui.UI { return control(modal, "save") }
	click(50, open)
	click(59, func() *ui.UI { return option(1).UI })
	host.RunAfterFrames(66, func() {
		check("", false)
		takeScreenshotToFile(host, "integration_test_virtualized_geometry_folder.png")
	})
	click(68, save)
	host.RunAfterFrames(76, func() {
		check("", true)
		status, _ := content.Doc.GetElementById("meshGeometryStatus")
		if status.InnerLabel().Text() != "Enabled by folder settings" {
			fail("asset inspector did not reflect the folder setting")
		}
		pick("Disabled")
	})
	host.RunAfterFrames(82, func() {
		check("Disabled", false)
		pick("Inherit")
	})
	host.RunAfterFrames(88, func() { check("", true) })
	click(90, open)
	click(99, func() *ui.UI {
		if !option(1).HasClass("selected") {
			fail("folder setting did not persist")
		}
		return option(0).UI
	})
	click(108, save)
	host.RunAfterFrames(116, func() {
		check("", false)
		ed.cleanup()
		fmt.Println("virtualized-geometry-settings passed")
		os.Exit(0)
	})
}
