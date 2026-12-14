package content_workspace

import (
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// EntryTooltip displays asset metadata in the Stage and Content workspaces.
type EntryTooltip struct {
	cache *content_database.Cache
	panel *ui.Panel
	label *ui.Label
	owner *document.Element
}

func (t *EntryTooltip) Init(man *ui.Manager, cache *content_database.Cache) {
	t.cache = cache
	t.panel = man.Add().ToPanel()
	t.panel.Init(nil, ui.ElementTypePanel)
	t.panel.EnableMarkupOrder()
	t.panel.SetPointerEvents(-1)
	t.panel.SetColor(matrix.ColorRGBInt(0x2B, 0x29, 0x27))
	border := man.Host.Window.ScalePixels(1)
	radius := man.Host.Window.ScalePixels(6)
	t.panel.SetBorderSize(border, border, border, border)
	t.panel.SetBorderRadius(radius, radius, radius, radius)
	t.panel.SetBorderStyle(ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid)
	edge := matrix.ColorRGBInt(0x56, 0x51, 0x4D)
	t.panel.SetBorderColor(edge, edge, edge, edge)
	layout := t.panel.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetZ(20)
	t.label = man.Add().ToLabel()
	t.label.Init("")
	t.label.SetFontSize(man.Host.Window.ScalePixels(12))
	t.label.SetColor(matrix.ColorRGBInt(0xF4, 0xF4, 0xF5))
	t.panel.AddChild(t.label.Base())
	t.Hide()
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
	text := fmt.Sprintf("Name: %s\nType: %s", cc.Config.Name, cc.Config.Type)
	if key := e.Attribute("data-mesh-key"); key != "" {
		if submesh, ok := contentWorkspaceMeshConfigSubmesh(cc.Config.Mesh, key); ok {
			text += "\nSubmesh: " + submesh.Name
		}
	} else if len(cc.Config.Tags) > 0 {
		text += "\nTags: " + strings.Join(cc.Config.Tags.ToSlice(), ",")
	}
	t.owner = e
	layout := t.panel.Base().Layout()
	win := e.UI.Host().Window
	px, py := win.ScalePixels(10), win.ScalePixels(7)
	layout.SetPadding(px, py, px, py)
	t.label.SetMaxWidth(max(1, float32(win.Width())-layout.Padding().Horizontal()-layout.Border().Horizontal()))
	t.label.SetText(text)
	t.panel.Base().Show()
	t.panel.Base().Clean()
	common_workspace.PositionTooltip(t.panel.Base())
}

func (t *EntryTooltip) Move(e *document.Element) {
	if context_menu.IsOpen() {
		t.Hide()
	} else if t.owner != e {
		t.Enter(e)
	} else {
		common_workspace.PositionTooltip(t.panel.Base())
	}
}

func (t *EntryTooltip) Leave(e *document.Element) {
	if t.owner == e {
		t.Hide()
	}
}

func (t *EntryTooltip) Hide() {
	t.owner = nil
	if t.panel != nil {
		t.panel.Base().Hide()
	}
}
