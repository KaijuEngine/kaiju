package content_workspace

import (
	"cmp"
	"fmt"
	"log/slog"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) showTextureFilter(cc db.CachedContent) {
	w.showVirtualTexture(cc)
	visible := cc.CanSetTextureFilter()
	w.el("textureFilterSettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	mode := cmp.Or(cc.Config.Filter, "Inherit")
	w.el("textureFilterMode").UI.ToSelect().PickOptionByLabelWithoutEvent(mode)
	status := w.Host.Messages.Label("editor.content.overridesTheFolderSetting", "Overrides the folder setting")
	if mode == "Inherit" {
		status = w.Host.Messages.Label("editor.content.useTheEngineDefault", "Use the engine default")
		if cc.Defaults.Filter != "" {
			status = inheritedSetting(w.Host.Messages, cc.Defaults.Filter)
		}
	}
	w.el("textureFilterStatus").InnerLabel().SetText(status)
}

func (w *ContentWorkspace) changeTextureFilter(e *document.Element) {
	if len(w.selectedContent) != 1 {
		return
	}
	id := w.contentEntryId(w.selectedContent[0])
	if err := w.cache.SetTextureFilter(w.pfs, id, e.UI.ToSelect().Value()); err != nil {
		slog.Error("saving texture filter", "id", id, "error", err)
		if cc, err := w.cache.Read(id); err == nil {
			w.showTextureFilter(cc)
			w.el("textureFilterStatus").InnerLabel().SetText(w.Host.Messages.Label("editor.content.couldnTSaveTheTextureFilter", "Couldn’t save the texture filter."))
		}
		return
	}
	w.editor.Events().OnContentChangesSaved.Execute(id)
}

func (w *ContentWorkspace) refreshTextureFilter(id string) {
	cc, err := w.cache.Read(id)
	if err != nil || !cc.CanSetTextureFilter() {
		return
	}
	if entry, ok := w.Doc.GetElementById(id); ok {
		w.loadEntryImage(entry, &cc)
		hasChildren := HasExpandableSprites(&cc)
		entry.SetAttribute("data-has-submeshes", fmt.Sprintf("%t", hasChildren))
		w.setMeshExpandVisible(entry, entry.UI.Entity().IsActive() && hasChildren)
	}
	if len(w.selectedContent) == 1 && w.contentEntryId(w.selectedContent[0]) == id {
		w.showTextureFilter(cc)
		w.showTextureSpriteSettings(cc)
	}
}
