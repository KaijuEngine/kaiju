/******************************************************************************/
/* css_flex_helpers.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// Flex item sizing has no effect outside a flex formatting context. Keep the
// specified grow value on Layout so a later responsive display change can use
// it, but do not disable intrinsic sizing of an ordinary block/inline box.
func applyFlexGrowSizing(panel *ui.Panel, grow float32) {
	if grow <= 0 {
		return
	}
	parent := panel.Base().Entity().Parent
	if parent == nil {
		return
	}
	u := ui.FirstOnEntity(parent)
	if u == nil || u.IsType(ui.ElementTypeLabel) || !u.ToPanel().IsFlex() {
		return
	}
	switch u.ToPanel().FlexDirection() {
	case ui.FlexDirectionRow, ui.FlexDirectionRowReverse:
		panel.DontFitContentWidth()
	default:
		panel.DontFitContentHeight()
	}
}

func setFlexBasis(panel *ui.Panel, elm *document.Element, v style.Value, host *engine.Host) error {
	layout := panel.Base().Layout()
	switch v.Str {
	case "", "auto", "initial", "inherit", "unset":
		layout.SetFlexBasisAuto()
		return nil
	}
	if v.Unit == "%" {
		layout.SetFlexBasis(float32(v.Num/100), true)
		return nil
	}
	w, h := cssContainingSize(panel)
	basis := w
	if parent := panel.Base().Entity().Parent; parent != nil {
		if p := ui.FirstOnEntity(parent); p != nil && !p.IsType(ui.ElementTypeLabel) {
			switch p.ToPanel().FlexDirection() {
			case ui.FlexDirectionColumn, ui.FlexDirectionColumnReverse:
				basis = h
			}
		}
	}
	n, err := v.ResolveLength(cssLengthContext(elm, host, basis))
	if err != nil {
		return err
	}
	layout.SetFlexBasis(n, false)
	return nil
}
func setFlexDirection(panel *ui.Panel, value string) bool {
	switch strings.TrimSpace(value) {
	case "row", "initial", "inherit", "unset":
		panel.SetFlexDirection(ui.FlexDirectionRow)
	case "row-reverse":
		panel.SetFlexDirection(ui.FlexDirectionRowReverse)
	case "column":
		panel.SetFlexDirection(ui.FlexDirectionColumn)
	case "column-reverse":
		panel.SetFlexDirection(ui.FlexDirectionColumnReverse)
	default:
		return false
	}
	return true
}

func setFlexWrap(panel *ui.Panel, value string) bool {
	switch strings.TrimSpace(value) {
	case "nowrap", "initial", "inherit", "unset":
		panel.SetFlexWrap(ui.FlexWrapNoWrap)
	case "wrap":
		panel.SetFlexWrap(ui.FlexWrapWrap)
	case "wrap-reverse":
		panel.SetFlexWrap(ui.FlexWrapWrapReverse)
	default:
		return false
	}
	return true
}

func parseFlexAlign(value string) (ui.FlexAlign, bool) {
	switch strings.TrimSpace(value) {
	case "auto":
		return ui.FlexAlignAuto, true
	case "normal", "stretch", "initial", "inherit", "unset":
		return ui.FlexAlignStretch, true
	case "start", "flex-start", "self-start", "baseline":
		return ui.FlexAlignStart, true
	case "end", "flex-end", "self-end":
		return ui.FlexAlignEnd, true
	case "center":
		return ui.FlexAlignCenter, true
	default:
		return ui.FlexAlignAuto, false
	}
}
