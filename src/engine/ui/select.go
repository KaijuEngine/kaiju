/******************************************************************************/
/* select.go                                                                  */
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

const (
	selectPopupZ          = 120
	selectPopupGap        = 4
	selectPopupPadding    = 4
	selectMaxVisibleRows  = 8
	selectOptionTextInset = 34
)

type selectData struct {
	panelData
	label              *Label
	list               *Panel
	rows               *Panel
	chevron            *UI
	options            []SelectOption
	selected           int
	isOpen             bool
	text               string
	optionColor        matrix.Color
	textColor          matrix.Color
	customOptionsColor bool
}

type SelectOption struct {
	Name     string
	Value    string
	Disabled bool
	target   *UI
	label    *Label
	check    *Image
}

func (s *selectData) innerPanelData() *panelData { return &s.panelData }

type Select Panel

type SelectTextStylizer struct{ BasicStylizer }
type SelectOptionStylizer struct{ BasicStylizer }
type SelectCheckStylizer struct{ BasicStylizer }
type SelectOptionTextStylizer struct{ BasicStylizer }
type SelectChevronStylizer struct{ BasicStylizer }

// Preserve the original names for callers that install the native stylizers.
type TriangleStylizer = SelectChevronStylizer
type SelectOptionArrowStylizer = SelectCheckStylizer

func layoutSelectLabel(layout *Layout, left, top, width, height float32) {
	width = max(1, width)
	layout.Scale(width, max(1, height))
	layout.SetOffset(left, top)
	layout.ui.ToLabel().SetMaxWidth(width)
}

func (s SelectTextStylizer) ProcessStyle(layout *Layout) []error {
	if parent := s.Parent.Value(); parent != nil && parent.IsValid() {
		size := parent.layout.ContentSize()
		padding := parent.layout.Padding()
		width := size.X()
		if parent.IsType(ElementTypeSelect) && !parent.ToSelect().SelectData().chevron.flags.cssDisplayHidden() {
			width -= matrix.Float(parent.Host().Window.ScalePixels(selectIconSize + 6))
		}
		layoutSelectLabel(layout, float32(padding.Left()), float32(padding.Top()), float32(width), float32(size.Y()))
	}
	return nil
}

func (s SelectOptionStylizer) ProcessStyle(layout *Layout) []error {
	if parent := s.Parent.Value(); parent != nil && parent.IsValid() {
		sel := parent.ToSelect()
		layout.Scale(float32(max(1, sel.OptionsPanel().layout.ContentSize().X())), sel.rowHeight())
	}
	return nil
}

func (s SelectCheckStylizer) ProcessStyle(layout *Layout) []error {
	if parent := s.Parent.Value(); parent != nil && parent.IsValid() {
		scale := parent.Host().UIScale()
		side := selectIconSize * scale
		layout.Scale(side, side)
		layout.SetOffset(7*scale, (float32(parent.layout.PixelSize().Y())-side)*0.5)
	}
	return nil
}

func (s SelectOptionTextStylizer) ProcessStyle(layout *Layout) []error {
	if parent := s.Parent.Value(); parent != nil && parent.IsValid() {
		size := parent.layout.ContentSize()
		scale := parent.Host().UIScale()
		layoutSelectLabel(layout, selectOptionTextInset*scale, 0, float32(size.X())-(selectOptionTextInset+12)*scale, float32(size.Y()))
	}
	return nil
}

func (s SelectChevronStylizer) ProcessStyle(layout *Layout) []error {
	if parent := s.Parent.Value(); parent != nil && parent.IsValid() {
		size := parent.layout.ContentSize()
		padding := parent.layout.Padding()
		side := min(parent.Host().Window.ScalePixels(selectIconSize), float32(max(1, size.Y()+padding.Vertical())))
		layout.Scale(side, side)
		layout.SetOffset(float32(max(0, padding.Left()+size.X()-matrix.Float(side))), float32((size.Y()+padding.Vertical()-matrix.Float(side))*0.5))
	}
	return nil
}

func (u *UI) ToSelect() *Select   { return (*Select)(u) }
func (s *Select) Caption() *Label { return s.SelectData().label }

// OptionsPanel holds the dropdown outside the control's clipping hierarchy.
func (s *Select) OptionsPanel() *Panel { return s.SelectData().list }
func (s *Select) SetNativeArrow(visible bool) {
	data := s.SelectData()
	if visible == data.chevron.flags.cssDisplayHidden() {
		data.chevron.SetCSSDisplayVisible(visible)
		data.label.Base().SetDirty(DirtyTypeGenerated)
	}
}

// LiftChromeSortKey raises the select's own caption label and
// chevron above sort-key-0 draws. Hosts that lift every draw with panel
// sort keys (the debug menu over the town map) need this: the chrome is
// created with the default key 0 and would paint under the map (the same
// rule the Input's internal label/cursor follow). The expanded option list
// lifts itself through setListSortKeys.
func (s *Select) LiftChromeSortKey(sortKey float32) {
	data := s.SelectData()
	data.label.SetSortKey(sortKey)
	data.chevron.ToPanel().SetSortKey(sortKey)
}

// SetUniqueBackgrounds swaps the shared square texture for private copies
// on the control, the expanded list and every option panel. Hosts that
// hide-then-show the select (the debug menu hides all its elements on
// close) need DISTINCT texture objects per hidden-then-shown element or
// the draws drop (the texCopy gotcha — Init loads one shared
// assets.TextureSquare for all of them). The three argument groups must be
// distinct textures; optionTextures maps 1:1 onto the options in add order
// (shorter slices leave the tail options on the shared texture).
func (s *Select) SetUniqueBackgrounds(control, list *rendering.Texture, optionTextures ...*rendering.Texture) {
	data := s.SelectData()
	s.Base().ToPanel().SetBackground(control)
	data.list.SetBackground(list)
	for i := range data.options {
		if i >= len(optionTextures) || optionTextures[i] == nil {
			continue
		}
		if t := data.options[i].target; t != nil {
			t.ToPanel().SetBackground(optionTextures[i])
		}
	}
}
func (s *Select) Base() *UI { return (*UI)(s) }

func (s *Select) SelectData() *selectData {
	return s.elmData.(*selectData)
}

func newSelectLabel(parent *Panel, text string, stylizer LayoutStylizer) *Label {
	label := parent.man.Value().Add().ToLabel()
	label.Init(text)
	label.layout.Stylizer = stylizer
	label.layout.SetPositioning(PositioningAbsolute)
	label.SetBaseline(rendering.FontBaselineCenter)
	label.SetWrap(false)
	label.SetTextOverflowEllipsis(true)
	label.SetBGColor(parent.Color())
	parent.AddChild(label.Base())
	return label
}

func (s *Select) Init(text string, options []SelectOption) {
	s.elmType = ElementTypeSelect
	data := &selectData{}
	data.text = text
	data.optionColor = selectListColor()
	data.textColor = selectTextColor()
	s.elmData = data
	p := s.Base().ToPanel()
	p.DontFitContent()
	man := s.man.Value()
	host := man.Host
	bg := controlTexture(host, assets.TextureSquare)
	p.Init(bg, ElementTypeSelect)
	p.SetColor(selectControlColor())
	p.SetBorderSize(1, 1, 1, 1)
	p.SetBorderStyle(BorderStyleSolid, BorderStyleSolid, BorderStyleSolid, BorderStyleSolid)
	p.SetBorderColor(selectBorderColor(), selectBorderColor(), selectBorderColor(), selectBorderColor())
	p.SetBorderRadius(4, 4, 4, 4)
	p.layout.SetPadding(10, 0, 10, 0)
	data.selected = -1
	data.label = newSelectLabel(p, text, SelectTextStylizer{BasicStylizer{weak.Make(p.Base())}})
	data.label.SetFontSize(14)
	data.label.SetColor(data.textColor)
	{
		// Create the list panel
		listPanel := man.Add()
		lp := listPanel.ToPanel()
		lp.Init(bg, ElementTypePanel)
		lp.SetColor(selectListColor())
		lp.SetBorderSize(1, 1, 1, 1)
		lp.SetBorderStyle(BorderStyleSolid, BorderStyleSolid, BorderStyleSolid, BorderStyleSolid)
		lp.SetBorderColor(selectBorderColor(), selectBorderColor(), selectBorderColor(), selectBorderColor())
		lp.SetBorderRadius(6, 6, 6, 6)
		lp.layout.SetPadding(selectPopupPadding, selectPopupPadding, selectPopupPadding, selectPopupPadding)
		lp.SetOverflow(OverflowHidden)
		lp.DontFitContent()
		lp.layout.SetZ(selectPopupZ)
		listPanel.layout.SetPositioning(PositioningAbsolute)
		data.list = lp
		listPanel.AddStateMissEvent(s.onMiss)

		// Only the rows scroll. The frame keeps its border and insets even
		// when a partially visible option passes the edge of the viewport.
		rows := man.Add().ToPanel()
		rows.Init(nil, ElementTypePanel)
		rows.DontFitContent()
		rows.layout.Stylizer = StretchCenterStylizer{BasicStylizer{weak.Make(listPanel)}}
		rows.SetOverflow(OverflowScroll)
		rows.SetScrollDirection(PanelScrollDirectionVertical)
		lp.AddChild(rows.Base())
		data.rows = rows
	}
	data.chevron = man.Add()
	data.chevron.ToImage().Init(selectChevron(host))
	data.chevron.layout.Stylizer = SelectChevronStylizer{BasicStylizer{weak.Make(p.Base())}}
	data.chevron.ToPanel().SetColor(selectChevronColor(data.textColor))
	data.chevron.layout.SetPositioning(PositioningAbsolute)
	p.AddChild(data.chevron)
	for _, option := range options {
		s.addOption(option.Name, option.Value, option.Disabled)
	}
	s.Base().AddEvent(EventTypeClick, s.onClick)
	s.Base().AddEvent(EventTypeEnter, s.onEnter)
	s.Base().AddEvent(EventTypeExit, s.onExit)
	s.Base().AddEvent(EventTypeDown, s.onDown)
	s.Base().AddEvent(EventTypeUp, s.onUp)
	s.entity.OnDeactivate.Add(s.collapse)
	s.collapse()
}

func (s *Select) AddOption(name, value string) {
	s.addOption(name, value, false)
}

func (s *Select) addOption(name, value string, disabled bool) {
	data := s.SelectData()
	man := s.man.Value()
	panel := man.Add()
	p := panel.ToPanel()
	p.Init(controlTexture(man.Host, assets.TextureSquare), ElementTypePanel)
	p.SetBorderRadius(3, 3, 3, 3)
	p.layout.Stylizer = SelectOptionStylizer{BasicStylizer{weak.Make(s.Base())}}
	p.DontFitContent()
	p.entity.SetName(name)
	panel.SetDisabled(disabled)
	check := man.Add().ToImage()
	check.Init(selectCheck(man.Host))
	check.layout.Stylizer = SelectCheckStylizer{BasicStylizer{weak.Make(panel)}}
	check.layout.SetPositioning(PositioningAbsolute)
	p.AddChild(check.Base())
	label := newSelectLabel(p, name, SelectOptionTextStylizer{BasicStylizer{weak.Make(panel)}})
	data.rows.AddChild(panel)
	index := len(data.options)
	data.options = append(data.options, SelectOption{
		Name: name, Value: value, Disabled: disabled, target: panel, label: label, check: check,
	})
	panel.AddEvent(EventTypeClick, func() {
		if !s.IsDisabled() && !disabled {
			s.PickOption(index)
		}
	})
	panel.AddEvent(EventTypeEnter, func() { s.applyOptionVisual(index, true) })
	panel.AddEvent(EventTypeExit, func() { s.applyOptionVisual(index, false) })
	s.applyOptionVisual(index, false)
}

func (s *Select) ClearOptions() {
	data := s.SelectData()
	s.collapse()
	for _, option := range data.options {
		data.rows.RemoveChild(option.target)
		s.Base().Host().DestroyEntity(option.target.Entity())
	}
	clear(data.options)
	data.options = data.options[:0]
	data.selected = -1
	data.label.SetText(data.text)
}

func (s *Select) PickOptionByLabelWithoutEvent(label string) {
	data := s.SelectData()
	for i := range data.options {
		if data.options[i].Value == label || data.options[i].Name == label {
			s.PickOptionWithoutEvent(i)
			break
		}
	}
}

func (s *Select) PickOptionByLabel(label string) {
	data := s.SelectData()
	for i := range data.options {
		if data.options[i].Value == label || data.options[i].Name == label {
			s.PickOption(i)
			break
		}
	}
}

func (s *Select) PickOptionWithoutEvent(index int) bool {
	s.collapse()
	data := s.SelectData()
	if index < -1 || index >= len(data.options) {
		return true
	}
	if data.selected != index {
		data.selected = index
		if index >= 0 {
			data.label.SetText(data.options[index].Name)
			s.refreshOptionVisuals()
			return true
		} else {
			data.label.SetText(data.text)
		}
		s.refreshOptionVisuals()
	}
	return false
}

func (s *Select) PickOption(index int) {
	if s.PickOptionWithoutEvent(index) {
		s.Base().ExecuteEvent(EventTypeChange)
		s.Base().ExecuteEvent(EventTypeSubmit)
	}
}

func (s *Select) Name() string {
	data := s.SelectData()
	if data.selected < 0 {
		return ""
	}
	return data.options[data.selected].Name
}

// IsOpen reports whether the option list is currently expanded (game code
// uses it to yield wheel/pointer gestures while the list is up).
func (s *Select) IsOpen() bool {
	return s.SelectData().isOpen
}

func (s *Select) Value() string {
	data := s.SelectData()
	if data.selected < 0 {
		return ""
	}
	return data.options[data.selected].Value
}

func (s *Select) SetColor(newColor matrix.Color) {
	s.Base().ToPanel().SetColor(newColor)
	s.SelectData().label.SetBGColor(newColor)
}

func (s *Select) SetOptionsColor(newColor matrix.Color) {
	data := s.SelectData()
	data.list.SetColor(newColor)
	data.customOptionsColor = true
	data.optionColor = newColor
	s.refreshOptionVisuals()
}

func (s *Select) SetTextColor(newColor matrix.Color) {
	data := s.SelectData()
	data.textColor = newColor
	data.label.SetColor(newColor)
	data.chevron.ToPanel().SetColor(selectChevronColor(newColor))
	s.refreshOptionVisuals()
}

func (s *Select) refreshOptionVisuals() {
	data := s.SelectData()
	for i := range data.options {
		s.applyOptionVisual(i, data.isOpen && data.options[i].target.flags.hovering())
	}
}

func (s *Select) applyOptionVisual(index int, hovered bool) {
	data := s.SelectData()
	if index < 0 || index >= len(data.options) {
		return
	}
	option := &data.options[index]
	bg, fg := data.optionColor, data.textColor
	selected := index == data.selected
	if selected {
		accent, ok := s.Base().ToPanel().AccentColor()
		if !ok {
			accent = matrix.ColorRGBInt(231, 180, 165)
			if selectLightSurface(bg) {
				accent = matrix.ColorRGBInt(141, 57, 41)
			}
		}
		bg = matrix.ColorMix(bg, accent, 0.10)
		fg = accent
	}
	if option.Disabled {
		fg = matrix.ColorMix(bg, fg, 0.48)
	} else if hovered {
		bg = matrix.ColorMix(bg, fg, 0.08)
	}
	option.target.ToPanel().SetColor(bg)
	option.label.SetFontFace(data.label.FontFace())
	option.label.SetFontSize(data.label.FontSize())
	option.label.SetColor(fg)
	option.label.SetBGColor(bg)
	option.check.Base().ToPanel().SetColor(fg)
	option.check.Base().SetVisibility(selected && data.isOpen)
}

func (s *Select) onClick() {
	if s.IsDisabled() {
		return
	}
	data := s.SelectData()
	if data.isOpen {
		s.collapse()
	} else {
		s.expand()
	}
}

func (s *Select) onEnter() {
	if s.IsDisabled() {
		return
	}
	panel := s.Base().ToPanel()
	panel.EnforceColor(selectControlHoverColor(panel.Color()))
	s.SelectData().label.SetBGColor(panel.Color())
}

func (s *Select) onExit() {
	if s.IsDisabled() {
		return
	}
	panel := s.Base().ToPanel()
	panel.UnEnforceColor()
	s.SelectData().label.SetBGColor(panel.Color())
}

func (s *Select) onDown() {
	if s.IsDisabled() {
		return
	}
	panel := s.Base().ToPanel()
	panel.EnforceColor(selectControlDownColor(panel.Color()))
	s.SelectData().label.SetBGColor(panel.Color())
}

func (s *Select) onUp() {
	if s.IsDisabled() {
		return
	}
	panel := s.Base().ToPanel()
	panel.UnEnforceColor()
	s.SelectData().label.SetBGColor(panel.Color())
}

// onMiss closes the open list when a press lands off it. The list watches
// the misses of presses while it is open (see expand).
func (s *Select) onMiss() {
	if s.IsDisabled() {
		return
	}
	data := s.SelectData()
	if data.isOpen {
		s.collapse()
	}
}

func (s *Select) expand() {
	if s.IsDisabled() || len(s.SelectData().options) == 0 {
		return
	}
	data := s.SelectData()
	// The detached popup must paint in the same ordered stream as a markup host.
	if s.Base().cssPaintOwner() != nil {
		data.list.EnableMarkupOrder()
	}
	// A standard HTML select can have dark text on a light surface.
	// Keep that contrast in its detached popup unless a palette was supplied.
	if !data.customOptionsColor {
		data.optionColor = selectListColor()
		if selectLightSurface(s.Base().ToPanel().Color()) {
			data.optionColor = matrix.ColorRGBInt(249, 248, 247)
		}
		data.list.SetColor(data.optionColor)
	}
	data.list.Base().Show()
	data.chevron.entity.Transform.SetRotation(matrix.NewVec3(0, 0, 180))
	data.chevron.paintChanged()
	data.isOpen = true
	data.list.Base().setMissWatch(missWatchOpen, true)
	s.refreshOptionVisuals()
	layout := &data.list.layout
	// World z stays in world space (expandedListWorldZ); the sort-key lift
	// happens separately in setListSortKeys — feeding expandedListZ here
	// put a 100000+ sort key into the list's world position and the UI
	// camera (far plane 250) frustum-clipped the whole list (the
	// debug-menu invisible-dropdown regression).
	layout.SetZ(s.expandedListWorldZ())
	s.updateExpandedTransform()
	s.setListSortKeys(true)
	// Resolve row positions and scroll limits before revealing the selected row.
	// This also gives glyphs their final width on the first frame.
	data.list.Base().Clean()
	row := s.rowHeight()
	visible := data.list.layout.ContentSize().Y()
	first := max(0, data.selected-int(visible/matrix.Float(row))/2)
	data.rows.SetScrollY(float32(first) * row)
}

// setListSortKeys lifts (expanded) or restores (collapsed) the sort keys of
// the expanded list and its text. Glyph draws share one batch with every
// other label in the frame and that batch paints at its lowest-depth draw's
// position (see Label.SetSortKey), so without a lift the labels of the
// controls underneath paint over the open list.
func (s *Select) setListSortKeys(expanded bool) {
	data := s.SelectData()
	z := float32(0)
	if expanded {
		z = s.expandedListZ()
	}
	data.list.SetSortKey(z)
	if bar := data.rows.PanelData().scrollBarY; bar != nil {
		bar.SetSortKey(z + 1)
	}
	for i := range data.options {
		opt := &data.options[i]
		opt.target.ToPanel().SetSortKey(z)
		// Glyph batches and checks must sort above their own row backgrounds.
		opt.label.SetSortKey(z + 1)
		opt.check.Base().ToPanel().SetSortKey(z + 1)
	}
}

// expandedListZ returns the SORT-KEY the expanded list and its options lift
// to. Sort keys live in the host's lift space (a markup page uses 0, the
// debug menu's window paints at shellSortKey+100…), so this may legitimately
// be 100000+ — it must NEVER reach layout.SetZ: layout z is a WORLD position
// and the UI camera's far plane sits at 250, so a sort-key-scale z here
// frustum-clips the list into invisibility (the debug-menu regression).
// World placement uses expandedListWorldZ instead.
func (s *Select) expandedListZ() float32 {
	pos := s.entity.Transform.WorldPosition()
	// A host that lifts its chrome with panel sort keys (the debug menu's
	// window paints at shellSortKey+100) would otherwise cover the expanded
	// list — the list must paint above its OWN control too, not just above
	// the sort-key-0 draws a markup page uses.
	return float32(max(selectPopupZ, pos.Z()+matrix.Float(s.layout.Z())+1, matrix.Float(s.Base().ToPanel().SortKey()+1)))
}

// expandedListWorldZ returns the WORLD-space z the expanded list floats at:
// above its own control (control world z + the control's layout z + 1), but
// clamped to the popup z floor so a markup-page select still pops. Kept
// well inside the UI camera's [0, farPlane] range — see expandedListZ for
// why the sort-key lift must not leak into this value.
func (s *Select) expandedListWorldZ() float32 {
	pos := s.entity.Transform.WorldPosition()
	return float32(max(selectPopupZ, pos.Z()+matrix.Float(s.layout.Z())+1))
}

func (s *Select) rowHeight() float32 {
	scale := s.Base().Host().UIScale()
	return max(26*scale, s.Caption().FontSize()+12*scale, float32(s.layout.PixelSize().Y()))
}

// Position the popup against the field, flipping above it when necessary.
// Keep the menu within the window even when its anchor is partially clipped.
func selectPopupBounds(x, y, width, height, menuHeight, winWidth, winHeight float32) (float32, float32, float32, float32) {
	width = min(width, winWidth)
	x = max(0, min(x, winWidth-width))
	below := y + height + selectPopupGap
	above := y - selectPopupGap
	if menuHeight > winHeight-below && above > winHeight-below {
		menuHeight = min(menuHeight, above)
		y = above - menuHeight
	} else {
		menuHeight = min(menuHeight, winHeight-below)
		y = below
	}
	return x, max(0, min(y, winHeight-menuHeight)), max(1, width), max(1, menuHeight)
}

// ScreenBounds returns the element's top-left screen position and size in window
// pixels, accounting for any CSS paint transforms on this element or its ancestors.
func (ui *UI) ScreenBounds() (x, y, width, height float32) {
	win := ui.Host().Window
	w, h := float32(win.GameWidth()), float32(win.GameHeight())
	size := ui.layout.PixelSize()
	pos := ui.entity.Transform.WorldPosition()
	cx, cy := pos.X(), pos.Y()
	if ui.cssPaintOwner() != nil {
		m := ui.paintBoxModel()
		cx, cy = m[12], m[13]
		size = matrix.Vec2{matrix.Abs(m[0]) + matrix.Abs(m[4]), matrix.Abs(m[1]) + matrix.Abs(m[5])}
	}
	return float32(cx + (matrix.Float(w)-size.X())*0.5), float32((matrix.Float(h)-size.Y())*0.5 - cy), float32(size.X()), float32(size.Y())
}

func (s *Select) updateExpandedTransform() {
	data := s.SelectData()
	layout := &data.list.layout
	win := s.Base().Host().Window
	w, h := float32(win.GameWidth()), float32(win.GameHeight())
	sx, sy, sw, sh := s.Base().ScreenBounds()
	menuHeight := s.rowHeight()*float32(min(len(data.options), selectMaxVisibleRows)) +
		float32(layout.Padding().Vertical()) + float32(layout.Border().Vertical())
	x, y, width, height := selectPopupBounds(sx, sy, sw, sh, menuHeight, w, h)
	layout.SetOffset(x, y)
	layout.Scale(width, height)
}

func (s *Select) collapse() {
	data := s.SelectData()
	data.isOpen = false
	data.list.Base().setMissWatch(missWatchOpen, false)
	s.refreshOptionVisuals()
	s.setListSortKeys(false)
	data.list.Base().Hide()
	data.chevron.entity.Transform.SetRotation(matrix.Vec3Zero())
	data.chevron.paintChanged()
}

func (s *Select) update(deltaTime float64) {
	defer tracing.NewFineRegion("Select.update").End()
	s.Base().ToPanel().update(deltaTime)
	data := s.SelectData()
	data.label.SetBGColor(s.Base().ToPanel().Color())
	if data.isOpen {
		s.updateExpandedTransform()
	}
}

func (s *Select) IsDisabled() bool {
	return s.Base().IsDisabled()
}

func (s *Select) SetDisabled(disabled bool) {
	s.Base().SetDisabled(disabled)
	if disabled {
		s.collapse()
		panel := s.Base().ToPanel()
		panel.UnEnforceColor()
		s.SelectData().label.SetBGColor(panel.Color())
	}
}

func selectLightSurface(c matrix.Color) bool {
	return 0.2126*c.R()+0.7152*c.G()+0.0722*c.B() > 0.5
}

func selectControlColor() matrix.Color { return matrix.ColorRGBInt(25, 25, 25) }
func selectListColor() matrix.Color    { return matrix.ColorRGBInt(38, 36, 35) }
func selectBorderColor() matrix.Color  { return matrix.ColorRGBInt(73, 70, 68) }
func selectTextColor() matrix.Color    { return matrix.ColorRGBInt(244, 244, 245) }

func selectChevronColor(text matrix.Color) matrix.Color {
	return text.ScaleWithoutAlpha(0.8)
}

func selectControlHoverColor(base matrix.Color) matrix.Color {
	hover := base.ScaleWithoutAlpha(1.2)
	hover.SetA(base.A())
	return hover
}

func selectControlDownColor(base matrix.Color) matrix.Color {
	down := base.ScaleWithoutAlpha(0.85)
	down.SetA(base.A())
	return down
}
