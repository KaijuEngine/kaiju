/******************************************************************************/
/* checkbox.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import "kaijuengine.com/matrix"

// checkbox_atlas.png has one column per interaction state. Its rows are
// unchecked and checked boxes, then unselected and selected radio buttons.
const (
	checkIdle = iota
	checkHover
	checkPressed
	checkDisabled
	checkColumns
)

const checkRows = 4

type checkboxData struct {
	panelData
	isChecked bool
	radio     bool
}

func (c *checkboxData) innerPanelData() *panelData { return &c.panelData }

type Checkbox Panel

func (u *UI) ToCheckbox() *Checkbox { return (*Checkbox)(u) }
func (cb *Checkbox) Base() *UI      { return (*UI)(cb) }

func (cb *Checkbox) CheckboxData() *checkboxData {
	return cb.Base().elmData.(*checkboxData)
}

func (cb *Checkbox) Init() {
	cb.elmData = &checkboxData{}
	base := cb.Base()
	base.ToPanel().Init(controlTexture(base.Host(), "checkbox_atlas.png"), ElementTypeCheckbox)
	// Scale the complete icon. The panel's default 8px nine-slice edges
	// would leave no center for a checkmark in a 16px control.
	cb.shaderData.BorderLen = matrix.Vec2Zero()
	cb.shaderData.setUVSize(1.0/checkColumns, 1.0/checkRows)
	cb.updateAppearance()
	base.AddEvent(EventTypeEnter, cb.updateAppearance)
	base.AddEvent(EventTypeExit, cb.updateAppearance)
	base.AddEvent(EventTypeDown, cb.updateAppearance)
	base.AddEvent(EventTypeUp, cb.updateAppearance)
	base.AddEvent(EventTypeClick, cb.onClick)
}

func (cb *Checkbox) updateAppearance() {
	column := checkIdle
	switch {
	case cb.IsDisabled():
		column = checkDisabled
	case cb.flags.hovering() && cb.flags.isDown():
		column = checkPressed
	case cb.flags.hovering():
		column = checkHover
	}
	data := cb.CheckboxData()
	row := 0
	if data.radio {
		row += 2
	}
	if data.isChecked {
		row++
	}
	cb.shaderData.setUVXY(float32(column)/checkColumns, float32(row), checkRows)
	cb.Base().paintChanged()
}

func (cb *Checkbox) onClick() {
	if cb.IsDisabled() {
		return
	}
	data := cb.CheckboxData()
	if !data.radio || !data.isChecked {
		cb.SetChecked(!data.isChecked)
	}
}

func (cb *Checkbox) SetRadio(radio bool) {
	cb.CheckboxData().radio = radio
	cb.updateAppearance()
}

func (cb *Checkbox) SetCheckedWithoutEvent(isChecked bool) {
	data := cb.CheckboxData()
	if data.isChecked == isChecked {
		return
	}
	data.isChecked = isChecked
	cb.updateAppearance()
}

func (cb *Checkbox) SetChecked(isChecked bool) {
	cb.SetCheckedWithoutEvent(isChecked)
	cb.Base().requestEvent(EventTypeChange)
}

func (cb *Checkbox) IsChecked() bool { return cb.CheckboxData().isChecked }

func (cb *Checkbox) IsDisabled() bool { return cb.Base().IsDisabled() }

func (cb *Checkbox) SetDisabled(disabled bool) { cb.Base().SetDisabled(disabled) }
