//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/action_palette"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_overlay/table_of_contents_overlay"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets/table_of_contents"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["editor-pickers"] = testEditorPickers }

func testEditorPickers(host *engine.Host) {
	var doc *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, message string) {
		if !ok {
			panic("editor-pickers: " + message)
		}
	}
	el := func(id string) *document.Element {
		e, ok := doc.GetElementById(id)
		check(ok, "missing "+id)
		return e
	}
	visible := func(class string) []*document.Element {
		var entries []*document.Element
		for _, e := range doc.GetElementsByClass(class) {
			if e.UI.IsActive() {
				entries = append(entries, e)
			}
		}
		return entries
	}
	win := host.Window
	click := func(frame int, class string) {
		host.RunAfterFrames(frame, func() {
			items := visible(class)
			check(len(items) == 1, "expected one visible "+class)
			moveToPaintedCenter(host, items[0].UI)
		})
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	shot := func(name string) { takeScreenshotToFile(host, "integration_test_picker_"+name+".png") }

	// The mesh selector includes built-in primitives even with an empty project cache.
	var selected string
	ed := &workspaceTestEditor{host: host, cache: &content_database.Cache{}}
	_, err := content_selector.Show(ed, content_database.Mesh{}.TypeName(),
		func(id string) { selected = id }, func() { panic("unexpected selector cancellation") })
	must(err)
	host.RunAfterFrames(8, func() {
		check(len(visible("entry")) > 1 && !el("empty").UI.IsActive(), "no initial mesh choices")
		shot("meshes")
		el("search").UI.ToInput().SetText("no such mesh")
	})
	host.RunAfterFrames(14, func() {
		check(len(visible("entry")) == 0 && el("empty").UI.IsActive(), "mesh search did not clear results")
		el("search").UI.ToInput().SetText("SpHeRe")
	})
	click(20, "entry")

	toc := table_of_contents.New()
	toc.Add(table_of_contents.TableEntry{Name: "Oak tree", Id: "oak"})
	changed, closed := 0, 0
	host.RunAfterFrames(30, func() {
		check(selected == string(rendering.PrimitiveMeshSphere), "wrong filtered mesh selected: "+selected)
		_, err := table_of_contents_overlay.Show(host, table_of_contents_overlay.Config{
			TOC: toc,
			OnChanged: func(result table_of_contents.TableOfContents) {
				check(len(result.Entries) == 0, "removed key persisted")
				changed++
			},
			OnClose: func() { closed++ },
		})
		must(err)
	})
	click(37, "removeBtn")
	host.RunAfterFrames(46, func() {
		check(len(visible("removeBtn")) == 0 && el("empty").UI.IsActive(), "last removal did not reveal the empty state")
	})
	click(48, "modalClose")

	service := editor_action.NewService()
	var ran editor_action.ActionID
	for _, name := range []string{"Open content", "Create cube", "Create sphere"} {
		must(service.Register(editor_action.Definition{
			ID: editor_action.ActionID(name), Label: name, Category: "Stage", Visible: true,
		}, func(_ editor_action.Context, r editor_action.Request) editor_action.Result {
			ran = r.ID
			return editor_action.Success("")
		}, nil))
	}
	must(service.Register(editor_action.Definition{ID: "blocked", Label: "Blocked command", Visible: true},
		func(editor_action.Context, editor_action.Request) editor_action.Result { panic("blocked action ran") },
		func(editor_action.Context, editor_action.Request) editor_action.Result {
			return editor_action.Failure("Select an entity")
		}))
	host.RunAfterFrames(58, func() {
		check(changed == 1 && closed == 1, "table did not publish changes and close once")
		bindings := []editor_action.ActionBinding{{Action: "Create cube", Enabled: true, Chord: editor_action.KeyChord{Alt: true, Keys: []int{int(hid.KeyboardKeyB)}}}}
		_, err := action_palette.ShowWithBindings(host, service, bindings, func() { closed++ })
		must(err)
		markup.InspectDocument = previous
	})
	host.RunAfterFrames(62, func() { el("search").UI.ToInput().SetText("alt+b") })
	host.RunAfterFrames(65, func() {
		check(len(visible("actionEntry")) == 1, "palette shortcut label missing")
		el("search").UI.ToInput().SetText("blocked")
	})
	host.RunAfterFrames(68, func() {
		check(len(visible("unavailable")) == 1 && len(visible("selected")) == 0, "blocked command must be visible and unselected")
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
		el("search").UI.ToInput().SetText("missing")
	})
	host.RunAfterFrames(71, func() {
		check(el("empty").UI.IsActive() && len(visible("actionEntry")) == 0, "expected empty palette")
		el("search").UI.ToInput().SetText("stage create")
	})
	host.RunAfterFrames(77, func() {
		check(!el("empty").UI.IsActive() && len(visible("actionEntry")) == 2, "wrong filtered actions")
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyDown)
	})
	host.RunAfterFrames(83, func() {
		shot("actions")
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(89, func() {
		check(ran == "Create sphere" && closed == 2, "keyboard selection did not run the second action and close")
		fmt.Println("editor-pickers passed")
		os.Exit(0)
	})
}
