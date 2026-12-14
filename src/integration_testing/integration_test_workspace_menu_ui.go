//go:build editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
)

func init() { tests["workspace-menu-ui"] = testWorkspaceMenuUI }

func testWorkspaceMenuUI(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	// The editor initializes the global menu before the workspace.
	menuMan := new(ui.Manager)
	menuMan.Init(host)
	menu, err := markup.DocumentFromHTMLAsset(menuMan, "editor/ui/global/menu_bar.go.html", map[string]any{
		"WorkspaceTabs": []map[string]string{{"ID": "ui", "DisplayName": "UI"}},
		"ActiveTabID":   "ui",
	}, stageHierarchyNoopFuncs())
	if err != nil {
		panic(err)
	}
	for _, pop := range menu.GetElementsByClass("popup") {
		pop.UI.Hide()
	}
	preview := new(ui_workspace.UIWorkspace)
	if err := preview.Initialize(ed); err != nil {
		panic(err)
	}
	preview.Open()
	host.RunAfterFrames(10, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		for _, class := range []string{"menuEntry", "workspaceTab"} {
			el := menu.GetElementsByClass(class)[0]
			rect := elementBoundsRectangle(host, img.Bounds(), el.UI).Inset(2)
			if !stageTrayHasInk(img, rect) {
				panic(fmt.Sprintf("UI workspace covered the menu text at %v", rect))
			}
		}
		preview.Close()
		ed.cleanup()
		os.Exit(0)
	})
}
