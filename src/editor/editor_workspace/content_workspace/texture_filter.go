package content_workspace

import (
	"cmp"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_embedded_content"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) showTextureFilter(cc db.CachedContent) {
	visible := cc.CanSetTextureFilter()
	w.el("textureFilterSettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	mode := cmp.Or(cc.Config.Filter, "Inherit")
	w.el("textureFilterMode").UI.ToSelect().PickOptionByLabelWithoutEvent(mode)
	status := "Overrides the folder setting"
	if mode == "Inherit" {
		status = "Use the engine default"
		if cc.Defaults.Filter != "" {
			status = cc.Defaults.Filter + " from folder settings"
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
			w.el("textureFilterStatus").InnerLabel().SetText("Couldn’t save the texture filter.")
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
	// Local saves update the cache before the next scan. Resolve the new
	// sampler before requesting another preview, even when the pixels match.
	if assets, ok := w.Host.AssetDatabase().(*editor_embedded_content.EditorContent); ok {
		filterChanged := assets.ContentFilter(id) != cc.Filter()
		metaChanged := assets.TextureMeta(id) != cc.TextureMetaJSON()
		if filterChanged || metaChanged {
			assets.SetProjectContentIndex(w.cache.List())
			if filterChanged {
				if entry, ok := w.Doc.GetElementById(id); ok {
					w.loadEntryImage(entry, &cc)
				}
			}
		}
	}
	if entry, ok := w.Doc.GetElementById(id); ok {
		hasChildren := HasExpandableSprites(&cc)
		entry.SetAttribute("data-has-submeshes", fmt.Sprintf("%t", hasChildren))
		w.setMeshExpandVisible(entry, entry.UI.Entity().IsActive() && hasChildren)
	}
	if len(w.selectedContent) == 1 && w.contentEntryId(w.selectedContent[0]) == id {
		w.showTextureFilter(cc)
		w.showTextureSpriteSettings(cc)
	}
}
