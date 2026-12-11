//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/render_graph_workspace"
	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/platform/hid"
)

func init() { tests["workspace-menu-graph"] = testWorkspaceMenuGraph }

func testWorkspaceMenuGraph(host *engine.Host) {
	ed, err := newRenderGraphWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	// The editor initializes the global menu before either workspace.
	menuMan := new(ui.Manager)
	menuMan.Init(host)
	menu, err := markup.DocumentFromHTMLAsset(menuMan, "editor/ui/global/menu_bar.go.html", map[string]any{
		"WorkspaceTabs": []map[string]string{{"ID": "graph", "DisplayName": "Render Graph"}, {"ID": "ui", "DisplayName": "UI"}},
		"ActiveTabID":   "graph",
	}, stageHierarchyNoopFuncs())
	if err != nil {
		panic(err)
	}
	for _, pop := range menu.GetElementsByClass("popup") {
		pop.UI.Hide()
	}
	graph := new(render_graph_workspace.RenderGraphWorkspace)
	preview := new(ui_workspace.UIWorkspace)
	if err := preview.Initialize(ed); err != nil {
		panic(err)
	}
	if err := graph.Initialize(ed); err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	register := func(id editor_action.ActionID, handle editor_action.Handler) {
		if err := ed.actions.Register(editor_action.Definition{ID: id, Label: string(id)}, handle, nil); err != nil {
			panic(err)
		}
	}
	register(render_graph_workspace.ActionRenderGraphShowCreateNodeMenu, func(editor_action.Context, editor_action.Request) editor_action.Result {
		graph.ShowCreateNodeMenu()
		return editor_action.Success("")
	})
	register(render_graph_workspace.ActionRenderGraphCreateNode, func(_ editor_action.Context, req editor_action.Request) editor_action.Result {
		graph.CreateNodeFromAction(req.Params.(render_graph_workspace.CreateNodeActionArgs))
		return editor_action.Success("")
	})
	checkMenu := func(workspace string) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		for _, class := range []string{"menuEntry", "workspaceTab"} {
			el := menu.GetElementsByClass(class)[0]
			rect := elementBoundsRectangle(host, img.Bounds(), el.UI).Inset(2)
			if !stageTrayHasInk(img, rect) {
				panic(fmt.Sprintf("%s covered the menu text at %v", workspace, rect))
			}
		}
	}
	preview.Open()
	host.RunAfterFrames(10, func() {
		checkMenu("UI")
		preview.Close()
		graph.Open()
		host.Updater.AddUpdate(graph.Update)
	})
	win := host.Window
	bounds := image.Rect(0, 0, win.Width(), win.Height())
	move := func(p image.Point) {
		win.Mouse.SetPosition(float32(p.X), float32(p.Y), float32(win.Width()), float32(win.Height()))
	}
	var spawn image.Point
	host.RunAfterFrames(20, func() {
		checkMenu("Render Graph")
		canvas := renderGraphWorkspaceGraphRect(host, graph, bounds)
		spawn = image.Pt(canvas.Max.X-235, canvas.Min.Y+45)
		move(spawn)
		win.Mouse.SetDown(hid.MouseButtonRight)
	})
	host.RunAfterFrames(22, func() { win.Mouse.SetUp(hid.MouseButtonRight) })
	host.RunAfterFrames(28, func() {
		picker, _ := graph.Doc.GetElementById("createNodeMenu")
		if !picker.UI.IsActive() {
			panic("right-click did not open the node picker")
		}
		for _, item := range graph.Doc.GetElementsByClass("createNodeMenuItem") {
			if item.Attribute("data-node-id") == "value" {
				rect := elementBoundsRectangle(host, bounds, item.UI)
				move(rect.Min.Add(rect.Max).Div(2))
				win.Mouse.SetDown(hid.MouseButtonLeft)
				return
			}
		}
		panic("missing Value node in picker")
	})
	host.RunAfterFrames(30, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(40, func() {
		nodes := graph.GraphDocument().Nodes
		picker, _ := graph.Doc.GetElementById("createNodeMenu")
		if picker.UI.IsActive() || len(nodes) != 3 || nodes[2].Type != "value" {
			panic(fmt.Sprintf("picking Value left %d nodes, picker open %t", len(nodes), picker.UI.IsActive()))
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		header := image.Rectangle{Min: spawn, Max: spawn.Add(image.Pt(210, 24))}
		if countSaturatedPixels(img, header) < 250 {
			panic(fmt.Sprintf("created node header is missing at %v", header))
		}
		ed.cleanup()
		os.Exit(0)
	})
}
