//go:build editor && windows && amd64

package integration_testing

import (
	"os"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering"
)

func init() {
	tests["settings-renderer"] = testSettingsRenderer
}

func testSettingsRenderer(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	ed.settings.EditorRenderer = rendering.BackendVulkan
	ed.project.Settings.Renderer = rendering.BackendVulkan
	active := host.Window.GpuInstance.PrimaryDevice().Backend()
	w := new(settings_workspace.SettingsWorkspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	get := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return e.UI
	}
	host.RunAfterFrames(6, func() { get("navEditor").ExecuteEvent(ui.EventTypeClick) })
	host.RunAfterFrames(12, func() {
		get("EditorRenderer").ToSelect().PickOptionByLabel("D3D12")
	})
	host.RunAfterFrames(18, func() {
		changes := w.UnsavedChanges()
		if len(changes) != 1 || changes[0].Name != "Editor preferences" ||
			ed.settings.EditorRenderer != rendering.BackendD3D12 || ed.project.Settings.Renderer != rendering.BackendVulkan {
			panic("editor renderer did not change independently")
		}
		if err := os.MkdirAll(".cache/settings", 0755); err != nil {
			panic(err)
		}
		takeScreenshotToFile(host, ".cache/settings/renderer.png")
		w.Close()
		w.RequestReload()
		w.Open()
		if get("EditorRenderer").ToSelect().Value() != rendering.BackendD3D12 || get("Renderer").ToSelect().Value() != rendering.BackendVulkan {
			panic("reopened renderer selectors disagree with preferences")
		}
		get("Renderer").ToSelect().PickOptionByLabel("D3D12")
	})
	host.RunAfterFrames(24, func() {
		if ed.project.Settings.Renderer != rendering.BackendD3D12 {
			panic("game renderer did not change")
		}
		get("navEditor").ExecuteEvent(ui.EventTypeClick)
		get("EditorRenderer").ToSelect().PickOptionByLabel("Vulkan")
	})
	host.RunAfterFrames(30, func() {
		if ed.settings.EditorRenderer != rendering.BackendVulkan || ed.project.Settings.Renderer != rendering.BackendD3D12 ||
			host.Window.GpuInstance.PrimaryDevice().Backend() != active {
			panic("renderer update affected another setting or the running editor")
		}
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
