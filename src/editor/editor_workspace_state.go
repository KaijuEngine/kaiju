/******************************************************************************/
/* editor_workspace_state.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/platform/profiler/tracing"
)

// WorkspaceState is the id of the currently active workspace. Empty string
// means "none active". The set of valid values is determined at runtime by
// what's in the workspace registry, not by a hard-coded enum.
type WorkspaceState = string

const WorkspaceStateNone WorkspaceState = ""

// setWorkspaceState switches the editor to the workspace identified by state.
// No-ops if state matches the current state, or if state is unknown to the
// active workspace set (e.g. workspace was disabled, or never registered).
// Adds an undo entry so the user can navigate back via Ctrl+Z.
func (ed *Editor) setWorkspaceState(state WorkspaceState) {
	defer tracing.NewRegion("Editor.setWorkspaceState").End()
	if ed.workspaceState == state {
		return
	}
	next, ok := ed.activeWorkspaces[state]
	if !ok {
		return
	}
	if ed.workspaceState != WorkspaceStateNone {
		ed.history.Add(&workspaceStateHistory{
			ed:   ed,
			from: ed.workspaceState,
			to:   state,
		})
	}
	// A temporary Content comparison may be drawing over Stage or Material Studio.
	if w, ok := ed.activeWorkspaces["content"].(interface{ EndTexturePreview() }); ok {
		w.EndTexturePreview()
	}
	if ed.currentWorkspace != nil {
		ed.currentWorkspace.Close()
		// Close may itself dismiss a dialog. Release any remaining modal
		// blur, leaving only the suspension for the hidden workspace.
		if ed.blurred > 0 {
			ed.currentWorkspace.Focus()
		}
	}
	if ed.host != nil && ed.host.Window != nil {
		ed.host.Window.Navigation.Cancel()
	}
	ed.workspaceState = state
	crashreport.Breadcrumb("Workspace " + state)
	ed.currentWorkspace = next
	ed.globalInterfaces.menuBar.SetActiveTab(state)
	ed.openCurrentWorkspace()
}

func (ed *Editor) openCurrentWorkspace() {
	// Open may initialize the UI or open its own dialog. Only transfer
	// a blur that was already in effect when the workspace opened.
	blurred := ed.blurred > 0
	ed.currentWorkspace.Open()
	if blurred && ed.blurred > 0 {
		ed.currentWorkspace.Blur()
	}
}
