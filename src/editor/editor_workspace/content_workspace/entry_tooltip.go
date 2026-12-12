package content_workspace

import (
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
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
	t.panel.SetColor(matrix.ColorRGBInt(0x28, 0x28, 0x28))
	t.panel.SetBorderSize(2, 2, 2, 2)
	t.panel.SetBorderStyle(ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid)
	white := matrix.ColorWhite()
	t.panel.SetBorderColor(white, white, white, white)
	layout := t.panel.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetZ(20)
	t.label = man.Add().ToLabel()
	t.label.Init("")
	t.label.SetColor(matrix.ColorRGBInt(0xAA, 0xAA, 0xAA))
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
	padding := e.UI.Host().Window.ScalePixels(5)
	layout.SetPadding(padding, padding, padding, padding)
	t.label.SetMaxWidth(max(1, float32(e.UI.Host().Window.Width())-layout.Padding().Horizontal()-layout.Border().Horizontal()))
	t.label.SetText(text)
	t.panel.Base().Show()
	t.panel.Base().Clean()
	t.position()
}

func (t *EntryTooltip) Move(e *document.Element) {
	if context_menu.IsOpen() {
		t.Hide()
	} else if t.owner != e {
		t.Enter(e)
	} else {
		t.position()
	}
}

func (t *EntryTooltip) position() {
	win := t.panel.Base().Host().Window
	p := win.Mouse.ScreenPosition()
	layout := t.panel.Base().Layout()
	size := layout.PixelSize()
	gapX, gapY, statusBarHeight := win.ScalePixels(10), win.ScalePixels(20), win.ScalePixels(20)
	x, y := p.X()+gapX, p.Y()+gapY
	if x+size.Width() > float32(win.Width()) {
		x = max(0, p.X()-size.Width()-gapX)
	}
	if y+size.Height()+statusBarHeight > float32(win.Height()) {
		y = max(0, p.Y()-size.Height()-gapY)
	}
	layout.SetOffset(x, y)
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
