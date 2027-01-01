package content_workspace

import (
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

// EntryTooltip displays asset metadata in the Stage and Content workspaces.
type EntryTooltip struct {
	cache    *content_database.Cache
	messages *localization.Messages
	tip      common_workspace.Tooltip
	owner    *document.Element
}

func (t *EntryTooltip) Init(man *ui.Manager, cache *content_database.Cache) {
	t.cache = cache
	t.messages = man.Host.Messages
	t.owner = nil
	t.tip.Init(man)
}

func (t *EntryTooltip) Enter(e *document.Element) {
	if context_menu.IsOpen() {
		t.Hide()
		return
	}
	id := e.Attribute("data-content-id")
	if id == "" {
		id = e.Attribute("id")
	}
	cc, err := t.cache.Read(id)
	if err != nil {
		t.Hide()
		slog.Error("failed to read asset tooltip", "id", id, "error", err)
		return
	}
	text := t.messages.FormatLabel("editor.content.tooltip.asset", "Name: {name}\nType: {type}", localization.Args{"name": cc.Config.Name, "type": CategoryCaption(t.messages, cc.Config.Type)})
	if key := e.Attribute("data-mesh-key"); key != "" {
		if submesh, ok := contentWorkspaceMeshConfigSubmesh(cc.Config.Mesh, key); ok {
			text += "\n" + t.messages.FormatLabel("editor.content.tooltip.submesh", "Submesh: {name}", localization.Args{"name": submesh.Name})
		}
	} else if len(cc.Config.Tags) > 0 {
		text += "\n" + t.messages.FormatLabel("editor.content.tooltip.tags", "Tags: {tags}", localization.Args{"tags": strings.Join(cc.Config.Tags.ToSlice(), ",")})
	}
	if reason := e.Attribute("data-packaging"); reason != "" {
		text += "\n" + t.messages.Label("editor.content.tooltip.packaged", "Always packaged") + "\n" + reason
	}
	t.owner = e
	t.tip.Show(text, 0)
}

func (t *EntryTooltip) Move(e *document.Element) {
	if context_menu.IsOpen() {
		t.Hide()
	} else if t.owner != e {
		t.Enter(e)
	} else {
		t.tip.Move()
	}
}

func (t *EntryTooltip) Leave(e *document.Element) {
	if t.owner == e {
		t.Hide()
	}
}

func (t *EntryTooltip) Hide() {
	t.owner = nil
	t.tip.Hide()
}
