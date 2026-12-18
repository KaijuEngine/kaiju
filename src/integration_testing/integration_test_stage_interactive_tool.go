//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-interactive-tool"] = testStageInteractiveTool }

type stageTestTool struct {
	clicks, frames, stops int
}

func (*stageTestTool) ViewportToolLabel() string                            { return "Test brush" }
func (*stageTestTool) UpdateViewportTool(*editor_stage_view.StageView) bool { return true }
func (tool *stageTestTool) StopViewportTool()                               { tool.stops++ }
func (tool *stageTestTool) ViewportToolControls() editor_stage_view.ToolControls {
	add := func() { tool.clicks++ }
	return editor_stage_view.ToolControls{
		Toolbar:        []editor_stage_view.ToolAction{{Label: "Ink", Run: add, Shortcut: hid.KeyPress{Key: hid.KeyboardKeyE}}},
		Details:        []editor_stage_view.ToolAction{{Label: "Size", Run: add}},
		Shelf:          []editor_stage_view.ToolAction{{Label: "Brushes", Run: add}},
		Overlay:        func(*editor_stage_view.StageView) { tool.frames++ },
		SelectionBound: true,
	}
}

func testStageInteractiveTool(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	check := func(ok bool, message string) {
		if !ok {
			ed.cleanup()
			panic("stage-interactive-tool: " + message)
		}
	}
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, doc *document.Document) { docs[filepath.Base(path)] = doc }
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		ed.cleanup()
		panic(err)
	}
	markup.InspectDocument = nil
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	el := func(id string) *document.Element {
		for _, doc := range docs {
			if e, ok := doc.GetElementById(id); ok {
				return e
			}
		}
		check(false, "missing #"+id)
		return nil
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	var search *ui.Input
	for _, e := range docs["stage_workspace_content.go.html"].GetElementsByTagName("input") {
		if e.Attribute("onchange") == "inputFilter" {
			search = e.UI.ToInput()
		}
	}
	view := ed.StageView()
	tool := &stageTestTool{}
	shortcut := func() bool {
		k := hid.NewKeyboard()
		k.SetKeyDownUp(hid.KeyboardKeyE)
		return stage.ProcessToolShortcut(&k)
	}
	active := func(id string) bool { return el(id).UI.IsActive() }
	host.RunAfterFrames(5, func() {
		check(!active("toolToolbar") && !active("toolShelf") && !active("toolDetails"), "normal Stage has contextual controls")
		view.Manager().SelectEntity(view.Manager().AddEntity("Brush target", matrix.Vec3Zero()))
		if view.TransformToolState() != editor_stage_view.ToolStateMove {
			view.EnableTransformTool(editor_stage_view.ToolStateMove)
		}
		search.SetText("mesh")
		search.Focus()
	})
	host.RunAfterFrames(9, func() {
		check(stage.IsFocusedOnInput() && view.BeginInteractiveTool(tool), "could not enter tool")
		check(!shortcut(), "shortcut stole text input")
	})
	host.RunAfterFrames(13, func() {
		for _, id := range []string{"toolToolbar", "toolShelf", "toolDetails"} {
			row := el(id)
			check(len(row.Children) == 2 && row.Children[1].UI.IsActive(), "missing control "+id)
			row.Children[1].UI.ExecuteEvent(ui.EventTypeClick)
		}
		check(shortcut() && tool.clicks == 4 && tool.frames > 0, "click, shortcut or overlay was not routed")
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(17, func() {
		check(tool.stops == 1 && !active("toolToolbar") && !active("toolDetails") && !active("toolShelf"), "Escape left tool controls")
		check(search.IsFocused() && search.Text() == "mesh" && view.TransformToolState() == editor_stage_view.ToolStateMove,
			fmt.Sprintf("after Escape focus=%v search=%q transform=%v", search.IsFocused(), search.Text(), view.TransformToolState()))
		search.RemoveFocus()
		click("pinDetails")
		stage.ToggleContentPanel()
		check(view.BeginInteractiveTool(tool), "reactivation failed")
	})
	host.RunAfterFrames(21, func() {
		check(el("pinDetails").HasClass("active") && !active("toolDetails") && !active("toolShelf") && !active("contentPreviewArea"), "pinned or collapsed panel replaced")
		click("stageExpand")
	})
	host.RunAfterFrames(25, func() {
		check(!active("contentArea") && !active("detailsArea") && active("toolToolbar"), "maximized layout lost")
		view.Manager().DeselectEntity(view.Manager().LastSelected())
		check(tool.stops == 2, "bound tool survived selection change")
		click("stageExpand")
	})
	host.RunAfterFrames(29, func() {
		check(el("pinDetails").HasClass("active") && !active("contentPreviewArea") && active("detailsArea"), "panel preferences lost")
		check(view.BeginInteractiveTool(tool), "workspace switch fixture did not start")
	})
	host.RunAfterFrames(32, func() {
		stage.Close()
		stage.Open()
	})
	host.RunAfterFrames(36, func() {
		check(tool.stops == 3 && !active("toolToolbar") && !active("contentPreviewArea") && !shortcut(), "workspace switch leaked controls")
		ed.cleanup()
		fmt.Println("stage-interactive-tool passed")
		os.Exit(0)
	})
}
