package editor

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/localization"
)

// Reapply presentation only. Command IDs, handlers and shortcut bindings stay in the registry.
func (ed *Editor) translateOtherActions() {
	m := ed.host.Messages
	r := ed.actions.Registry()
	r.SetPresentation("motion.saveAsset", m.Text("editor.action.motion.saveAsset.label"), m.Text("editor.action.motion.saveAsset.description"))
	r.SetPresentation("stage.animateSelection", m.Text("editor.action.stage.animateSelection.label"), m.Text("editor.action.stage.animateSelection.description"))
	r.SetPresentation("animation.saveClip", m.Text("editor.action.animation.saveClip.label"), m.Text("editor.action.animation.saveClip.description"))
	r.SetPresentation(ActionMaterialSave, m.Text("editor.action.MaterialSave.label"), m.Text("editor.action.MaterialSave.description"))
	r.SetPresentation(ActionVFXSave, m.Text("editor.action.VFXSave.label"), m.Text("editor.action.VFXSave.description"))
	r.SetPresentation(ActionEditorValidate, m.Text("editor.action.EditorValidate.label"), m.Text("editor.action.EditorValidate.description"))
	r.SetPresentation(ActionEditorPlaytestResults, m.Text("editor.action.EditorPlaytestResults.label"), m.Text("editor.action.EditorPlaytestResults.description"))
	r.SetPresentation(ActionEditorOpenBuild, m.Text("editor.action.EditorOpenBuild.label"), m.Text("editor.action.EditorOpenBuild.description"))
	r.SetPresentation(ActionEditorBuildWeb, m.Text("editor.action.EditorBuildWeb.label"), m.Text("editor.action.EditorBuildWeb.description"))
	r.SetPresentation(ActionEditorRunPlaytest, m.Text("editor.action.EditorRunPlaytest.label"), m.Text("editor.action.EditorRunPlaytest.description"))
	r.SetPresentation(ActionEditorBuild, m.Text("editor.action.EditorBuild.label"), m.Text("editor.action.EditorBuild.description"))
	r.SetPresentation(ActionEditorBuildAndOpen, m.Text("editor.action.EditorBuildAndOpen.label"), m.Text("editor.action.EditorBuildAndOpen.description"))
	r.SetPresentation(ActionEditorBuildDebug, m.Text("editor.action.EditorBuild.label"), m.Text("editor.action.EditorBuildDebug.description"))
	r.SetPresentation(ActionEditorBuildRelease, m.Text("editor.action.EditorBuildRelease.label"), m.Text("editor.action.EditorBuildRelease.description"))
	r.SetPresentation(ActionEditorBuildAndRun, m.Text("editor.action.EditorBuildAndRun.label"), m.Text("editor.action.EditorBuildAndRun.description"))
	r.SetPresentation(ActionEditorRunCurrentStage, m.Text("editor.action.EditorRunCurrentStage.label"), m.Text("editor.action.EditorRunCurrentStage.description"))
	r.SetPresentation(ActionEditorBuildAndRunDebug, m.Text("editor.action.EditorBuildAndRun.label"), m.Text("editor.action.EditorBuildAndRunDebug.description"))
	r.SetPresentation(ActionEditorBuildAndRunRelease, m.Text("editor.action.EditorBuildAndRunRelease.label"), m.Text("editor.action.EditorBuildAndRunRelease.description"))
	r.SetPresentation(ActionEditorOpenWorkspace, m.Text("editor.action.EditorOpenWorkspace.label"), m.Text("editor.action.EditorOpenWorkspace.description"))
	r.SetPresentation(ActionMeshTerrainSave, m.Text("editor.action.MeshTerrainSave.label"), m.Text("editor.action.MeshTerrainSave.description"))
	r.SetPresentation(ActionMeshTerrainSaveAs, m.Text("editor.action.MeshTerrainSaveAs.label"), m.Text("editor.action.MeshTerrainSaveAs.description"))
	r.SetPresentation(ActionMeshTerrainCompile, m.Text("editor.action.MeshTerrainCompile.label"), m.Text("editor.action.MeshTerrainCompile.description"))
	r.SetPresentation(ActionMeshTerrainPublish, m.Text("editor.action.MeshTerrainPublish.label"), m.Text("editor.action.MeshTerrainPublish.description"))
	r.SetPresentation(ActionLuaRunScript, m.Text("editor.action.LuaRunScript.label"), m.Text("editor.action.LuaRunScript.description"))
	r.SetPresentation(ActionEditorRebuildPlugins, m.Text("editor.action.EditorRebuildPlugins.label"), m.Text("editor.action.EditorRebuildPlugins.description"))
	r.SetPresentation(ActionStageRunPreview, m.Text("editor.action.StageRunPreview.label"), m.Text("editor.action.StageRunPreview.description"))
	r.SetPresentation(ActionStageLivePreview, m.Text("editor.action.StageLivePreview.label"), m.Text("editor.action.StageLivePreview.description"))
	r.SetPresentation(ActionStageStopPreview, m.Text("editor.action.StageStopPreview.label"), m.Text("editor.action.StageStopPreview.description"))
	r.SetPresentation(ActionStagePreviewStatus, m.Text("editor.action.StagePreviewStatus.label"), m.Text("editor.action.StagePreviewStatus.description"))
	r.SetPresentation(ActionStagePreviewGuides, m.Text("editor.action.StagePreviewGuides.label"), m.Text("editor.action.StagePreviewGuides.description"))
	r.SetPresentation(ActionStagePlayNavigation, m.Text("editor.action.StagePlayNavigation.label"), m.Text("editor.action.StagePlayNavigation.description"))
	r.SetPresentation(ActionStageCopyCamera, m.Text("editor.action.StageCopyCamera.label"), m.Text("editor.action.StageCopyCamera.description"))
	for _, w := range ed.registeredWorkspaces() {
		id := strings.TrimSpace(w.ID())
		if id == "" {
			continue
		}
		name := strings.TrimSpace(w.DisplayName())
		if name == "" {
			name = id
		}
		label, description := workspaceActionPresentation(m, id, name)
		r.SetPresentation(openWorkspaceActionID(id), label, description)
	}
}

// Extension panels can register workspace actions after the launcher has closed.
func workspaceActionPresentation(m *localization.Messages, id, name string) (string, string) {
	if m.Locale() == "" {
		return fmt.Sprintf("Open %s Workspace", name), fmt.Sprintf("Switches to the %s workspace.", name)
	}
	args := localization.Args{"workspace": common_workspace.WorkspaceLabel(m, id, name)}
	return m.Format("editor.action.Workspace.label", args), m.Format("editor.action.Workspace.description", args)
}
