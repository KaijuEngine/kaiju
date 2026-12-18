package editor_workspace

import (
	"log/slog"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/project/project_database/content_database"
)

const OpenRelatedAsset editor_action.ActionID = "editor.openRelatedAsset"

// AssetTarget uses a Content ID and, optionally, a stable key local to that
// asset. The destination validates the key, never a display name or list index.
type AssetTarget struct {
	Asset     string `json:"asset,omitempty"`
	Region    string `json:"region,omitempty"`
	Workspace string `json:"workspace,omitempty"`
}

// AssetDestination prepares before any workspace closes. The returned function
// installs the document after Open. Neither step may discard unsaved changes.
type AssetDestination interface {
	PrepareRelatedAsset(content_database.CachedContent, string) (func() error, error)
}

// AssetSelection supplies the command palette's implicit target.
type AssetSelection interface{ SelectedAsset() AssetTarget }

// AssetOrigin optionally captures transient UI state before Close. The callback
// runs after Open and receives false if the visited asset has disappeared.
type AssetOrigin interface{ CaptureAssetReturn() func(bool) }

func VisitAsset(ed WorkspaceEditorInterface, target AssetTarget) {
	if target.Asset == "" {
		return
	}
	if result := ed.Actions().Run(editor_action.Request{ID: OpenRelatedAsset, Source: editor_action.SourceMenu, Params: target}); !result.OK {
		slog.Warn("Could not open asset", "asset", target.Asset, "error", result.Message)
	}
}
