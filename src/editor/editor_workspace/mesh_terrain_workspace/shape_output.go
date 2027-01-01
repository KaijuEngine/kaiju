package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"kaijuengine.com/localization"

	terrain "kaijuengine.com/editor/mesh_terrain"
)

func (w *Workspace) showShapeOutput() {
	w.show("shapeOutput", tool(w.op.Tool).Group == "Shapes" && w.stackBuild == nil &&
		w.proposal == nil && !w.previewReplace, "propertyRow")
}

// Build the entire standalone document before switching. The artist can
// assign a material and publish it independently of the source terrain.
func (w *Workspace) newShapeDocument() error {
	if err := w.checkInteraction(); err != nil {
		return err
	}
	selected := tool(w.op.Tool)
	if selected.Group != "Shapes" || w.stackBuild != nil || w.proposal != nil || w.previewReplace {
		return errors.New("choose a shape outside a replacement or build preview")
	}
	if w.session.Dirty {
		return errors.New("save the current terrain before creating a separate shape")
	}
	name := selected.Name
	files := w.ed.ProjectFileSystem()
	for i := 2; files.FileExists(w.newSourcePath(name)); i++ {
		name = fmt.Sprintf("%s %d", selected.Name, i)
	}
	next, err := terrain.New(name, terrain.Mesh{})
	if err != nil {
		return err
	}
	if err := next.ApplyBase(w.op.CloneSettings()); err != nil {
		return err
	}
	w.replace(next)
	w.status(w.messages().FormatLabel("editor.terrain.report.created", "Created {name}. Choose its material, then save and publish to Stage.", localization.Args{"name": name}))
	return nil
}
