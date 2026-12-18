package content_workspace

import (
	"errors"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) assetTarget(e *document.Element) editor_workspace.AssetTarget {
	return editor_workspace.AssetTarget{Asset: w.contentEntryId(e), Region: e.Attribute("data-mesh-key")}
}

func (w *ContentWorkspace) SelectedAsset() editor_workspace.AssetTarget {
	if len(w.selectedContent) != 1 {
		return editor_workspace.AssetTarget{}
	}
	return w.assetTarget(w.selectedContent[0])
}

func (w *ContentWorkspace) PrepareRelatedAsset(cc db.CachedContent, region string) (func() error, error) {
	if region != "" && cc.Config.Type == "Sprite" {
		if !slices.ContainsFunc(shelfParts(w.editor, cc), func(p ShelfPart) bool { return p.Key == region }) {
			return nil, errors.New("sprite region no longer exists")
		}
	} else if region != "" {
		if sub, ok := contentWorkspaceMeshConfigSubmesh(cc.Config.Mesh, region); !ok || sub.Missing {
			return nil, errors.New("asset region no longer exists")
		}
	}
	return func() error {
		id := cc.Id()
		entry, ok := w.Doc.GetElementById(id)
		if !ok {
			// Content batches may still be populating when navigation is requested.
			w.addContentBatch([]string{id})
			entry, ok = w.Doc.GetElementById(id)
			if !ok {
				return errors.New("content entry is unavailable")
			}
		}
		if !strings.HasPrefix(cc.Path, w.cache.Destination()+"/") {
			w.useFolder("Content")
		}
		if !entry.UI.IsActive() {
			w.resetFilters(nil)
		}
		if region != "" && (cc.Config.Type == "Sprite" || len(contentWorkspaceMeshSubmeshes(cc.Config.Mesh)) > 1) {
			if entry.Attribute("data-expanded") != "true" {
				w.toggleMeshEntry(entry.Children[3])
			}
			entry, ok = w.Doc.GetElementById(contentWorkspaceSubmeshElementId(id, region))
			if !ok || entry.Attribute("data-mesh-key") != region {
				return errors.New("asset region was removed")
			}
		}
		w.clearSelection()
		w.appendSelected(entry)
		w.showRightPanel()
		w.contentList.UIPanel.ScrollToChild(entry.UI)
		return nil
	}, nil
}
