/******************************************************************************/
/* css_sizing_constraints.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"kaijuengine.com/engine/ui"
)

type cssSizingConstraints struct {
	MinWidth      float32
	MaxWidth      float32
	MinHeight     float32
	MaxHeight     float32
	AspectRatio   float32
	UsesBoxSizing bool
}

func (c cssSizingConstraints) HasMinWidth() bool {
	return c.MinWidth > 0
}

func (c cssSizingConstraints) HasMaxWidth() bool {
	return c.MaxWidth >= 0
}

func (c cssSizingConstraints) HasMinHeight() bool {
	return c.MinHeight > 0
}

func (c cssSizingConstraints) HasMaxHeight() bool {
	return c.MaxHeight >= 0
}

func (c cssSizingConstraints) HasAspectRatio() bool {
	return c.AspectRatio > 0
}

func (c cssSizingConstraints) HasBoxSizing() bool {
	return c.UsesBoxSizing
}

func (c cssSizingConstraints) UsesBorderBox() bool {
	return c.UsesBoxSizing
}

func currentSizingConstraints(panel *ui.Panel) cssSizingConstraints {
	return cssSizingConstraints{
		MinWidth:      float32(panel.GetMinSize().X()),
		MaxWidth:      float32(panel.GetMaxSize().X()),
		MinHeight:     float32(panel.GetMinSize().Y()),
		MaxHeight:     float32(panel.GetMaxSize().Y()),
		AspectRatio:   panel.GetAspectRatio(),
		UsesBoxSizing: panel.GetUsesBorderBox(),
	}
}

func enableMinWidth(panel *ui.Panel, v float32) {
	panel.SetMinWidth(max(0, v))
}

func disableMinWidth(panel *ui.Panel) {
	panel.SetMinWidth(0)
}

func enableMaxWidth(panel *ui.Panel, v float32) {
	panel.SetMaxWidth(max(0, v))
}

func disableMaxWidth(panel *ui.Panel) {
	panel.SetMaxWidth(-1)
}

func enableMinHeight(panel *ui.Panel, v float32) {
	panel.SetMinHeight(max(0, v))
}

func disableMinHeight(panel *ui.Panel) {
	panel.SetMinHeight(0)
}

func enableMaxHeight(panel *ui.Panel, v float32) {
	panel.SetMaxHeight(max(0, v))
}

func disableMaxHeight(panel *ui.Panel) {
	panel.SetMaxHeight(-1)
}

func enableAspectRatio(panel *ui.Panel, ratio float32) {
	panel.SetAspectRatio(ratio)
}

func disableAspectRatio(panel *ui.Panel) {
	panel.SetAspectRatio(0)
}

func enableBorderBoxSizing(panel *ui.Panel) {
	panel.SetUsesBorderBox(true)
}

func enableContentBoxSizing(panel *ui.Panel) {
	panel.SetUsesBorderBox(false)
}

func applyWidthConstraints(panel *ui.Panel, width float32) float32 {
	c := currentSizingConstraints(panel)
	if c.HasMinWidth() && width < c.MinWidth {
		return c.MinWidth
	}
	if c.HasMaxWidth() && width > c.MaxWidth {
		return c.MaxWidth
	}
	return width
}

func applyHeightConstraints(panel *ui.Panel, height float32) float32 {
	c := currentSizingConstraints(panel)
	if c.HasMinHeight() && height < c.MinHeight {
		return c.MinHeight
	}
	if c.HasMaxHeight() && height > c.MaxHeight {
		return c.MaxHeight
	}
	return height
}
