//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["workspace-modal"] = testWorkspaceModal }

func testWorkspaceModal(host *engine.Host) {
	root := automationEditorFixture()
	ed, cleanup, err := editor.IntegrationCloseEditor(host, root)
	if err != nil {
		panic(err)
	}
	var prompt *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(path string, doc *document.Document) {
		if strings.HasSuffix(path, "/confirm_prompt.go.html") {
			prompt = doc
		}
	}
	stage := ed.StageWorkspace()
	m, _ := ed.Workspace("material")
	material := m.(*material_workspace.Workspace)
	c, _ := ed.Workspace("content")
	content := c.(*content_workspace.ContentWorkspace)
	selectTab := func(id string) {
		if err := ed.SelectWorkspace(id); err != nil {
			panic(err)
		}
	}
	run := func(id editor_action.ActionID) {
		if r := ed.Actions().Run(editor_action.Request{ID: id}); !r.OK {
			panic(r.Error)
		}
	}
	var failures []string
	check := func(ok bool, message string) {
		if !ok {
			failures = append(failures, message)
		}
	}
	host.RunAfterFrames(4, func() {
		run(editor.ActionStageAudioMonitor)
	})
	host.RunAfterFrames(7, func() {
		check(stage.IsBlurred && stage.UiMan.IsUpdateDisabled(), "monitor did not block Stage")
		selectTab("material")
	})
	host.RunAfterFrames(10, func() {
		check(material.IsBlurred && material.UiMan.IsUpdateDisabled(), "monitor did not block Materials")
		run(editor.ActionStageCloseAudioMonitor)
	})
	host.RunAfterFrames(13, func() {
		check(!material.IsBlurred && !material.UiMan.IsUpdateDisabled(), "Materials stayed blocked")
		selectTab("stage")
	})
	host.RunAfterFrames(18, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_workspace_modal.png"); err != nil {
			panic(err)
		}
		// The empty Stage normally shows sky. A stale viewport is solid white.
		center := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
		check(min(center.R, center.G, center.B) < 250, "white Stage viewport after monitor")
		check(!stage.IsBlurred && !stage.UiMan.IsUpdateDisabled(), "Stage stayed blocked after monitor")
		selectTab("content")
	})
	host.RunAfterFrames(21, func() {
		// The tab switches are pending history. Cancel before loading the asset.
		ed.Events().OnRequestOpenStage.Execute("unused")
	})
	host.RunAfterFrames(24, func() {
		if prompt == nil || !prompt.IsActive() {
			panic("opening a stage from Content did not prompt for pending changes")
		}
		check(stage.IsBlurred && stage.UiMan.IsUpdateDisabled(), "confirmation did not block Stage")
		cancel, _ := prompt.GetElementById("cancel")
		cancel.UI.ExecuteEvent(ui.EventTypeClick)
		selectTab("content")
	})
	host.RunAfterFrames(27, func() {
		check(!content.IsBlurred && !content.UiMan.IsUpdateDisabled(), "Content stayed blocked after confirmation")
		ed.BlurInterface()
		ed.BlurInterface()
		selectTab("stage")
		ed.FocusInterface()
	})
	host.RunAfterFrames(30, func() {
		check(stage.IsBlurred && stage.UiMan.IsUpdateDisabled(), "inner dismissal unblocked Stage")
		ed.FocusInterface()
		ed.BlurInterface()
		ed.FocusInterface()
	})
	host.RunAfterFrames(32, func() {
		check(!stage.IsBlurred && !stage.UiMan.IsUpdateDisabled(), "same-frame dismissal blocked Stage")
		selectTab("content")
		selectTab("stage")
	})
	host.RunAfterFrames(34, func() {
		check(!stage.IsBlurred && !stage.UiMan.IsUpdateDisabled(), "same-frame reopening blocked Stage")
		check(content.UiMan.IsUpdateDisabled(), "hidden Content is updating")
		markup.InspectDocument = previous
		cleanup()
		if err := os.RemoveAll(root); err != nil {
			panic(err)
		}
		if len(failures) > 0 {
			panic(strings.Join(failures, ", "))
		}
		fmt.Println("workspace-modal passed")
		os.Exit(0)
	})
}
