package common_workspace

import "kaijuengine.com/localization"

// WorkspaceLabel translates built-in workspace names only at the point of
// display. Plugins, saved workspace layouts and actions keep their original IDs.
func WorkspaceLabel(m *localization.Messages, id, fallback string) string {
	switch id {
	case "stage":
		return m.Label("editor.stage", fallback)
	case "settings":
		return m.Label("editor.settings", fallback)
	case "content":
		return m.Label("editor.content", fallback)
	case "animation":
		return m.Label("editor.tab.animation", fallback)
	case "motion":
		return m.Label("editor.tab.motion", fallback)
	case "scripting":
		return m.Label("editor.tab.scripting", fallback)
	case "material":
		return m.Label("editor.tab.material", fallback)
	case "lighting":
		return m.Label("editor.tab.lighting", fallback)
	case "mesh-terrain":
		return m.Label("editor.tab.mesh-terrain", fallback)
	case "ui":
		return m.Label("editor.tab.ui", fallback)
	case "vfx":
		return m.Label("editor.tab.vfx", fallback)
	}
	return fallback
}
