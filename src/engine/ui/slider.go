/******************************************************************************/
/* slider.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type sliderData struct {
	panelData
	bgPanel  *Panel
	fgPanel  *Panel
	value    float32
	dragging bool
}

func (s *sliderData) innerPanelData() *panelData { return &s.panelData }

type Slider Panel

func (u *UI) ToSlider() *Slider { return (*Slider)(u) }
func (s *Slider) Base() *UI     { return (*UI)(s) }

func (s *Slider) SliderData() *sliderData {
	return s.elmData.(*sliderData)
}

func (s *Slider) Init() {
	s.elmType = ElementTypeSlider
	ld := &sliderData{}
	s.elmData = ld
	p := s.Base().ToPanel()
	p.Init(nil, ElementTypeSlider)
	man := p.man.Value()
	host := man.Host
	tex := controlTexture(host, assets.TextureSquare)
	ld.bgPanel = man.Add().ToPanel()
	ld.bgPanel.Init(tex, ElementTypePanel)
	ld.bgPanel.layout.Stylizer = LeftStylizer{BasicStylizer{weak.Make(p.Base())}}
	ld.bgPanel.SetColor(matrix.ColorBlack())
	ld.fgPanel = man.Add().ToPanel()
	ld.fgPanel.Init(tex, ElementTypePanel)
	ld.fgPanel.layout.SetPositioning(PositioningAbsolute)
	ld.fgPanel.layout.SetZ(0.2)
	ld.fgPanel.SetColor(matrix.ColorWhite())
	// The slider owns pointer gestures across both the track and the thumb.
	ld.bgPanel.SetPointerEvents(-1)
	ld.fgPanel.SetPointerEvents(-1)
	ld.bgPanel.entity.SetParent(&p.entity)
	ld.fgPanel.entity.SetParent(&p.entity)
	p.Base().AddEvent(EventTypeDown, s.onDown)
}

func (slider *Slider) onLayoutUpdating() {
	ld := slider.elmData.(*sliderData)

	// Background
	bl := &ld.bgPanel.layout
	pLayout := FirstOnEntity(bl.Ui().Entity().Parent).Layout()
	wh := pLayout.ContentSize()
	bl.Scale(float32(max(0.001, wh.Width()-10)), float32(wh.Height()))

	// Foreground
	fl := &ld.fgPanel.layout
	pp := FirstPanelOnEntity(fl.Ui().Entity().Parent)
	ps := (*Slider)(pp)
	wh = pp.Base().layout.ContentSize()
	fl.Scale(float32(wh.Height()/2), float32(wh.Height()))
	ps.SetValueWithoutEvent(ps.Value())
}

func (slider *Slider) update(deltaTime float64) {
	defer tracing.NewFineRegion("Slider.update").End()
	slider.Base().ToPanel().update(deltaTime)
	if slider.IsDisabled() {
		slider.SliderData().dragging = false
		return
	}
	if slider.flags.drag() {
		slider.SetValue(slider.Delta())
		slider.SliderData().dragging = true
	} else if slider.SliderData().dragging {
		slider.submit()
		slider.SliderData().dragging = false
	}
}

func (slider *Slider) Delta() float32 {
	host := slider.Base().Host()
	width := slider.layout.PixelSize().X()
	if width <= 0 {
		return 0
	}
	center := slider.entity.Transform.WorldPosition().X()
	cursor := slider.Base().cursorPos(&host.Window.Cursor).X()
	return float32(.5 + (cursor-center)/width)
}

func (slider *Slider) Value() float32 {
	return slider.SliderData().value
}

func (slider *Slider) SetValueWithoutEvent(value float32) {
	ld := slider.SliderData()
	ld.value = float32(matrix.Clamp(value, 0, 1))
	w := ld.bgPanel.layout.PixelSize().X()
	x := matrix.Clamp((w * matrix.Float(ld.value)), 0, w-ld.fgPanel.layout.PixelSize().X())
	ld.fgPanel.layout.SetInnerOffsetLeft(float32(x))
}

func (slider *Slider) SetValue(value float32) {
	slider.SetValueWithoutEvent(value)
	(*UI)(slider).changed()
}

func (slider *Slider) SetFGColor(fgColor matrix.Color) {
	slider.SliderData().fgPanel.SetColor(fgColor)
}

func (slider *Slider) SetBGColor(bgColor matrix.Color) {
	slider.SliderData().bgPanel.SetColor(bgColor)
}

// SetUniqueBackgrounds swaps the shared square texture for private copies
// on the track and knob panels. Hosts that hide-then-show the slider (the
// debug menu hides all its elements on close) need DISTINCT texture
// objects per hidden-then-shown element or the draws drop (the texCopy
// gotcha — Init loads one shared assets.TextureSquare for both panels).
// track and knob must be distinct textures.
func (slider *Slider) SetUniqueBackgrounds(track, knob *rendering.Texture) {
	ld := slider.SliderData()
	ld.bgPanel.SetBackground(track)
	ld.fgPanel.SetBackground(knob)
}

// SetChromeSortKey lifts the track and knob panels above sort-key-0 draws.
// The internals are created at the default key 0, which ties with the town
// map's ground batch — over the map they paint UNDER it (the same rule the
// Input's internal label/cursor follow).
func (slider *Slider) SetChromeSortKey(sortKey float32) {
	ld := slider.SliderData()
	ld.bgPanel.SetSortKey(sortKey)
	ld.fgPanel.SetSortKey(sortKey)
}

func (slider *Slider) submit() {
	defer tracing.NewRegion("Slider.submit").End()
	slider.Base().ExecuteEvent(EventTypeSubmit)
}

func (slider *Slider) onDown() {
	if slider.IsDisabled() {
		return
	}
	slider.Base().Host().Window.CaptureTouchDrag()
	slider.SetValue(slider.Delta())
}

func (slider *Slider) IsDisabled() bool {
	return slider.Base().IsDisabled()
}

func (slider *Slider) SetDisabled(disabled bool) {
	slider.Base().SetDisabled(disabled)
	if disabled {
		slider.SliderData().dragging = false
	}
}
