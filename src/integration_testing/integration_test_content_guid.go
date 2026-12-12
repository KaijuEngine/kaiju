//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["content-change-guid"] = testContentGuid }

type guidTestEditor struct {
	*renderGraphWorkspaceTestEditor
	content content_workspace.ContentWorkspace
}

func (e *guidTestEditor) Cache() *content_database.Cache { return e.project.CacheDatabase() }
func (e *guidTestEditor) BlurInterface()                 { e.content.Blur() }
func (e *guidTestEditor) FocusInterface()                { e.content.Focus() }
func (e *guidTestEditor) Workspaces() []editor_workspace.Workspace {
	return []editor_workspace.Workspace{&e.content}
}

func testContentGuid(host *engine.Host) {
	base, err := newRenderGraphWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &guidTestEditor{renderGraphWorkspaceTestEditor: base}
	cleanup := func() {
		if ed.project.IsValid() {
			ed.project.FileSystem().Close()
		}
		ed.cleanup()
	}
	fail := func(msg string) { cleanup(); panic("content-change-guid: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	for _, path := range []string{"database/config/texture", "database/content/texture", "database/config/stage", "database/content/stage", "database/stock", "src"} {
		must(fs.MkdirAll(path, 0755))
	}
	must(ed.project.Settings.Save(fs))
	must(ed.project.Open(ed.projectDir))
	fixture, err := filepath.Abs("src/editor/editor_embedded_content/editor_content/editor/textures/icons/plus.png")
	must(err)
	imported, err := content_database.Import(fixture, fs, ed.Cache(), "")
	must(err)
	id := imported[0].Id
	const next = "changed.png"
	manager := ed.StageView().Manager()
	must(manager.SetStageId("test", ed.Cache()))
	entity := manager.AddEntity("test", matrix.Vec3Zero())
	entity.StageData.Description.Textures = []string{id}
	must(manager.SaveStage(ed.Cache(), fs))
	ed.History().SetSavePosition()
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	changes := 0
	ed.Events().OnContentGuidChanged.Add(func(c project.ContentGuidChange) {
		changes++
		db.SetProjectContentIndex(ed.Cache().List())
		editor_workspace.ApplyContentGuidChange(ed, c)
	})
	ed.Events().OnContentRemoved.Add(func([]string) { fail("rename published a deletion") })
	must(ed.contentPreview.Initialize(ed))
	w := &ed.content
	must(w.Initialize(ed))
	w.Open()
	var menu, prompt, alert *document.Document
	promptCount := 0
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch filepath.Base(path) {
		case "file_browser.go.html":
			fail("click reached Import")
		case "context_menu.go.html":
			menu = doc
		case "input_prompt.go.html":
			prompt = doc
			promptCount++
		case "confirm_prompt.go.html":
			alert = doc
		}
	}
	win := host.Window
	bounds := image.Rect(0, 0, win.Width(), win.Height())
	button := func(doc *document.Document, class string) {
		if doc == nil || len(doc.GetElementsByClass(class)) == 0 {
			fail("missing " + class)
		}
		moveToPaintedCenter(host, doc.GetElementsByClass(class)[0].UI)
	}
	var entry *document.Element
	host.RunAfterFrames(12, func() {
		var ok bool
		entry, ok = w.Doc.GetElementById(id)
		if !ok {
			fail("missing imported asset")
		}
		entry.UI.ExecuteEvent(ui.EventTypeClick)
	})
	for i, value := range []string{"", "../bad", "blocked", "unsaved", "changed"} {
		start := 18 + i*48
		var origin image.Point
		host.RunAfterFrames(start, func() {
			menu, prompt, alert = nil, nil, nil
			if value == "blocked" {
				must(fs.WriteFile("src/game.go", []byte(id), 0644))
			}
			if value == "unsaved" {
				must(fs.Remove("src/game.go"))
				manager.AddEntity("unsaved", matrix.Vec3Zero())
			}
			if value == "changed" {
				if !ed.History().HasPendingChanges() {
					fail("rejected rename lost unsaved history")
				}
				must(manager.SaveStage(ed.Cache(), fs))
				ed.History().SetSavePosition()
			}
			origin = moveToPaintedCenter(host, entry.Children[0].UI)
		})
		host.RunAfterFrames(start+2, func() { win.Mouse.SetDown(hid.MouseButtonRight) })
		host.RunAfterFrames(start+4, func() { win.Mouse.SetUp(hid.MouseButtonRight) })
		host.RunAfterFrames(start+10, func() {
			if menu == nil || !w.UiMan.IsUpdateDisabled() {
				fail("menu did not isolate workspace input")
			}
			window, _ := menu.GetElementById("window")
			r := elementBoundsRectangle(host, bounds, window.UI)
			if !origin.In(r.Inset(-3)) {
				fail(fmt.Sprintf("menu %v away from cursor %v", r, origin))
			}
			if i == 0 {
				// Deliberately cover Import, even when positioning is correct.
				menu.SetElementStylePropertyWithoutApply(window, "left", "0px")
				menu.SetElementStyleProperty(window, "top", "0px")
				menu.Clean()
			}
			for _, el := range menu.GetElementsByClass("contextOption") {
				if el.InnerLabel().Text() == "Change GUID" {
					moveToPaintedCenter(host, el.UI)
					return
				}
			}
			fail("missing GUID option")
		})
		host.RunAfterFrames(start+12, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(start+14, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		host.RunAfterFrames(start+21, func() {
			if prompt == nil || promptCount != i+1 || !w.UiMan.IsUpdateDisabled() {
				fail("expected exactly one modal GUID prompt")
			}
			input, _ := prompt.GetElementById("input")
			box := input.UI.ToInput()
			if box.Text() != strings.TrimSuffix(id, ".png") {
				fail("unexpected input: " + box.Text())
			}
			if value == "" {
				button(prompt, "cancel")
				return
			}
			box.SetText(value)
			button(prompt, "confirm")
		})
		host.RunAfterFrames(start+23, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(start+25, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
		host.RunAfterFrames(start+30, func() {
			if value == "../bad" || value == "blocked" || value == "unsaved" {
				button(alert, "cancel")
			} else if alert != nil {
				fail("unexpected error prompt")
			}
		})
		host.RunAfterFrames(start+32, func() {
			if alert != nil {
				win.Mouse.SetDown(hid.MouseButtonLeft)
			}
		})
		host.RunAfterFrames(start+34, func() {
			if alert != nil {
				win.Mouse.SetUp(hid.MouseButtonLeft)
			}
		})
		host.RunAfterFrames(start+40, func() {
			if w.UiMan.IsUpdateDisabled() {
				fail(fmt.Sprintf("workspace did not regain focus, step %d, blurred %v", i, w.IsBlurred))
			}
			if value != "changed" {
				if changes != 0 || entry.Attribute("data-content-id") != id {
					fail("cancel or rejection mutated the asset")
				}
				return
			}
			updated, ok := w.Doc.GetElementById(next)
			if !ok || updated != entry || entry.Attribute("data-content-id") != next || changes != 1 || !db.Exists(next) || db.Exists(id) {
				fail("inconsistent asset index or tile")
			}
			updated.UI.ExecuteEvent(ui.EventTypeClick)
			must(manager.SaveStage(ed.Cache(), fs))
			data, err := fs.ReadFile(project_file_system.StagePath(manager.StageId()).String())
			must(err)
			if bytes.Contains(data, []byte(id)) || !bytes.Contains(data, []byte(next)) {
				fail("saving reintroduced stale ID")
			}
			fmt.Println("content-change-guid passed")
			cleanup()
			os.Exit(0)
		})
	}
}
