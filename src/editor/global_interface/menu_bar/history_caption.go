package menu_bar

import "kaijuengine.com/localization"

// History keeps its canonical operation names for callers outside the UI.
func historyCaption(m *localization.Messages, redo bool, operation string) string {
	action := m.Label("editor.undo", "Undo")
	if redo {
		action = m.Label("editor.redo", "Redo")
	}
	switch operation {
	case "":
		return action
	case "Add Component":
		operation = m.Label("editor.history.addComponent", operation)
	case "Add Constraint":
		operation = m.Label("editor.history.addConstraint", operation)
	case "Assign Material":
		operation = m.Label("editor.history.assignMaterial", operation)
	case "Assign Mesh":
		operation = m.Label("editor.history.assignMesh", operation)
	case "Create Entity":
		operation = m.Label("editor.history.createEntity", operation)
	case "Delete Entity":
		operation = m.Label("editor.history.deleteEntity", operation)
	case "Duplicate":
		operation = m.Label("editor.duplicate", operation)
	case "Edit Entity":
		operation = m.Label("editor.history.editEntity", operation)
	case "Edit Property":
		operation = m.Label("editor.history.editProperty", operation)
	case "Move Entity":
		operation = m.Label("editor.history.moveEntity", operation)
	case "Paste":
		operation = m.Label("editor.matControls.paste", operation)
	case "Place Template":
		operation = m.Label("editor.history.placeTemplate", operation)
	case "Remove Component":
		operation = m.Label("editor.history.removeComponent", operation)
	case "Rename":
		operation = m.Label("editor.stage.rename", operation)
	case "Reparent Entity":
		operation = m.Label("editor.history.reparentEntity", operation)
	case "Reset Transform":
		operation = m.Label("editor.history.resetTransform", operation)
	case "Rotate Entity":
		operation = m.Label("editor.history.rotateEntity", operation)
	case "Scale Entity":
		operation = m.Label("editor.history.scaleEntity", operation)
	case "Selection":
		operation = m.Label("editor.selection", operation)
	case "Switch Workspace":
		operation = m.Label("editor.history.switchWorkspace", operation)
	case "Toggle Lock":
		operation = m.Label("editor.history.toggleLock", operation)
	case "Toggle Visibility":
		operation = m.Label("editor.history.toggleVisibility", operation)
	case "Transform":
		operation = m.Label("editor.transform", operation)
	}
	return action + " " + operation
}
