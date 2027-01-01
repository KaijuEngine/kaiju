package content_workspace

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func meshGeometryStatus(mode string, settings vg.Settings) string {
	switch mode {
	case "Enabled":
		return "All supported sections, regardless of size"
	case "Disabled":
		return "Use original geometry"
	}
	if !settings.Enabled {
		return "Project default is off"
	}
	return fmt.Sprintf("Automatic from %d triangles", settings.MinimumTriangles)
}

func (w *ContentWorkspace) showVirtualizedGeometry(cc db.CachedContent) {
	visible := !cc.Virtual && !cc.Missing && cc.Config.Type == (db.Mesh{}).TypeName()
	w.el("meshGeometrySettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	mode := "Inherit"
	if cfg := cc.Config.Mesh; cfg != nil && cfg.VirtualizedGeometry != "" {
		mode = cfg.VirtualizedGeometry
	}
	w.el("meshGeometryMode").UI.ToSelect().PickOptionByLabelWithoutEvent(mode)
	status := meshGeometryStatus(mode, w.editor.Project().Settings.VirtualizedGeometry)
	if mode == "Inherit" && cc.Defaults.VirtualizedGeometry != "" {
		status = cc.Defaults.VirtualizedGeometry + " by folder settings"
	}
	w.el("meshGeometryStatus").InnerLabel().SetText(status)
}

func (w *ContentWorkspace) changeVirtualizedGeometry(e *document.Element) {
	if len(w.selectedContent) != 1 {
		return
	}
	id := w.contentEntryId(w.selectedContent[0])
	cc, err := w.cache.Read(id)
	if err != nil || cc.Virtual || cc.Missing || cc.Config.Type != (db.Mesh{}).TypeName() {
		return
	}
	mode := e.UI.ToSelect().Value()
	switch mode {
	case "Inherit":
		mode = ""
	case "Enabled", "Disabled":
	default:
		return
	}
	// Cache reads share the mesh configuration with the current snapshot.
	// Publish a new copy only after committing the source manifest.
	var cfg db.MeshConfig
	if cc.Config.Mesh != nil {
		cfg = *cc.Config.Mesh
	}
	if mode == cfg.VirtualizedGeometry {
		return
	}
	cfg.VirtualizedGeometry = mode
	updated := cc.Config
	updated.Mesh = &cfg
	if err = db.WriteConfig(cc.Path, updated, w.pfs); err == nil {
		cc.Config = updated
		err = editor_workspace.RebuildVirtualizedGeometry(w.editor, id)
	}
	w.showVirtualizedGeometry(cc)
	if err != nil {
		slog.Error("Updating Virtualized Geometry", "path", cc.Path, "error", err)
		w.el("meshGeometryStatus").InnerLabel().SetText(w.Host.Messages.Label("editor.content.updateFailedSeeTheEditorLog", "Update failed. See the editor log."))
	}
}
