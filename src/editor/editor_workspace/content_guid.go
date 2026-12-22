package editor_workspace

import (
	"errors"
	"slices"
	"strings"

	"kaijuengine.com/editor/project"
)

// Workspaces with serialized drafts may veto a change before disk edits.
func CheckContentGuidChange(ed WorkspaceEditorInterface, c project.ContentGuidChange) error {
	for _, w := range ed.Workspaces() {
		if guard, ok := w.(interface {
			CheckContentGuidChange(project.ContentGuidChange) error
		}); ok {
			if err := guard.CheckContentGuidChange(c); err != nil {
				return err
			}
		}
	}
	history := ed.History()
	if history.IsInTransaction() {
		return errors.New("finish the current edit before changing the ID")
	}
	if history.HasPendingChanges() && stageAffected(ed, c) {
		return errors.New("save the open stage before changing this ID")
	}
	return nil
}

func stageAffected(ed WorkspaceEditorInterface, c project.ContentGuidChange) bool {
	manager := ed.StageView().Manager()
	affected := slices.Contains(c.Affected, manager.StageId())
	manager.VisitContentIDs(func(id string) string {
		if matchesGuid(id, c.From) {
			affected = true
		}
		return id
	})
	return affected
}

func matchesGuid(id, from string) bool { return id == from || strings.HasPrefix(id, from+"#mesh=") }

// ApplyContentGuidChange runs on the editor thread after the asset index has
// been updated. Optional listeners are limited to currently enabled workspaces.
func ApplyContentGuidChange(ed WorkspaceEditorInterface, c project.ContentGuidChange) {
	host := ed.Host()
	cc, err := ed.Cache().Read(c.To)
	if err != nil {
		return
	}
	switch cc.Config.Type {
	case "Mesh":
		host.MeshCache().RenameMesh(c.From, c.To)
	case "Texture", "SVG":
		host.TextureCache().RenameTexture(c.From, c.To)
	case "Material":
		host.MaterialCache().RenameMaterial(c.From, c.To)
	case "Sound", "Music":
		host.Audio().RenameClip(c.From, c.To)
	}
	if stageAffected(ed, c) {
		ed.StageView().Manager().VisitContentIDs(func(id string) string {
			if matchesGuid(id, c.From) {
				return c.To + id[len(c.From):]
			}
			return id
		})
		// Saved mementos can contain old asset keys. Do not allow undo to
		// reintroduce them into a subsequently saved stage.
		ed.History().Clear()
		ed.History().SetSavePosition()
		ed.StageView().Manager().MarkContentSaved()
	}
	for _, w := range ed.Workspaces() {
		if listener, ok := w.(interface {
			ContentGuidChanged(project.ContentGuidChange)
		}); ok {
			listener.ContentGuidChanged(c)
		}
	}
	ed.ContentPreviewer().RefreshGuid(c.From, c.To, c.Affected)
}
