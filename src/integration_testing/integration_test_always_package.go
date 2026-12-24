//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["always-package"] = testAlwaysPackage }

type packageTestEditor struct {
	*workspaceTestEditor
	content content_workspace.ContentWorkspace
	prefs   settings_workspace.SettingsWorkspace
}

func (ed *packageTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	return &ed.content, id == "content"
}
func (ed *packageTestEditor) SelectWorkspace(id string) error {
	if id != "content" {
		return fmt.Errorf("unexpected workspace %s", id)
	}
	ed.prefs.Close()
	ed.content.Open()
	return nil
}
func (ed *packageTestEditor) BlurInterface() {
	if ed.prefs.Doc.IsActive() {
		ed.prefs.Blur()
	} else {
		ed.content.Blur()
	}
}
func (ed *packageTestEditor) FocusInterface() {
	if ed.prefs.Doc.IsActive() {
		ed.prefs.Focus()
	} else {
		ed.content.Focus()
	}
}

func testAlwaysPackage(host *engine.Host) {
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &packageTestEditor{workspaceTestEditor: base}
	ed.actions = editor_action.NewService()
	ed.project.Settings.PixelsPerUnit = host.PixelsPerUnit()
	fail := func(msg string) { ed.cleanup(); panic("always-package: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content/Icons", 0755))
	must(fs.MkdirAll("database/stock", 0755))
	must(fs.WriteFile("database/stock/Face.bin", []byte("stock"), 0644))
	must(ed.Cache().SetFolder("Content/Icons"))
	must(db.WriteManifest(fs, "Content", db.Manifest{ID: "root", Defaults: db.FolderDefaults{AlwaysPackage: true}}))
	var id string
	for _, name := range []string{"Texture", "Mesh"} {
		path, err := filepath.Abs("src/editor/editor_embedded_content/editor_content/editor/textures/icons/" + name + ".png")
		must(err)
		files, err := db.Import(path, fs, ed.Cache(), "")
		must(err)
		id = files[0].Id
	}
	assets := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	assets.Pfs = fs
	assets.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	c, w := &ed.content, &ed.prefs
	must(w.Initialize(ed))
	w.Close()
	must(c.Initialize(ed))
	c.Open()
	var review, menu, folder *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch filepath.Base(path) {
		case "always_package.go.html":
			review = doc
		case "context_menu.go.html":
			menu = doc
		case "folder_settings.go.html":
			folder = doc
		}
	}
	get := func(doc *document.Document, id string) *document.Element {
		if doc == nil {
			fail("missing document for " + id)
		}
		e, ok := doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			fail("hidden or missing " + id)
		}
		return e
	}
	action := func(prefix string) {
		if menu == nil {
			fail("missing menu")
		}
		for _, e := range menu.GetElementsByClass("contextOption") {
			if strings.HasPrefix(e.InnerLabel().Text(), prefix) {
				e.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		fail("missing action " + prefix)
	}
	row := func() *document.Element {
		for _, e := range review.GetElementsByClass("packageRow") {
			if e.Attribute("data-id") == id {
				return e
			}
		}
		fail("missing review row")
		return nil
	}
	host.RunAfterFrames(14, func() {
		tile := get(c.Doc, id)
		if !strings.Contains(tile.Attribute("data-packaging"), "Folder") {
			fail("missing inherited rule")
		}
		entries := get(c.Doc, "contentList").Children
		entries[1].UI.ExecuteEvent(ui.EventTypeClick)
		host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
		entries[2].UI.ExecuteEvent(ui.EventTypeClick)
		host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
		tile.UI.ExecuteEvent(ui.EventTypeRightClick)
		action("Always package")
	})
	host.RunAfterFrames(19, func() {
		for _, e := range get(c.Doc, "contentList").Children[1:] {
			if !strings.Contains(e.Attribute("data-packaging"), "Individual") {
				fail("missing multi-select rule")
			}
		}
		takeScreenshotToFile(host, "integration_test_packages_content.png")
		c.Close()
		w.Open()
		get(w.Doc, "KeepAssets").UI.ToInput().SetText("Icons/Mesh.png, Face.bin, bad*")
	})
	host.RunAfterFrames(25, func() {
		w.Update(.3)
	})
	host.RunAfterFrames(27, func() {
		if !strings.Contains(get(w.Doc, "showPackaging").InnerLabel().Text(), "(3)") {
			fail("incorrect live count")
		}
		takeScreenshotToFile(host, "integration_test_packages_settings.png")
		get(w.Doc, "showPackaging").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(30, func() {
		get(review, "packageWarnings")
		if len(row().Children) != 4 || !w.UiMan.IsUpdateDisabled() {
			fail("overlapping badges or modal focus")
		}
		takeScreenshotToFile(host, "integration_test_packages_review.png")
		resume := w.PrepareForClose()
		if review.IsActive() || resume == nil {
			fail("review stayed active during exit confirmation")
		}
		resume()
		moveToPaintedCenter(host, row().UI)
	})
	host.RunAfterFrames(33, func() {
		takeScreenshotToFile(host, "integration_test_packages_hint.png")
		get(review, "packageSource").UI.ToSelect().PickOptionByLabel("Stock")
	})
	host.RunAfterFrames(35, func() {
		if row().UI.IsActive() {
			fail("source filter")
		}
		get(review, "packageSource").UI.ToSelect().PickOptionByLabel("All sources")
		get(review, "packageSearch").UI.ToInput().SetText("texture")
	})
	host.RunAfterFrames(40, func() {
		if row().UI.IsActive() {
			fail("text filter")
		}
		get(review, "packageSearch").UI.ToInput().SetText("")
	})
	host.RunAfterFrames(45, func() {
		row().UI.ExecuteEvent(ui.EventTypeRightClick)
		action("Remove individual")
	})
	host.RunAfterFrames(50, func() {
		if !row().UI.IsActive() || len(row().Children) != 3 {
			fail("expected remaining folder and expression badges")
		}
		row().UI.ExecuteEvent(ui.EventTypeRightClick)
		action("Show in content")
	})
	host.RunAfterFrames(55, func() {
		if !get(c.Doc, id).HasClass("selected") {
			fail("asset was not revealed")
		}
		c.Close()
		w.Open()
		get(w.Doc, "showPackaging").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(60, func() {
		row().UI.ExecuteEvent(ui.EventTypeRightClick)
		action("Edit folder")
	})
	host.RunAfterFrames(67, func() {
		if ed.Cache().Destination() != "Content" || !get(folder, "alwaysPackage").UI.ToCheckbox().IsChecked() {
			fail("wrong ancestor folder")
		}
		get(folder, "cancel").UI.ExecuteEvent(ui.EventTypeClick)
		c.Close()
		w.Open()
		get(w.Doc, "showPackaging").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(71, func() {
		row().UI.ExecuteEvent(ui.EventTypeDoubleClick)
	})
	host.RunAfterFrames(75, func() {
		if !get(c.Doc, id).HasClass("selected") {
			fail("double click did not reveal asset")
		}
		ed.cleanup()
		fmt.Println("always-package passed")
		os.Exit(0)
	})
}
