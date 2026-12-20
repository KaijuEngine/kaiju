/******************************************************************************/
/* button.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type buttonData struct {
	captionBG    matrix.Color
	hasCaptionBG bool
	panelData
	color matrix.Color
}

type Button Panel

func (u *UI) ToButton() *Button { return (*Button)(u) }
func (b *Button) Base() *UI     { return (*UI)(b) }

func (b *buttonData) innerPanelData() *panelData { return &b.panelData }

func (b *Button) ButtonData() *buttonData {
	return b.Base().elmData.(*buttonData)
}

func (b *Button) Label() *Label {
	var pui *UI
	for _, c := range b.entity.Children {
		pui = FirstOnEntity(c)
		if pui != nil && pui.elmType == ElementTypeLabel {
			break
		} else {
			pui = nil
		}
	}
	return pui.ToLabel()
}

func (b *Button) Init(texture *rendering.Texture, text string) {
	p := b.Base().ToPanel()
	b.elmData = &buttonData{
		color: matrix.ColorWhite(),
	}
	p.Init(texture, ElementTypeButton)
	p.SetColor(matrix.ColorWhite())
	b.setupEvents()
	ps := p.layout.PixelSize()
	p.layout.Scale(float32(ps.Width()), float32(ps.Height()+1))

	// Create the label for the button
	lbl := b.man.Value().Add().ToLabel()
	lbl.Init(text)
	lbl.layout.Stylizer = StretchCenterStylizer{BasicStylizer{weak.Make(b.Base())}}
	lbl.SetColor(matrix.ColorBlack())
	lbl.SetBGColor(b.shaderData.FgColor)
	lbl.SetJustify(rendering.FontJustifyCenter)
	lbl.SetBaseline(rendering.FontBaselineCenter)
	(*Panel)(b).AddChild(lbl.Base())
}

func (b *Button) setupEvents() {
	panel := (*Panel)(b)
	b.Base().AddEvent(EventTypeEnter, func() {
		if b.IsDisabled() {
			return
		}
		if panel.flags.isDown() {
			b.applyTempColor(0.7)
		} else {
			b.applyTempColor(0.8)
		}
	})
	b.Base().AddEvent(EventTypeExit, func() {
		if b.IsDisabled() {
			return
		}
		b.applyTempColor(1)
	})
	b.Base().AddEvent(EventTypeDown, func() {
		if b.IsDisabled() {
			return
		}
		b.applyTempColor(0.7)
	})
	b.Base().AddEvent(EventTypeUp, func() {
		if b.IsDisabled() {
			return
		}
		b.applyTempColor(0.8)
	})
}

func (b *Button) SetColor(color matrix.Color) {
	(*Panel)(b).SetColor(color)
	b.Label().SetBGColor(color)
	b.ButtonData().color = color
}

func (b *Button) setTempColor(color matrix.Color) {
	(*Panel)(b).SetColor(color)
	b.Label().SetBGColor(color)
}

func (b *Button) IsDisabled() bool {
	return b.Base().IsDisabled()
}

func (b *Button) SetDisabled(disabled bool) {
	b.Base().SetDisabled(disabled)
	if disabled {
		b.setTempColor(b.ButtonData().color)
	}
}

func (b *Button) SetCaptionBG(color matrix.Color) {
	b.ButtonData().captionBG = color
	b.ButtonData().hasCaptionBG = true
	b.Label().SetBGColor(color)
}

func (b *Button) applyTempColor(scale float32) {
	c := b.ButtonData().color.ScaleWithoutAlpha(scale)
	c.SetA(1)
	(*Panel)(b).SetColor(c)
	if bd := b.ButtonData(); bd.hasCaptionBG {
		bg := bd.captionBG.ScaleWithoutAlpha(scale)
		bg.SetA(1)
		b.Label().SetBGColor(bg)
	} else {
		b.Label().SetBGColor(matrix.ColorTransparent())
	}
}
