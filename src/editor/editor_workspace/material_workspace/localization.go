package material_workspace

import "kaijuengine.com/localization"

func (w *Workspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}

// Only fixed studio choices are localized. Keep display captions out of
// material data, automation responses, option values and project names.
func (w *Workspace) optionLabel(value string) string {
	switch value {
	case "Camera GLSL", "Mesh GLSL":
		return w.fixedCaption(value)
	case "Materials":
		return w.messages().Label("editor.tab.material", "Materials")
	case "Effects":
		return w.messages().Label("editor.matControls.effects", "Effects")
	case "Nodes":
		return w.messages().Label("editor.matControls.nodes", "Nodes")
	case "Values":
		return w.messages().Label("editor.matControls.values", "Values")
	case "Functions":
		return w.messages().Label("editor.matControls.functions", "Functions")
	case "Parameters":
		return w.messages().Label("editor.matControls.parameters", "Parameters")
	case "Studio":
		return w.messages().Label("editor.matControls.studio", "Studio")
	case "Daylight":
		return w.messages().Label("editor.matControls.daylight", "Daylight")
	case "Night":
		return w.messages().Label("editor.matControls.night", "Night")
	case "Stage":
		return w.messages().Label("editor.stage", "Stage")
	case "Sphere":
		return w.messages().Label("editor.sphere", "Sphere")
	case "Cube":
		return w.messages().Label("editor.matControls.cube", "Cube")
	case "Plane":
		return w.messages().Label("editor.plane", "Plane")
	case "Capsule":
		return w.messages().Label("editor.capsule", "Capsule")
	case "Selected":
		return w.messages().Label("editor.matControls.selected", "Selected")
	case "Bottle":
		return w.messages().Label("editor.matControls.bottle", "Bottle")
	case "Project":
		return w.messages().Label("editor.project", "Project")
	}
	return value
}
func (w *Workspace) pairLabel(value string) string {
	switch value {
	case "Working copy":
		return w.messages().Label("editor.matControls.working", "Working copy")
	case "Refresh":
		return w.messages().Label("editor.refresh", "Refresh")
	case "Compare":
		return w.messages().Label("editor.material.compare", "Compare")
	case "Restore":
		return w.messages().Label("editor.matControls.restore", "Restore")
	case "Use branch":
		return w.messages().Label("editor.matControls.branch", "Use branch")
	case "Save copy":
		return w.messages().Label("editor.material.copy", "Save copy")
	case "Fork working":
		return w.messages().Label("editor.matControls.fork", "Fork working")
	case "Generate":
		return w.messages().Label("editor.matControls.generate", "Generate")
	case "Edit control":
		return w.messages().Label("editor.matControls.editControl", "Edit control")
	case "Reset":
		return w.messages().Label("editor.lighting.reset", "Reset")
	case "Move earlier":
		return w.messages().Label("editor.matControls.earlier", "Move earlier")
	case "Move later":
		return w.messages().Label("editor.matControls.later", "Move later")
	case "Use in graph":
		return w.messages().Label("editor.matControls.use", "Use in graph")
	case "Remove":
		return w.messages().Label("editor.lighting.remove", "Remove")
	case "Copy":
		return w.messages().Label("editor.matControls.copy", "Copy")
	case "Paste":
		return w.messages().Label("editor.matControls.paste", "Paste")
	case "Duplicate":
		return w.messages().Label("editor.duplicate", "Duplicate")
	case "Delete":
		return w.messages().Label("editor.material.delete", "Delete")
	case "Group":
		return w.messages().Label("editor.material.group", "Group")
	case "Ungroup":
		return w.messages().Label("editor.matControls.ungroup", "Ungroup")
	case "Previous":
		return w.messages().Label("editor.lighting.previous", "Previous")
	case "Next":
		return w.messages().Label("editor.lighting.next", "Next")
	case "Pause":
		return w.messages().Label("editor.matControls.pause", "Pause")
	case "Loop":
		return w.messages().Label("editor.material.controls.loop", "Loop")
	case "Key at playhead":
		return w.messages().Label("editor.matControls.key", "Key at playhead")
	case "+ Highlight":
		return w.messages().Label("editor.matControls.highlight", "+ Highlight")
	case "+ Rim":
		return w.messages().Label("editor.matControls.rim", "+ Rim")
	case "Insert stop":
		return w.messages().Label("editor.matControls.insert", "Insert stop")
	case "Apply brush":
		return w.messages().Label("editor.matControls.brush", "Apply brush")
	}
	return value
}
func (w *Workspace) previewLabel(value string) string {
	switch value {
	case "Live":
		return w.messages().Label("editor.matControls.live", "Live")
	case "Building preview":
		return w.messages().Label("editor.matControls.build", "Building preview")
	}
	return w.diagnostic(value)
}
