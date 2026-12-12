/******************************************************************************/
/* css_display.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// block|inline|inline-block|flex|inline-flex|grid|inline-grid|flow-root|none|contents|block flex|block flow|block flow-root|block grid|inline flex|inline flow|inline flow-root|inline grid|table|table-row|list-item|inherit|initial|revert|revert-layer|unset
func (p Display) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	kind, ok := values.Display()
	if !ok {
		return errors.New("invalid display value")
	}
	if kind == "inherit" {
		kind = elm.Parent.Value().CSSDisplayName()
	}
	switch kind {
	case "none":
		panel.Base().SetCSSDisplayVisible(false)
		return nil
	case "flex", "inline-flex", "grid", "inline-grid":
		if panel.CSSDisplay() != ui.CSSDisplayLegacy {
			panel.SetListItem(false)
			if kind == "inline-flex" || kind == "inline-grid" {
				panel.SetCSSDisplay(ui.CSSDisplayInlineBlock)
			} else {
				panel.SetCSSDisplay(ui.CSSDisplayBlock)
			}
		}
		panel.Base().SetCSSDisplayVisible(true)
		if kind == "flex" || kind == "inline-flex" {
			panel.SetFlex()
		} else if !panel.IsGrid() {
			panel.SetGrid(0)
		}
		return nil
	case "block", "inline", "inline-block", "flow-root", "table", "inline-table", "table-header-group", "table-footer-group", "table-row-group", "table-row", "table-cell", "table-caption", "list-item":
		display := ui.CSSDisplayInline
		switch kind {
		case "block", "flow-root", "list-item":
			display = ui.CSSDisplayBlock
		case "inline-block":
			display = ui.CSSDisplayInlineBlock
		case "table", "inline-table":
			display = ui.CSSDisplayTable
		case "table-header-group", "table-footer-group", "table-row-group":
			display = ui.CSSDisplayTableRowGroup
		case "table-row":
			display = ui.CSSDisplayTableRow
		case "table-cell":
			display = ui.CSSDisplayTableCell
		case "table-caption":
			display = ui.CSSDisplayTableCaption
		}
		if panel.CSSDisplay() != ui.CSSDisplayLegacy {
			panel.SetCSSDisplay(display)
			panel.SetListItem(kind == "list-item")
		}
		panel.Base().SetCSSDisplayVisible(true)
		panel.SetFlowLayout()
		return nil
	default:
		return nil
	}
}
