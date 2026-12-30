package common_workspace

import (
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

// Tooltip is a non-interactive overlay owned by the workspace's UI manager.
type Tooltip struct {
	panel *ui.Panel
	label *ui.Label
	scale float32
}

func (t *Tooltip) Init(man *ui.Manager) { t.InitAt(man, 20) }

// InitAt places tooltips above the owning modal.
func (t *Tooltip) InitAt(man *ui.Manager, z float32) {
	t.scale = 0
	t.panel = man.Add().ToPanel()
	t.panel.Init(nil, ui.ElementTypePanel)
	t.panel.EnableMarkupOrder()
	t.panel.SetPointerEvents(-1)
	t.panel.SetColor(editor_theme.Header)
	t.panel.SetBorderStyle(ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid, ui.BorderStyleSolid)
	edge := editor_theme.Edge
	t.panel.SetBorderColor(edge, edge, edge, edge)
	layout := t.panel.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetZ(z)
	t.label = man.Add().ToLabel()
	t.label.Init("")
	t.label.SetColor(editor_theme.Text)
	t.panel.AddChild(t.label.Base())
	t.Hide()
}

// Show wraps at maxWidth logical pixels, or at the window edge for zero.
func (t *Tooltip) Show(text string, maxWidth float32) {
	if text == "" {
		t.Hide()
		return
	}
	panel := t.panel.Base()
	layout := panel.Layout()
	win := panel.Host().Window
	if t.scale != win.UIScale() {
		t.scale = win.UIScale()
		border, radius := win.ScalePixels(1), win.ScalePixels(2)
		t.panel.SetBorderSize(border, border, border, border)
		t.panel.SetBorderRadius(radius, radius, radius, radius)
		t.label.SetFontSize(win.ScalePixels(12))
	}
	px, py := win.ScalePixels(8), win.ScalePixels(4)
	layout.SetPadding(px, py, px, py)
	width := float32(win.Width()) - float32(layout.Padding().Horizontal()) - float32(layout.Border().Horizontal())
	if maxWidth > 0 {
		width = min(width, win.ScalePixels(maxWidth))
	}
	width = max(1, width)
	if panel.IsActive() && t.label.Text() == text && t.label.MaxWidth() == width {
		t.Move()
		return
	}
	t.label.SetMaxWidth(width)
	t.label.SetText(text)
	panel.Show()
	panel.Clean()
	t.Move()
}

func (t *Tooltip) Move() { PositionTooltip(t.panel.Base()) }

func (t *Tooltip) Hide() {
	if t.panel != nil && t.panel.Base().IsActive() {
		t.panel.Base().Hide()
	}
}

// RowTooltips reads the current title of the hovered row. Markup
// hover includes descendants, so moving onto a control keeps the same timer.
type RowTooltips struct {
	tip     Tooltip
	row     *document.Element
	docs    []*document.Document
	elapsed float64
}

func (t *RowTooltips) Init(man *ui.Manager) { t.tip.Init(man) }

// Bind once per document, reusing the manager's overlay across UI reloads.
func (t *RowTooltips) Bind(doc *document.Document, classes ...string) {
	t.Hide()
	t.docs = t.docs[:0]
	t.BindPanel(doc, classes...)
}

// BindPanel shares the hover timer and dropdown suppression across documents
// owned by the same workspace. Call Bind for the first document.
func (t *RowTooltips) BindPanel(doc *document.Document, classes ...string) {
	t.docs = append(t.docs, doc)
	for _, class := range classes {
		for _, row := range doc.GetElementsByClass(class) {
			t.BindRow(row)
		}
	}
}

// BindRow adds a single hover target, including rows created after Bind.
func (t *RowTooltips) BindRow(row *document.Element) {
	row.UI.AddEvent(ui.EventTypeEnter, func() {
		t.Hide()
		t.row = row
	})
	row.UI.AddEvent(ui.EventTypeExit, func() {
		if t.row == row {
			t.Hide()
		}
	})
}

func (t *RowTooltips) Hide() {
	t.row = nil
	t.elapsed = 0
	t.tip.Hide()
}

func (t *RowTooltips) Update(dt float64) {
	if t.row == nil {
		return
	}
	target := t.row.UI
	win := target.Host().Window
	mouse := &win.Mouse
	if !target.IsActive() || !win.IsFocused() || context_menu.IsOpen() ||
		mouse.Pressed(hid.MouseButtonLeft) || mouse.Held(hid.MouseButtonLeft) ||
		mouse.Pressed(hid.MouseButtonRight) || mouse.Held(hid.MouseButtonRight) {
		t.Hide()
		return
	}
	// Inspect the live tag index. A panel can replace its selects after Bind.
	for _, doc := range t.docs {
		if !doc.IsActive() {
			continue
		}
		for _, e := range doc.GetElementsByTagName("select") {
			if e.UI.ToSelect().IsOpen() {
				t.Hide()
				return
			}
		}
	}
	if mouse.Scrolled() {
		t.elapsed = 0
		t.tip.Hide()
		return
	}
	t.elapsed += dt
	if t.elapsed < .4 {
		return
	}
	t.tip.Show(t.row.Attribute("title"), 320)
}
