//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_workspace/content_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["folder-settings"] = testFolderSettings }

type folderTestEditor struct {
	*workspaceTestEditor
	content content_workspace.ContentWorkspace
}

func (e *folderTestEditor) BlurInterface()  { e.content.Blur() }
func (e *folderTestEditor) FocusInterface() { e.content.Focus() }

func testFolderSettings(host *engine.Host) {
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &folderTestEditor{workspaceTestEditor: base}
	fail := func(msg string) { ed.cleanup(); panic("folder-settings: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	const dir = "Content/Environment/Trees"
	must(fs.MkdirAll(dir, 0755))
	must(ed.Cache().SetFolder(dir))
	w := &ed.content
	must(w.Initialize(ed))
	w.Open()
	var modal *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "folder_settings.go.html" {
			modal = doc
		}
	}
	el := func(id string) *document.Element {
		doc := modal
		if id == "folderSettings" || id == "folderHint" || id == "crumbs" {
			doc = w.Doc
		}
		if doc == nil {
			fail("missing settings modal")
		}
		e, ok := doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	shot := func(name string) { takeScreenshotToFile(host, "integration_test_folder_"+name+".png") }
	win := host.Window
	click := func(frame int, target func() *document.Element) {
		host.RunAfterFrames(frame, func() { moveToPaintedCenter(host, target().UI) })
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	open := func() *document.Element { return el("folderSettings") }
	host.RunAfterFrames(8, func() { moveToPaintedCenter(host, open().UI) })
	host.RunAfterFrames(14, func() {
		shot("hint")
		hint := el("folderHint")
		if !hint.UI.IsActive() || hint.UI.Layout().ContentSize().X()+1 < hint.InnerLabel().Base().Layout().PixelSize().X() {
			fail("hover did not show the full tooltip")
		}
		moveToPaintedCenter(host, el("crumbs").UI)
	})
	host.RunAfterFrames(18, func() {
		if el("folderHint").UI.IsActive() {
			fail("tooltip stayed visible after leaving button")
		}
	})
	click(19, open)
	host.RunAfterFrames(27, func() {
		shot("open")
		if len(w.UnsavedChanges()) != 0 {
			fail("untouched folder settings should not block exit")
		}
		if !w.UiMan.IsUpdateDisabled() || el("folderHint").UI.IsActive() || !el("filterOptions").Children[0].HasClass("selected") {
			fail("expected isolated dialog with Inherit selected")
		}
		w.Doc.FocusElement(open())
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyTab)
	})
	host.RunAfterFrames(31, func() {
		if w.Doc.FocusedUI() != open().UI {
			fail("Tab moved focus behind the modal")
		}
	})
	click(29, func() *document.Element { return el("filterOptions").Children[2] })
	click(36, func() *document.Element { return el("tagInput") })
	host.RunAfterFrames(44, func() {
		if !el("tagInput").UI.ToInput().IsFocused() {
			fail("tag input did not focus")
		}
		el("tagInput").UI.ToInput().SetText("  oak  ")
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(49, func() {
		if len(el("tags").Children) != 2 {
			fail("Enter did not add a tag")
		}
		el("tagInput").UI.ToInput().SetText("forest")
	})
	click(51, func() *document.Element { return el("addTag") })
	host.RunAfterFrames(60, func() {
		shot("tags")
		resume := w.PrepareForClose()
		if len(w.UnsavedChanges()) != 1 || modal.IsActive() {
			fail("missing folder draft while checking for unsaved work")
		}
		resume()
		if len(el("tags").Children) != 3 || !el("filterOptions").Children[2].HasClass("selected") || fs.Exists(db.ManifestPath(dir)) {
			fail("expected unsaved draft with two tags and Nearest selected")
		}
		must(db.WriteConfig(dir+"/tree.png", db.ContentConfig{ID: "tree"}, fs))
	})
	host.RunAfterFrames(61, func() { el("alwaysPackage").UI.ToCheckbox().SetChecked(true) })
	click(62, func() *document.Element { return el("tags").Children[2].Children[1] })
	click(70, func() *document.Element { return el("save") })
	checkSaved := func() {
		if len(w.UnsavedChanges()) != 0 {
			fail("saved folder still listed")
		}
		m, err := db.ReadManifest(fs, dir)
		must(err)
		if w.UiMan.IsUpdateDisabled() || m.Files["tree.png"].ID != "tree" || !m.Defaults.AlwaysPackage || m.Defaults.Filter != "Nearest" || len(m.Defaults.Tags) != 1 || !m.Defaults.Tags.Contains("forest") {
			fail(fmt.Sprintf("unexpected settings or focus after closing: %+v", m))
		}
	}
	host.RunAfterFrames(79, checkSaved)
	click(81, open)
	host.RunAfterFrames(91, func() {
		if !el("alwaysPackage").UI.ToCheckbox().IsChecked() || !el("filterOptions").Children[2].HasClass("selected") || len(el("tags").Children) != 2 {
			fail("did not reload saved settings")
		}
	})
	click(93, func() *document.Element { return el("filterOptions").Children[1] })
	host.RunAfterFrames(102, func() { win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(108, checkSaved)
	click(110, open)
	click(119, func() *document.Element { return el("filterOptions").Children[0] })
	click(127, func() *document.Element { return el("cancel") })
	host.RunAfterFrames(135, checkSaved)
	click(137, open)
	click(145, func() *document.Element { return el("filterOptions").Children[0] })
	click(153, func() *document.Element { return el("tags").Children[1].Children[1] })
	click(161, func() *document.Element { return el("save") })
	host.RunAfterFrames(170, func() {
		m, err := db.ReadManifest(fs, dir)
		must(err)
		if m.Defaults.Filter != "" || len(m.Defaults.Tags) != 0 || m.Files["tree.png"].ID != "tree" {
			fail("resetting to Inherit and clearing tags")
		}
		ed.cleanup()
		fmt.Println("folder-settings passed")
		os.Exit(0)
	})
}
