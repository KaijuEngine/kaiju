/******************************************************************************/
/* progress_bar.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type ProgressBar Panel

type progressBarData struct {
	panelData
	fgPanel *Panel
	track   *Panel
	value   float32
}

func (u *UI) ToProgressBar() *ProgressBar { return (*ProgressBar)(u) }
func (p *ProgressBar) Base() *UI          { return (*UI)(p) }

func (p *ProgressBar) data() *progressBarData {
	return p.elmData.(*progressBarData)
}

func (p *ProgressBar) Init(fgTexture, bgTexture *rendering.Texture) {
	pd := &progressBarData{
		value: 0,
	}
	p.elmData = pd
	// The bar's own panel is the track (bgTexture / SetBGColor); the fill is
	// a child panel sized by the progress bar itself (onLayoutUpdating)
	// rather than a stretch stylizer, so the value keeps its proportion
	// across layout passes instead of being stretched back to the full
	// width.
	p.Base().ToPanel().Init(bgTexture, ElementTypeProgressBar)
	fgPanel := p.man.Value().Add().ToPanel()
	fgPanel.Init(fgTexture, ElementTypePanel)
	fgPanel.layout.SetPositioning(PositioningAbsolute)
	fgPanel.layout.SetZ(0.2)
	fgPanel.entity.SetParent(&p.entity)
	pd.fgPanel = fgPanel
}

func (b *ProgressBar) update(deltaTime float64) {
	defer tracing.NewFineRegion("ProgressBar.update").End()
	b.Base().ToPanel().update(deltaTime)
	b.onLayoutUpdating()
}

// onLayoutUpdating resizes the fill to the bar's current content box and
// value. It runs from the layout pass (Layout.prepare) and after SetValue so
// the fill keeps its proportion when the bar is resized.
func (b *ProgressBar) onLayoutUpdating() {
	data := b.data()
	if data.fgPanel == nil {
		return
	}
	wh := b.Base().layout.ContentSize()
	fg := &data.fgPanel.layout
	if data.track == nil && !b.Base().ToPanel().UsesCSSPaint() {
		fg.Scale(float32(max(.001, wh.Width()*matrix.Float(data.value)+1)), float32(wh.Height()))
		return
	}
	if data.track != nil {
		data.track.layout.Scale(float32(max(.001, wh.X())), float32(max(.001, wh.Y())))
		data.track.layout.SetOffset(float32(b.layout.Padding().Left()), float32(b.layout.Padding().Top()))
	}
	fg.SetOffset(float32(b.layout.Padding().Left()), float32(b.layout.Padding().Top()))
	fg.Scale(float32(max(.001, wh.Width()*matrix.Float(data.value))), float32(max(.001, wh.Height())))
	data.fgPanel.Base().SetCSSDisplayVisible(data.value > 0)
}

// CSSParts exposes the native fill and adds a track inside the border box only
// when a stylesheet addresses the control's pseudo-elements.
func (b *ProgressBar) CSSParts() (track, fill *Panel) {
	d := b.data()
	if d.track == nil {
		d.track = b.man.Value().Add().ToPanel()
		d.track.Init(nil, ElementTypePanel)
		d.track.DontFitContent()
		d.track.layout.SetPositioning(PositioningAbsolute)
		d.track.AllowClickThrough()
		b.Base().ToPanel().InsertChild(d.track.Base(), 0)
	}
	return d.track, d.fgPanel
}

func (b *ProgressBar) SetValue(value float32) {
	data := b.data()
	data.value = float32(matrix.Clamp(value, 0, 1))
	b.onLayoutUpdating()
}

func (b *ProgressBar) Value() float32 {
	return b.data().value
}

func (b *ProgressBar) SetFGColor(fgColor matrix.Color) {
	b.data().fgPanel.SetColor(fgColor)
}

func (b *ProgressBar) SetBGColor(bgColor matrix.Color) {
	(*Panel)(b).SetColor(bgColor)
}
