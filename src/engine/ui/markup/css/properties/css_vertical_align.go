/******************************************************************************/
/* css_vertical_align.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func (p VerticalAlign) Sort() int { return 1 }

func directChildLabels(elm *document.Element) []*ui.Label {
	labels := make([]*ui.Label, 0)
	for _, child := range elm.Children {
		if child.IsText() && child.UI != nil {
			labels = append(labels, child.UI.ToLabel())
		}
	}
	return labels
}

func verticalAlignOffset(value string, elm *document.Element) (float32, bool, error) {
	switch value {
	case "auto", "baseline", "top", "text-top", "initial":
		return 0, false, nil
	case "middle":
		return 0.5, false, nil
	case "bottom", "text-bottom":
		return 1, false, nil
	case "sub":
		return 0, true, nil
	case "super":
		return 0, true, nil
	case "inherit":
		if parent := elm.Parent.Value(); parent != nil {
			if labels := directChildLabels(parent); len(labels) > 0 {
				return labelVerticalAlignOffset(labels[0]), false, nil
			}
		}
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("unsupported vertical-align value: %s", value)
	}
}

func labelVerticalAlignOffset(label *ui.Label) float32 {
	parent := label.Base().Entity().Parent
	if parent == nil {
		return 0
	}
	parentLayout := ui.FirstOnEntity(parent).Layout()
	available := parentLayout.ContentSize().Y() - label.Measure().Y()
	if available <= 0 {
		return 0
	}
	return float32(-label.Base().Layout().InnerOffset().Top() / available)
}

func setLabelVerticalAlign(label *ui.Label, align float32, shifted bool, value string) {
	label.SetBaseline(rendering.FontBaselineLineBox)
	alignOffset := float32(0)
	if parent := label.Base().Entity().Parent; parent != nil {
		parentLayout := ui.FirstOnEntity(parent).Layout()
		contentHeight := parentLayout.ContentSize().Y()
		labelHeight := label.Measure().Y()
		if contentHeight > labelHeight {
			alignOffset = float32(contentHeight-labelHeight) * align
		}
	}
	layout := label.Base().Layout()
	layout.SetInnerOffsetTop(-alignOffset)
	local := layout.LocalInnerOffset()
	offset := float32(0)
	if shifted {
		offset = label.FontSize() * 0.35
		if value == "sub" {
			offset = -offset
		}
	}
	layout.SetLocalInnerOffset(float32(local.Left()), offset, float32(local.Right()), float32(local.Bottom()))
}

// auto|baseline|bottom|middle|sub|super|text-bottom|text-top|top|initial|inherit
func (p VerticalAlign) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("expected exactly 1 value but got %d", len(values))
	}
	align, shifted, err := verticalAlignOffset(values[0].Str, elm)
	if err != nil {
		return err
	}
	labels := directChildLabels(elm)
	for _, l := range labels {
		// HTML flow positions the line using the element's computed line
		// height. Measure the caption with that same height, even for
		// "normal", or a font's shorter native line adds extra ascent.
		if panel.UsesCSSPaint() {
			l.SetLineHeight(elm.CSSLineHeight())
		}
		setLabelVerticalAlign(l, align, shifted, values[0].Str)
	}
	return nil
}
