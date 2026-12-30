/******************************************************************************/
/* panel.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"cmp"
	"log/slog"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type PanelScrollDirection = int32
type BorderStyle = int32
type ContentFit = int32
type Overflow = int
type panelBits uint8
type LayoutMode = int
type FlexDirection = int
type FlexWrap = int
type FlexJustify = int
type FlexAlignContent = int

const (
	PanelScrollDirectionNone       = 0x00
	PanelScrollDirectionVertical   = 0x01
	PanelScrollDirectionHorizontal = 0x02
	PanelScrollDirectionBoth       = 0x03
)

const (
	BorderStyleNone = iota
	BorderStyleHidden
	BorderStyleDotted
	BorderStyleDashed
	BorderStyleSolid
	BorderStyleDouble
	BorderStyleGroove
	BorderStyleRidge
	BorderStyleInset
	BorderStyleOutset
)

const (
	ContentFitNone = iota
	ContentFitWidth
	ContentFitHeight
	ContentFitBoth
)

const (
	scrollBarWidth = 8
)

const (
	OverflowScroll = iota
	OverflowVisible
	OverflowHidden
)

const (
	LayoutModeFlow = LayoutMode(iota)
	LayoutModeGrid
	LayoutModeFlex
)

const (
	FlexDirectionRow = FlexDirection(iota)
	FlexDirectionRowReverse
	FlexDirectionColumn
	FlexDirectionColumnReverse
)

const (
	FlexWrapNoWrap = FlexWrap(iota)
	FlexWrapWrap
	FlexWrapWrapReverse
)

const (
	FlexJustifyStart = FlexJustify(iota)
	FlexJustifyEnd
	FlexJustifyCenter
	FlexJustifySpaceBetween
	FlexJustifySpaceAround
	FlexJustifySpaceEvenly
)

const (
	FlexAlignContentStart = FlexAlignContent(iota)
	FlexAlignContentEnd
	FlexAlignContentCenter
	FlexAlignContentStretch
	FlexAlignContentSpaceBetween
	FlexAlignContentSpaceAround
	FlexAlignContentSpaceEvenly
)

const (
	panelBitsIsScrolling panelBits = 1 << iota
	panelBitsIsDragging
	panelBitsIsFrozen
	panelBitsAllowDragScroll
	panelBitsAllowClickThrough
	panelBitsWasDirtied
	// panelBitsScrollWalks marks a panel whose content holds an element that
	// a scroll of the panel must walk to: one that the scroll must lay out,
	// or one whose manager must check hover again (see UI.markScrollWalks).
	// Layout sets and clears it. A scroll of a panel without it moves only
	// the panel's children (see Panel.scrollsAlone).
	panelBitsScrollWalks
)

var UIScrollSpeed float32 = 20

type requestScroll struct {
	to        float32
	requested bool
}

type panelData struct {
	retained         paintLink
	pendingStyle     pendingStyleCache
	customMaterial   bool
	cssViewport      bool
	cssGutter        float32
	cssTable         *tableLayoutState
	cssDisplay       CSSDisplay
	cssPaint         bool
	cssMarginAuto    [4]bool
	cssAllocatedSize matrix.Vec2 // assigned flex/table border box or containing grid area
	cssPreferredSize matrix.Vec2 // CSS border-box size before track or flex distribution
	paint            PaintHandle
	// paintPtr is the state paint refers to. Keeping it here lets the hot
	// paths (layout, hit tests) skip the manager's store, its lock and the
	// weak manager pointer. It is cleared when the handle is released.
	paintPtr     *paintState
	scrollGutter float32
	useBlending  bool
	sortKey      float32

	scrollBarX, scrollBarY    *Panel
	scrollBarsHidden          bool
	scrollAbsoluteChildren    bool
	laidOutAbsoluteChildren   bool
	scrollBarStart            float32
	scrollBarDrag             matrix.Vec2
	scroll, offset, maxScroll matrix.Vec2
	layoutScroll              matrix.Vec2
	scrollNode                *scrollNode // see scroll_nodes.go
	scrollDirection           PanelScrollDirection
	scrollEvent               events.Id
	borderStyle               [4]BorderStyle
	drawing                   rendering.Drawing
	transparentDrawing        rendering.Drawing
	fitContent                ContentFit
	gridColumns               int
	gridAutoFillMin           float32
	gridGap                   matrix.Vec2
	// Positive values are fixed pixel widths, negative values are fr units.
	gridTemplateColumns []float32
	gridAutoColumns     float32
	gridAutoRows        float32
	requestScrollX      requestScroll
	requestScrollY      requestScroll
	overflow            Overflow
	layoutMode          LayoutMode
	flexDirection       FlexDirection
	flexWrap            FlexWrap
	flexJustify         FlexJustify
	flexAlignItems      FlexAlign
	flexAlignContent    FlexAlignContent
	enforcedColorStack  []matrix.Color
	flags               panelBits
	minSize             matrix.Vec2
	maxSize             matrix.Vec2
	aspectRatio         float32
	usesBorderBox       bool
}

func (b panelBits) isScrolling() bool        { return b&panelBitsIsScrolling != 0 }
func (b panelBits) isDragging() bool         { return b&panelBitsIsDragging != 0 }
func (b panelBits) isFrozen() bool           { return b&panelBitsIsFrozen != 0 }
func (b panelBits) allowDragScroll() bool    { return b&panelBitsAllowDragScroll != 0 }
func (b panelBits) allowClickThrough() bool  { return b&panelBitsAllowClickThrough != 0 }
func (b panelBits) wasDirtied() bool         { return b&panelBitsWasDirtied != 0 }
func (b panelBits) scrollWalks() bool        { return b&panelBitsScrollWalks != 0 }
func (b *panelBits) setIsScrolling()         { *b |= panelBitsIsScrolling }
func (b *panelBits) setDragging()            { *b |= panelBitsIsDragging }
func (b *panelBits) setFrozen()              { *b |= panelBitsIsFrozen }
func (b *panelBits) setAllowDragScroll()     { *b |= panelBitsAllowDragScroll }
func (b *panelBits) setAllowClickThrough()   { *b |= panelBitsAllowClickThrough }
func (b *panelBits) setWasDirtied()          { *b |= panelBitsWasDirtied }
func (b *panelBits) setScrollWalks()         { *b |= panelBitsScrollWalks }
func (b *panelBits) resetIsScrolling()       { *b &= ^panelBitsIsScrolling }
func (b *panelBits) resetDragging()          { *b &= ^panelBitsIsDragging }
func (b *panelBits) resetFrozen()            { *b &= ^panelBitsIsFrozen }
func (b *panelBits) resetAllowDragScroll()   { *b &= ^panelBitsAllowDragScroll }
func (b *panelBits) resetAllowClickThrough() { *b &= ^panelBitsAllowClickThrough }
func (b *panelBits) resetWasDirtied()        { *b &= ^panelBitsWasDirtied }
func (b *panelBits) resetScrollWalks()       { *b &= ^panelBitsScrollWalks }

func (p *panelData) innerPanelData() *panelData { return p }
func (p *panelData) HasMinWidth() bool          { return p.minSize.X() >= 0 }
func (p *panelData) HasMaxWidth() bool          { return p.maxSize.X() >= 0 }
func (p *panelData) HasMinHeight() bool         { return p.minSize.Y() >= 0 }
func (p *panelData) HasMaxHeight() bool         { return p.maxSize.Y() >= 0 }

const scrollThumbThickness = 12

type Panel UI

func (u *UI) ToPanel() *Panel { return (*Panel)(u) }
func (p *Panel) Base() *UI    { return (*UI)(p) }

func (p *Panel) PanelData() *panelData { return p.elmData.innerPanelData() }

func (panel *Panel) Init(texture *rendering.Texture, elmType ElementType) {
	defer tracing.NewRegion("Panel.Init").End()
	var pd *panelData
	panel.elmType = elmType
	if panel.elmData == nil {
		panel.elmData = &panelData{}
	}
	pd = panel.elmData.innerPanelData()
	pd.minSize = matrix.NewVec2(-1, -1)
	pd.maxSize = matrix.NewVec2(-1, -1)
	pd.scrollEvent = 0
	pd.scrollDirection = PanelScrollDirectionNone
	pd.fitContent = ContentFitBoth
	pd.gridColumns = 0
	pd.gridAutoFillMin = 0
	pd.gridGap = matrix.Vec2Zero()
	pd.gridTemplateColumns = nil
	pd.gridAutoColumns = 0
	pd.gridAutoRows = 0
	pd.layoutMode = LayoutModeFlow
	pd.flexDirection = FlexDirectionRow
	pd.flexWrap = FlexWrapNoWrap
	pd.flexJustify = FlexJustifyStart
	pd.flexAlignItems = FlexAlignStretch
	pd.flexAlignContent = FlexAlignContentStretch
	pd.enforcedColorStack = make([]matrix.Color, 0)
	panel.postLayoutUpdate = panel.panelPostLayoutUpdate
	panel.render = panel.panelRender
	ts := matrix.Vec2Zero()
	if texture != nil {
		ts = texture.Size()
	}
	base := panel.Base()
	base.init(ts)
	panel.shaderData.FgColor = matrix.Color{1.0, 1.0, 1.0, 1.0}
	panel.entity.SetChildrenOrdered()
	panel.entity.OnDestroy.Add(func() {
		if man := panel.man.Value(); man != nil {
			man.paint.release(pd.paint)
		}
		pd.paintPtr = nil
	})
	if texture != nil {
		panel.ensureBGExists(texture)
	}
	panel.entity.OnActivate.Add(func() {
		panel.shaderData.Activate()
		base.activated(&pd.retained)
	})
	panel.entity.OnDeactivate.Add(func() {
		base.deactivated(&pd.retained)
		panel.shaderData.Deactivate()
	})
}

func (p *Panel) MaxScroll() matrix.Vec2  { return p.PanelData().maxScroll }
func (p *Panel) ScrollX() float32        { return float32(p.PanelData().scroll.X()) }
func (p *Panel) ScrollY() float32        { return float32(-p.PanelData().scroll.Y()) }
func (p *Panel) EnableDragScroll()       { p.PanelData().flags.setAllowDragScroll() }
func (p *Panel) DisableDragScroll()      { p.PanelData().flags.resetAllowDragScroll() }
func (p *Panel) GetMinSize() matrix.Vec2 { return p.PanelData().minSize }
func (p *Panel) GetMaxSize() matrix.Vec2 { return p.PanelData().maxSize }
func (p *Panel) SetMinWidth(w float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.minSize.X(), matrix.Float(w)) {
		return
	}
	pd.minSize.SetX(matrix.Float(w))
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) SetMaxWidth(w float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.maxSize.X(), matrix.Float(w)) {
		return
	}
	pd.maxSize.SetX(matrix.Float(w))
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) SetMinHeight(h float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.minSize.Y(), matrix.Float(h)) {
		return
	}
	pd.minSize.SetY(matrix.Float(h))
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) SetMaxHeight(h float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.maxSize.Y(), matrix.Float(h)) {
		return
	}
	pd.maxSize.SetY(matrix.Float(h))
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) GetAspectRatio() float32 { return p.PanelData().aspectRatio }
func (p *Panel) SetAspectRatio(r float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.aspectRatio, r) {
		return
	}
	pd.aspectRatio = r
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) GetUsesBorderBox() bool { return p.PanelData().usesBorderBox }
func (p *Panel) SetUsesBorderBox(v bool) {
	pd := p.PanelData()
	if pd.usesBorderBox == v {
		return
	}
	pd.usesBorderBox = v
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) DontFitContentWidth() {
	pd := p.PanelData()
	old := pd.fitContent
	switch pd.fitContent {
	case ContentFitBoth:
		pd.fitContent = ContentFitHeight
	case ContentFitWidth:
		pd.fitContent = ContentFitNone
	}
	if pd.fitContent != old {
		p.Base().SetDirty(DirtyTypeLayout)
	}
}

func (p *Panel) DontFitContentHeight() {
	pd := p.PanelData()
	old := pd.fitContent
	switch pd.fitContent {
	case ContentFitBoth:
		pd.fitContent = ContentFitWidth
	case ContentFitHeight:
		pd.fitContent = ContentFitNone
	}
	if pd.fitContent != old {
		p.Base().SetDirty(DirtyTypeLayout)
	}
}

func (p *Panel) DontFitContent() {
	pd := p.PanelData()
	if pd.fitContent == ContentFitNone {
		return
	}
	pd.fitContent = ContentFitNone
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) FittingContent() bool {
	return p.PanelData().fitContent != ContentFitNone
}

func (p *Panel) FittingContentWidth() bool {
	return (p.PanelData().fitContent & ContentFitWidth) != 0
}

func (p *Panel) FittingContentHeight() bool {
	return (p.PanelData().fitContent & ContentFitHeight) != 0
}

func (p *Panel) FitContentWidth() {
	pd := p.PanelData()
	old := pd.fitContent
	switch pd.fitContent {
	case ContentFitNone:
		pd.fitContent = ContentFitWidth
	case ContentFitHeight:
		pd.fitContent = ContentFitBoth
	}
	// Idempotent: this is an enable-setter that CSS re-applies on every layout
	// pass (height/width: fit-content). Dirtying unconditionally re-triggered
	// relayout every pass so Clean() never converged. Only dirty on a real
	// state change.
	if pd.fitContent == old {
		return
	}
	if p.dirtyType == DirtyTypeNone {
		p.Base().SetDirty(DirtyTypeLayout)
	} else {
		p.Base().SetDirty(DirtyTypeGenerated)
	}
}

func (p *Panel) FitContentHeight() {
	pd := p.PanelData()
	old := pd.fitContent
	switch pd.fitContent {
	case ContentFitNone:
		pd.fitContent = ContentFitHeight
	case ContentFitWidth:
		pd.fitContent = ContentFitBoth
	}
	if pd.fitContent == old {
		return
	}
	if p.dirtyType == DirtyTypeNone {
		p.Base().SetDirty(DirtyTypeLayout)
	} else {
		p.Base().SetDirty(DirtyTypeGenerated)
	}
}

func (p *Panel) FitContent() {
	pd := p.PanelData()
	if pd.fitContent == ContentFitBoth {
		return
	}
	pd.fitContent = ContentFitBoth
	if p.dirtyType == DirtyTypeNone {
		p.Base().SetDirty(DirtyTypeLayout)
	} else {
		p.Base().SetDirty(DirtyTypeGenerated)
	}
}

func (p *Panel) onScroll() {
	defer tracing.NewRegion("Panel.onScroll").End()
	pd := p.PanelData()
	host := p.Base().Host()
	mouse := &host.Window.Mouse
	delta := mouse.Scroll()
	scroll := pd.scroll
	base := p.Base()
	if g, ok := host.Window.Navigation.Take(base, pd.maxScroll != (matrix.Vec2{})); ok {
		pd.offset = pd.scroll
		delta = matrix.Vec2{-g.Pan[0], g.Pan[1]}
		if mouse.Scrolled() {
			delta.AddAssign(mouse.Scroll().Scale(matrix.Float(UIScrollSpeed)))
		}
	} else if !mouse.Scrolled() {
		if host.Window.Navigation.Mode != nil && !mouse.Held(hid.MouseButtonLeft) && !host.Window.Cursor.Held() {
			return
		}
		pos := base.cursorPos(&host.Window.Cursor)
		delta = pos.Subtract(p.downPos)
		delta[matrix.Vy] *= -1.0
	} else {
		pd.offset = pd.scroll
		delta.ScaleAssign(matrix.Float(UIScrollSpeed))
	}
	// If the panel can only scroll horizontally, use the Y scroll if there is no X
	if pd.scrollDirection == PanelScrollDirectionHorizontal {
		if matrix.ApproxTo(delta.X(), 0, matrix.Tiny) {
			delta.SetX(-delta.Y())
		}
	}
	if (pd.scrollDirection & PanelScrollDirectionHorizontal) != 0 {
		x := matrix.Clamp(delta.X()+pd.offset.X(), 0.0, pd.maxScroll.X())
		scroll.SetX(x)
	}
	if (pd.scrollDirection & PanelScrollDirectionVertical) != 0 {
		y := matrix.Clamp(delta.Y()+pd.offset.Y(), -pd.maxScroll.Y(), 0)
		scroll.SetY(y)
	}
	if !matrix.Vec2Approx(scroll, pd.scroll) {
		pd.scroll = scroll
		p.invalidateScroll()
		pd.flags.setIsScrolling()
	}
}

func (p *Panel) update(deltaTime float64) {
	defer tracing.NewFineRegion("Panel.update").End()
	base := p.Base()
	if !base.IsActive() {
		return
	}
	base.eventUpdates()
	base.Update(deltaTime)
	pd := p.PanelData()
	if base.Host().Window.Cursor.Released() || base.Host().Window.Cursor.Cancelled() {
		pd.scrollBarDrag = matrix.Vec2Zero()
		pd.scrollBarStart = -1
	}
	if pd.scrollBarX != nil || pd.scrollBarY != nil {
		man := p.man.Value()
		man.scrollMu.Lock()
		man.scrollPanels = append(man.scrollPanels, p)
		man.scrollMu.Unlock()
	}
	if !pd.flags.isFrozen() {
		if p.flags.isDown() && pd.flags.isDragging() {
			if pd.flags.allowClickThrough() {
				p.onScroll()
			}
		} else if pd.flags.isDragging() {
			pd.flags.resetDragging()
		} else {
			pd.flags.resetIsScrolling()
		}
	}
	if pd.flags.wasDirtied() {
		// Update shader visibility based on scissor clipping
		p.updateShaderVisibility()
		pd.flags.resetWasDirtied()
	}
}

type gridLayoutItem struct {
	ui      *UI
	row     int
	col     int
	rowSpan int
	colSpan int
}

// flowRow is one row of the native (non-HTML) flow layout. A row only
// remembers which children it spans, so laying out never allocates: when the
// row closes, place walks that span of children again.
type flowRow struct {
	first, end      int // span of the parent's children, [first, end)
	count           int // in-flow children in the span
	maxMarginTop    float32
	maxMarginBottom float32
	x               float32
	height          float32
}

// legacyFlowChild returns the UI that the native flow layout places for kid,
// or nil when kid is inactive, has no UI, or is positioned out of flow.
func legacyFlowChild(kid *engine.Entity) *UI {
	if !kid.IsActive() || kid.IsDestroyed() {
		return nil
	}
	kui := FirstOnEntity(kid)
	if kui == nil {
		slog.Error("No UI component on entity")
		return nil
	}
	switch kui.Layout().Positioning() {
	case PositioningRelative, PositioningStatic:
		return kui
	}
	return nil
}

// add appends the child at index to the row, or reports false when it does
// not fit in areaWidth. A row always accepts its first child.
func (r *flowRow) add(areaWidth float32, index int, e *UI) bool {
	eSize := e.Layout().PixelSize()
	w := eSize.Width() + e.layout.margin.Horizontal()
	if r.count > 0 && r.x+float32(w) > areaWidth {
		return false
	}
	if r.count == 0 {
		r.first = index
	}
	r.end = index + 1
	r.count++
	r.maxMarginTop = max(r.maxMarginTop, float32(e.layout.margin.Y()))
	r.maxMarginBottom = max(r.maxMarginBottom, float32(e.layout.margin.W()))
	r.x += float32(w)
	r.height = max(r.height, float32(eSize.Height()))
	return true
}

func (r *flowRow) Height() float32 {
	return r.height + r.maxMarginTop + r.maxMarginBottom
}

// place sets the row layout offset of each in-flow child in the row.
func (r *flowRow) place(children []*engine.Entity, offsetX, offsetY float32) {
	for _, kid := range children[r.first:r.end] {
		e := legacyFlowChild(kid)
		if e == nil {
			continue
		}
		layout := e.Layout()
		x := offsetX
		if layout.Positioning() == PositioningRelative {
			x += float32(layout.InnerOffset().Left())
		}
		x += float32(layout.margin.X())
		layout.SetRowLayoutOffset(matrix.NewVec2(x, offsetY+r.maxMarginTop))
		offsetX += float32(layout.PixelSize().Width() + layout.margin.X() + layout.margin.Z())
	}
}

// updateShaderVisibility activates or deactivates the panel's shader data based on
// whether the panel's world‑space rectangle intersects the current UI scissor.
// It does not deactivate the entity itself, preserving layout updates.
func (p *Panel) updateShaderVisibility() {
	// Ensure the entity is active; otherwise nothing to render.
	if !p.entity.IsActive() {
		return
	}
	// Retrieve the current scissor rectangle from the root UI.
	scissor := p.Base().selfScissor()
	// Compute the panel's world‑space bounds.
	pos := p.entity.Transform.WorldPosition()
	size := p.layout.PixelSize()
	half := size.Scale(0.5)
	left := pos.X() - half.X()
	right := pos.X() + half.X()
	bottom := pos.Y() - half.Y()
	top := pos.Y() + half.Y()
	// If the panel is completely outside the scissor, deactivate its shader data.
	if right < scissor.X() || left > scissor.Z() || top < scissor.Y() || bottom > scissor.W() {
		p.shaderData.Deactivate()
	} else {
		p.shaderData.Activate()
	}
}

func (p *Panel) boundsChildren(bounds *matrix.Vec2) {
	// defer tracing.NewFineRegion("Panel.boundsChildren").End()
	for _, kid := range p.entity.Children {
		kui := FirstOnEntity(kid)
		if kui.Layout().Positioning() == PositioningAbsolute {
			continue
		}
		var size matrix.Vec2
		if kui.elmType == ElementTypeLabel {
			size = kui.ToLabel().Measure()
			// Give a little margin for error on text
			size[matrix.Vx] += 0.1
		} else {
			size = kui.layout.PixelSize()
			kui.ToPanel().boundsChildren(bounds)
		}
		//pos := kid.Transform.Position()
		//r := pos.X() + size.X()
		//b := pos.Y() + size.Y()
		r := size.X()
		b := size.Y()
		*bounds = matrix.Vec2{max(bounds.X(), r), max(bounds.Y(), b)}
	}
}

// HTML and native flow place rows independently of scroll, so a scroll only
// moves the flow children (see Panel.scrollChildren). Other layout modes and
// specialized controls (notably virtual lists) can change content on scroll.
func (p *Panel) invalidateScroll() {
	if p.Base().IsType(ElementTypePanel) && (p.usesHTMLFlow() || p.usesNativeFlow()) {
		p.flags |= uiBitsScrollPending
		p.Base().noteChange()
	} else {
		p.Base().SetDirty(DirtyTypeLayout)
	}
}

// usesNativeFlow reports whether p places its children in native flow rows
// (see Panel.layoutFlowRows).
func (p *Panel) usesNativeFlow() bool {
	return p.CSSDisplay() == CSSDisplayLegacy && !p.IsFlex() && !p.IsGrid()
}

func (pd *panelData) resolveScroll() {
	if pd.requestScrollX.requested {
		x := matrix.Clamp(pd.requestScrollX.to, 0, float32(pd.maxScroll.X()))
		pd.scroll.SetX(x)
		pd.requestScrollX.requested = false
	}
	if pd.requestScrollY.requested {
		y := matrix.Clamp(-pd.requestScrollY.to, float32(-pd.maxScroll.Y()), 0)
		pd.scroll.SetY(y)
		pd.requestScrollY.requested = false
	}
}

// layoutFlowRows places in-flow children left to right, wrapping into rows
// that fit areaWidth. It returns the content height (in maxSize.Y) and the
// widest row.
func (p *Panel) layoutFlowRows(offsetStart matrix.Vec2, areaWidth float32) (maxSize matrix.Vec2, maxRowsX matrix.Float) {
	x := offsetStart.X() + p.layout.padding.Left() + p.layout.border.Left()
	top := p.layout.padding.Top() + p.layout.border.Top()
	y := offsetStart.Y() + top
	maxSize[matrix.Vy] = top
	children := p.entity.Children
	var row flowRow
	closeRow := func() {
		row.place(children, float32(x), float32(y))
		y += matrix.Float(row.Height())
		maxSize[matrix.Vy] += matrix.Float(row.Height())
		maxRowsX = max(maxRowsX, matrix.Float(row.x))
		row = flowRow{}
	}
	for i, kid := range children {
		kui := legacyFlowChild(kid)
		if kui == nil {
			continue
		}
		if !row.add(areaWidth, i, kui) {
			closeRow()
			row.add(areaWidth, i, kui)
		}
	}
	if row.count > 0 {
		closeRow()
	}
	return maxSize, maxRowsX
}

// layoutAbsoluteChildren offsets the content without feeding the scroll
// position back into its bounds. These children do not occupy a flow row.
func (p *Panel) layoutAbsoluteChildren(scroll matrix.Vec2) (bounds matrix.Vec2) {
	for _, child := range p.entity.Children {
		if child.IsDestroyed() {
			continue
		}
		u := FirstOnEntity(child)
		if u == nil || u.layout.Positioning() != PositioningAbsolute || p.isScrollBar(u) {
			continue
		}
		if !u.IsActive() {
			u.layout.SetRowLayoutOffset(matrix.Vec2{})
			continue
		}
		u.layout.SetRowLayoutOffset(scroll)
		// Use the same origin as anchorTopLeft, before scrolling.
		end := u.layout.Offset().Add(u.layout.PixelSize())
		inner := u.layout.InnerOffset()
		end[0] += p.layout.border.Left() + inner.Left()
		end[1] += p.layout.border.Top() - inner.Top()
		bounds = matrix.Vec2Max(bounds, end)
	}
	return bounds
}

func (p *Panel) panelPostLayoutUpdate() {
	defer tracing.NewFineRegion("Panel.panelPostLayoutUpdate").End()
	if !p.Base().IsActive() {
		return
	}
	if p.HasBackground() {
		p.shaderData.setSize2d(p.Base())
	}
	p.flags &^= uiBitsScrollPending
	if len(p.entity.Children) == 0 {
		return
	}
	pd := p.PanelData()
	pd.resolveScroll()
	wasAbsolute := pd.laidOutAbsoluteChildren
	pd.laidOutAbsoluteChildren = pd.scrollAbsoluteChildren && !pd.cssViewport &&
		pd.scrollDirection != PanelScrollDirectionNone && pd.fitContent == ContentFitNone &&
		p.Base().IsType(ElementTypePanel) && p.usesNativeFlow()
	if wasAbsolute && !pd.laidOutAbsoluteChildren {
		p.layoutAbsoluteChildren(matrix.Vec2{})
	}
	pd.layoutScroll = pd.scroll
	offsetStart := matrix.Vec2{-pd.scroll.X(), pd.scroll.Y()}
	ps := p.layout.PixelSize()
	maxSize := matrix.Vec2{}
	var preferredColumnHeight float32
	maxRowsX := matrix.Float(0)
	if p.IsGrid() && pd.gridColumns > 0 {
		maxSize = p.layoutGridChildren(pd, offsetStart, ps)
		maxRowsX = maxSize.X()
	} else if p.IsFlex() {
		maxSize, preferredColumnHeight = p.layoutFlexChildren(pd, offsetStart, ps)
		maxRowsX = maxSize.X()
	} else if pd.cssDisplay == CSSDisplayTable {
		maxSize = p.layoutTable(offsetStart)
		maxRowsX = maxSize.X()
	} else if pd.cssDisplay == CSSDisplayTableRow || pd.cssDisplay == CSSDisplayTableRowGroup {
		// The enclosing table computes row and column tracks together.
		return
	} else if p.usesHTMLFlow() {
		if w, ok := p.htmlAutoBlockWidth(); ok {
			p.layout.ScaleWidth(w)
		}
		maxSize = p.layoutHTMLChildren(offsetStart)
		maxRowsX = maxSize.X()
	} else {
		maxSize, maxRowsX = p.layoutFlowRows(offsetStart, float32(ps.X()))
	}
	bounds := matrix.Vec2{maxSize.X(), maxSize.Y()}
	if p.FittingContent() {
		if pd.cssDisplay == CSSDisplayLegacy {
			p.boundsChildren(&bounds)
		}
		w := bounds.X() + p.layout.padding.Horizontal() + p.layout.border.Horizontal()
		h := bounds.Y() + p.layout.padding.Bottom() + p.layout.border.Bottom()
		if p.IsFlex() && pd.cssDisplay != CSSDisplayLegacy {
			// Flex lines already include both container insets.
			w, h = bounds.X(), bounds.Y()
			if preferredColumnHeight > 0 {
				h = matrix.Float(preferredColumnHeight)
			}
		}
		intrinsicWidth := w
		if blockWidth, ok := p.htmlAutoBlockWidth(); ok {
			w = matrix.Float(blockWidth)
		}
		if pd.HasMinWidth() && w < pd.minSize.X() {
			w = pd.minSize.X()
		}
		if pd.HasMaxWidth() && w > pd.maxSize.X() {
			w = pd.maxSize.X()
		}
		if pd.HasMinHeight() && h < pd.minSize.Y() {
			h = pd.minSize.Y()
		}
		if pd.HasMaxHeight() && h > pd.maxSize.Y() {
			h = pd.maxSize.Y()
		}
		// Clamp in-flow fit-content boxes to break sizing cycles with
		// percentage children. An out-of-flow CSS box doesn't size its
		// parent. Its measured content (e.g. an unbreakable line) can be
		// wider than the anchor, subject to the explicit limits above.
		pos := p.layout.Positioning()
		outOfFlow := pd.cssDisplay != CSSDisplayLegacy && (pos == PositioningAbsolute || pos == PositioningFixed)
		if !p.entity.IsRoot() && !outOfFlow {
			if pu := FirstOnEntity(p.entity.Parent); pu != nil && !pu.IsType(ElementTypeLabel) {
				pl := pu.Layout()
				ps := pl.PixelSize()
				availW := ps.X() - pl.Padding().Horizontal() - pl.Border().Horizontal()
				availH := ps.Y() - pl.Padding().Vertical() - pl.Border().Vertical()
				// A fit-content element must not grow past a container with a
				// DEFINITE size (the container scrolls, or the window resizes).
				// But when the parent is itself fit-content, its "available"
				// height is derived from its children (stale during a pass), so
				// clamping to it creates a circular dependency that collapses
				// nested fit-content panels to a fixed point of the wrong size.
				// In that case the parent's size is content-derived and will
				// grow to fit this child on the next convergence pass.
				parentFitsHeight := pu.ToPanel().FittingContentHeight()
				parentFitsWidth := pu.ToPanel().FittingContentWidth()
				// Native stretch layouts fill their parent on the cross axis.
				// In CSS, align-items stretches only the container's children.
				stretch := pd.cssDisplay == CSSDisplayLegacy && p.IsFlex() && pd.flexAlignItems == FlexAlignStretch
				colCross := pd.flexDirection == FlexDirectionColumn || pd.flexDirection == FlexDirectionColumnReverse
				switch {
				case stretch && colCross && availW > 0 && !(pd.HasMinWidth() && pd.minSize.X() > availW):
					w = availW // cross = width: fill definitely
				case pd.cssDisplay != CSSDisplayTable && !parentFitsWidth && availW > 0 && w > availW && !(pd.HasMinWidth() && pd.minSize.X() > availW):
					w = availW // clamp to container
				}
				switch {
				case stretch && !colCross && availH > 0 && !(pd.HasMinHeight() && pd.minSize.Y() > availH):
					h = availH // cross = height: fill definitely
				case (pd.cssDisplay == CSSDisplayLegacy || pu.ToPanel().IsFlex()) && !parentFitsHeight && availH > 0 && h > availH && !(pd.HasMinHeight() && pd.minSize.Y() > availH):
					h = availH // clamp to container
				}
			}
		}
		if pd.cssDisplay != CSSDisplayLegacy {
			used := p.cssUsedSize()
			if p.FittingContentWidth() {
				pd.cssPreferredSize.SetX(max(1, intrinsicWidth))
				if used.X() > 0 {
					w = used.X()
				}
			}
			if p.FittingContentHeight() {
				pd.cssPreferredSize.SetY(max(1, h))
				if used.Y() > 0 {
					h = used.Y()
				}
			}
		}
		switch pd.fitContent {
		case ContentFitWidth:
			p.layout.ScaleWidth(float32(max(1, w)))
		case ContentFitHeight:
			p.layout.ScaleHeight(float32(max(1, h)))
		case ContentFitBoth:
			p.layout.Scale(float32(max(1, w)), float32(max(1, h)))
		}
	} else {
		bounds.SetX(maxRowsX)
		if pd.laidOutAbsoluteChildren {
			bounds = matrix.Vec2Max(bounds, p.layoutAbsoluteChildren(offsetStart))
		}
	}
	if pd.cssViewport {
		gutter := float32(0)
		if !pd.scrollBarsHidden && bounds.Y()+p.layout.padding.Bottom() > ps.Y()+fractionOfPixel {
			gutter = 15
		}
		if gutter != pd.cssGutter {
			pd.cssGutter = gutter
			p.Base().SetDirty(DirtyTypeLayout)
		}
	}
	ws := p.layout.PixelSize()
	yScroll := bounds.Y() - ws.Y()
	if pd.cssViewport {
		yScroll += p.layout.padding.Bottom()
	}
	if pd.scrollBarX != nil {
		yScroll += scrollBarWidth
	}
	pd.maxScroll = matrix.NewVec2(max(0, bounds.X()-ws.X()), max(0.0, yScroll))
	if pd.cssViewport || wasAbsolute || pd.laidOutAbsoluteChildren {
		placed := pd.scroll
		pd.scroll.SetX(min(pd.scroll.X(), pd.maxScroll.X()))
		pd.scroll.SetY(max(pd.scroll.Y(), -pd.maxScroll.Y()))
		if !matrix.Vec2Approx(placed, pd.scroll) {
			// The children were placed at the old scroll above.
			if wasAbsolute || pd.laidOutAbsoluteChildren {
				p.Base().SetDirty(DirtyTypeLayout)
			} else {
				p.invalidateScroll()
			}
		}
	}
	if pd.cssViewport {
		p.syncScrollEvent(pd)
	}
}

func (p *Panel) panelRender() {
	pd := p.PanelData()
	//p.Base().render() ---v
	p.Base().ExecuteEvent(EventTypeRender)
	if pd.drawing.IsValid() {
		p.shaderData.setSize2d(p.Base())
	}
	pd.requestScrollX.requested = false
	pd.requestScrollY.requested = false
}

func (p *Panel) AddChild(target *UI) {
	if target.entity.Parent == &p.entity {
		return
	}
	if target.entity.Parent != nil {
		FirstPanelOnEntity(target.entity.Parent).RemoveChild(target)
	}
	target.Entity().SetParent(&p.entity)
	p.Base().SetDirty(DirtyTypeGenerated)
	p.Base().paintStructureChanged()
}

func (p *Panel) InsertChild(target *UI, idx int) {
	p.AddChild(target)
	children := p.entity.Children
	old := slices.Index(children, target.Entity())
	idx = max(0, min(len(children)-1, idx))
	if old < 0 || old == idx {
		return
	}
	if old > idx {
		copy(children[idx+1:old+1], children[idx:old])
	} else {
		copy(children[old:idx], children[old+1:idx+1])
	}
	children[idx] = target.Entity()
	p.Base().SetDirty(DirtyTypeGenerated)
	p.Base().paintStructureChanged()
}

func (p *Panel) RemoveChild(target *UI) {
	if p.PanelData().laidOutAbsoluteChildren && target.layout.Positioning() == PositioningAbsolute {
		target.layout.SetRowLayoutOffset(matrix.Vec2{})
	}
	target.Entity().SetParent(nil)
	target.setScissor(matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax})
	p.Base().SetDirty(DirtyTypeGenerated)
	target.SetDirty(DirtyTypeGenerated)
	p.Base().paintStructureChanged()
}

func (p *Panel) Child(index int) *UI {
	return FirstOnEntity(p.entity.Children[index])
}

func (p *Panel) recreateDrawing() {
	p.Base().paintChanged()
	p.shaderData.Destroy()
	proxy := *p.shaderData
	proxy.CancelDestroy()
	p.shaderData = &ShaderData{}
	*p.shaderData = proxy
	p.PanelData().drawing.ShaderData = p.shaderData
	p.PanelData().transparentDrawing.ShaderData = p.shaderData
}

func (p *Panel) EnforceColor(color matrix.Color) {
	pd := p.PanelData()
	pd.enforcedColorStack = append(pd.enforcedColorStack, p.shaderData.FgColor)
	p.setColorInternal(color)
}

func (p *Panel) UnEnforceColor() {
	if !p.HasEnforcedColor() {
		return
	}
	pd := p.PanelData()
	last := len(pd.enforcedColorStack) - 1
	p.setColorInternal(pd.enforcedColorStack[last])
	pd.enforcedColorStack = pd.enforcedColorStack[:last]
}

func (p *Panel) Color() matrix.Color { return p.shaderData.FgColor }

// CalculatedBGColor returns this panel's opaque "used" background color: its own
// fill (which may be partially or fully transparent) alpha-composited over its
// parent's calculated background, recursively up to the manager's opaque root
// backdrop. This is the actual color a child element or its text visually sits
// on. The font renderer uses it as the glyph-edge blend target so anti-aliasing
// produces no halo, regardless of how transparent the intervening panels are.
//
// It is computed live by walking ancestors (cheap: tree depth is small and this
// only runs while the UI is dirty/cleaning). The result is opaque whenever the
// root backdrop is opaque (the default), which is why text composited onto it
// can be rendered fully opaque and halo-free.
func (p *Panel) CalculatedBGColor() matrix.Color {
	return matrix.ColorOver(p.ownCalculatedFill(), p.parentCalculatedBG())
}

// ownCalculatedFill is this panel's contribution to the calculated color chain:
// its fill color when it actually paints a background, otherwise fully
// transparent so the parent's background shows through. A plain container that
// paints nothing still carries a default opaque-white shaderData.FgColor; using
// that directly would make text on transparent containers blend toward (and box
// itself in) white. Background()==nil (no valid drawing) means "paints nothing".
func (p *Panel) ownCalculatedFill() matrix.Color {
	c := p.shaderData.FgColor
	if !p.PanelData().drawing.IsValid() {
		c.SetA(0)
	}
	return c
}

// parentCalculatedBG returns the opaque calculated background that this panel is
// painted on top of: the nearest ancestor panel's CalculatedBGColor, or the
// manager's root backdrop when there is no ancestor panel.
func (p *Panel) parentCalculatedBG() matrix.Color {
	if pe := p.entity.Parent; pe != nil {
		if pp := FirstPanelOnEntity(pe); pp != nil {
			return pp.CalculatedBGColor()
		}
	}
	if m := p.man.Value(); m != nil {
		return m.RootBackgroundColor()
	}
	return matrix.ColorBlack()
}

func (p *Panel) SetColor(bgColor matrix.Color) {
	if p.HasEnforcedColor() {
		p.PanelData().enforcedColorStack[0] = bgColor
		return
	}
	p.setColorInternal(bgColor)
}

func (p *Panel) SetScrollX(value float32) {
	pd := p.PanelData()
	pd.requestScrollX.to = value
	pd.requestScrollX.requested = true
	p.invalidateScroll()
}

func (p *Panel) SetScrollY(value float32) {
	pd := p.PanelData()
	pd.requestScrollY.to = value
	pd.requestScrollY.requested = true
	p.invalidateScroll()
}

func (p *Panel) ScrollToChild(child *UI) {
	pps := p.Base().Layout().PixelSize()
	cps := child.layout.PixelSize()
	y := child.entity.Transform.Position().Y()
	parent := child.entity.Parent
	for parent != &p.entity {
		y += parent.Transform.Position().Y()
		parent = parent.Parent
		if parent == nil {
			slog.Error("invalid child supplied to ScrollToChild, it is not a child or grandchild")
			return
		}
	}
	top := pps.Y()*0.5 - cps.Y()*0.5 - y
	bottom := -(pps.Y()*0.5 - cps.Y()*0.5) - y
	if top < 0 {
		p.SetScrollY(p.ScrollY() + float32(top))
	} else if bottom >= 0 {
		p.SetScrollY(p.ScrollY() + float32(bottom))
	}
}

func (p *Panel) ResetScroll() {
	pd := p.PanelData()
	if pd.scroll != (matrix.Vec2{}) {
		pd.scroll = matrix.Vec2Zero()
		p.invalidateScroll()
	}
}

func (p *Panel) ensureBGExists(tex *rendering.Texture) {
	pd := p.PanelData()
	host := p.Base().Host()
	if !host.HasRenderer() {
		return
	}
	if !pd.drawing.IsValid() {
		defer tracing.NewRegion("Panel.ensureBGExists").End()
		if tex == nil {
			tex, _ = host.TextureCache().Texture(
				assets.TextureSquare, textures.TextureFilterLinear)
		}
		if tex == nil {
			return
		}
		tex.MipLevels = 1
		material, err := host.MaterialCache().Material(assets.MaterialDefinitionUI)
		if err != nil {
			slog.Error("failed to load the ui material for panel", "error", err)
			return
		}
		p.shaderData.BorderLen = matrix.Vec2{8.0, 8.0}
		p.shaderData.UVs = matrix.Vec4{0.0, 0.0, 1.0, 1.0}
		p.shaderData.Size2D = matrix.NewVec4(0.0, 0.0, tex.Width, tex.Height)
		p.textureSize = tex.Size()
		p.shaderData.resetSize2D(p.Base())
		material = material.CreateInstance([]*rendering.Texture{tex})
		pd.drawing = rendering.Drawing{
			Material:   material,
			Mesh:       rendering.NewMeshQuad(host.MeshCache()),
			ShaderData: p.shaderData,
			Transform:  &p.entity.Transform,
			Layer:      rendering.RenderLayerUI,
			ViewCuller: &host.Cameras.UI,
		}
		host.Drawings.AddDrawing(pd.drawing)
		p.Base().paintChanged()
	} else if tex != nil {
		p.SetBackground(tex)
		p.textureSize = tex.Size()
		p.shaderData.setSize2d(p.Base())
	}
	// TODO:  Allow this to be overridable for transparent overlays?
	// Panels that have a background shouldn't be click-through-able (probably)
	if !pd.flags.allowClickThrough() {
		if !p.Base().hasEvent(EventTypeDown) {
			p.Base().AddEvent(EventTypeDown, func() { /* Do nothing, but block things */ })
		}
		if !p.Base().hasEvent(EventTypeUp) {
			p.Base().AddEvent(EventTypeUp, func() { /* Do nothing, but block things */ })
		}
		if !p.Base().hasEvent(EventTypeRightDown) {
			p.Base().AddEvent(EventTypeRightDown, func() { /* Do nothing, but block things */ })
		}
		if !p.Base().hasEvent(EventTypeRightUp) {
			p.Base().AddEvent(EventTypeRightUp, func() { /* Do nothing, but block things */ })
		}
	}
}

func (p *Panel) HasBackground() bool { return p.PanelData().drawing.IsValid() }

func (p *Panel) Background() *rendering.Texture {
	pd := p.PanelData()
	if pd.drawing.IsValid() {
		return pd.drawing.Material.Textures[0]
	}
	return nil
}

func (p *Panel) SetMaterial(mat *rendering.Material) {
	defer tracing.NewRegion("Panel.SetMaterial").End()
	pd := p.PanelData()
	if !pd.drawing.IsValid() {
		p.ensureBGExists(nil)
	}
	if !pd.drawing.IsValid() {
		return
	}
	pd.customMaterial = true
	p.Base().paintChanged()
	p.shaderData.SetUIPaintReplaced(false)
	textures := pd.drawing.Material.Textures
	pd.drawing.Material = mat.SelectRoot().CreateInstance(textures)
	p.ensureBGExists(textures[0])
}

func (p *Panel) SetBackground(tex *rendering.Texture) {
	defer tracing.NewRegion("Panel.SetBackground").End()
	pd := p.PanelData()
	if pd.drawing.IsValid() {
		p.recreateDrawing()
		t := []*rendering.Texture{tex}
		// TODO:  Should this setting of mips be here?
		if tex == nil {
			return
		}
		tex.MipLevels = 1
		p.textureSize = matrix.NewVec2(float32(tex.Width), float32(tex.Height))
		p.shaderData.resetSize2D(p.Base())
		pd.drawing.Material = pd.drawing.Material.SelectRoot().CreateInstance(t)
		host := p.Base().Host()
		host.Drawings.AddDrawing(pd.drawing)
		if pd.transparentDrawing.Material != nil {
			pd.transparentDrawing.Material = pd.transparentDrawing.Material.SelectRoot().CreateInstance(t)
			host.Drawings.AddDrawing(pd.transparentDrawing)
		}
	} else {
		p.ensureBGExists(tex)
	}
}

func (p *Panel) RemoveBackground() {
	p.recreateDrawing()
}

func (p *Panel) IsScrolling() bool {
	return p.PanelData().flags.isScrolling()
}

func (p *Panel) Freeze() {
	p.PanelData().flags.setFrozen()
}

func (p *Panel) UnFreeze() {
	p.PanelData().flags.resetFrozen()
}

func (p *Panel) IsFrozen() bool {
	return p.PanelData().flags.isFrozen()
}

func (p *Panel) syncScrollEvent(pd *panelData) {
	enabled := pd.scrollDirection != PanelScrollDirectionNone
	if pd.cssViewport {
		enabled = pd.scrollDirection&PanelScrollDirectionVertical != 0 && pd.maxScroll.Y() > fractionOfPixel ||
			pd.scrollDirection&PanelScrollDirectionHorizontal != 0 && pd.maxScroll.X() > fractionOfPixel
	}
	if enabled && pd.scrollEvent == 0 {
		pd.scrollEvent = p.Base().AddEvent(EventTypeScroll, p.onScroll)
	} else if !enabled && pd.scrollEvent != 0 {
		p.Base().RemoveEvent(EventTypeScroll, pd.scrollEvent)
		pd.scrollEvent = 0
	}
}

// SetScrollAbsoluteChildren includes absolutely positioned children in
// the scroll range of a fixed-size native flow panel. By default they stay
// pinned. Fixed children and scroll bars always stay pinned.
func (p *Panel) SetScrollAbsoluteChildren(enabled bool) {
	pd := p.PanelData()
	if pd.scrollAbsoluteChildren != enabled {
		pd.scrollAbsoluteChildren = enabled
		p.Base().SetDirty(DirtyTypeLayout)
	}
}

func (p *Panel) SetScrollDirection(direction PanelScrollDirection) {
	pd := p.PanelData()
	if pd.scrollDirection == direction {
		return
	}
	pd.scrollDirection = direction
	p.Base().SetDirty(DirtyTypeLayout)
	p.syncScrollEvent(pd)
	if pd.scrollBarX == nil && (pd.scrollDirection&PanelScrollDirectionHorizontal) != 0 {
		pd.scrollBarX = p.createScrollBar()
		p.AddChild((*UI)(pd.scrollBarX))
	}
	if pd.scrollBarY == nil && (pd.scrollDirection&PanelScrollDirectionVertical) != 0 {
		pd.scrollBarY = p.createScrollBar()
		p.AddChild((*UI)(pd.scrollBarY))
	}
}

func (p *Panel) SetFlowLayout() {
	pd := p.PanelData()
	if pd.layoutMode == LayoutModeFlow {
		return
	}
	pd.layoutMode = LayoutModeFlow
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) ClearLayoutStyles() {
	pd := p.PanelData()
	pd.layoutMode = LayoutModeFlow
	pd.gridColumns = 0
	pd.gridAutoFillMin = 0
	pd.gridGap = matrix.Vec2Zero()
	pd.gridTemplateColumns = nil
	pd.gridAutoColumns = 0
	pd.gridAutoRows = 0
	pd.flexDirection = FlexDirectionRow
	pd.flexWrap = FlexWrapNoWrap
	pd.flexJustify = FlexJustifyStart
	pd.flexAlignItems = FlexAlignStretch
	pd.flexAlignContent = FlexAlignContentStretch
	pd.minSize = matrix.NewVec2(-1, -1)
	pd.maxSize = matrix.NewVec2(-1, -1)
	pd.aspectRatio = 0
	pd.usesBorderBox = false
	pd.fitContent = ContentFitBoth
	pd.cssAllocatedSize = matrix.Vec2{}
	pd.cssPreferredSize = matrix.Vec2{}
	pd.cssMarginAuto = [4]bool{}
	p.layout.ClearStyles()
	p.shaderData.BorderSize = p.layout.Border()
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) IsGrid() bool {
	return p.PanelData().layoutMode == LayoutModeGrid && p.GridColumns() > 0
}

func (p *Panel) IsFlex() bool { return p.PanelData().layoutMode == LayoutModeFlex }

func (p *Panel) GridColumns() int { return p.PanelData().gridColumns }

func (p *Panel) GridGap() matrix.Vec2 { return p.PanelData().gridGap }

// GridCellWidth returns the computed width of a single grid column (based on current
// panel dimensions, column count, and gap). Used by CSS width % processing so
// children (e.g. div{width:100%}) fit their grid cell instead of full parent.
func (p *Panel) GridCellWidth() float32 {
	pd := p.PanelData()
	if !p.IsGrid() || pd.gridColumns <= 0 {
		return float32(p.layout.PixelSize().X())
	}
	ps := p.layout.PixelSize()
	innerW := ps.X() - p.layout.padding.Horizontal() - p.layout.border.Horizontal()
	gapX := pd.gridGap.X()
	if gapX < 0 {
		gapX = 0
	}
	colW := float32(innerW-matrix.Float(pd.gridColumns-1)*gapX) / float32(pd.gridColumns)
	if len(pd.gridTemplateColumns) == pd.gridColumns {
		widths := p.computeGridColumnWidths(float32(innerW), float32(gapX))
		if len(widths) > 0 {
			sum := float32(0)
			for i := range widths {
				sum += widths[i]
			}
			colW = sum / float32(len(widths))
		}
	}
	if colW < 1 {
		colW = 1
	}
	return colW
}

// SetGrid enables CSS Grid-like layout with the given number of columns.
// Children will be placed in row-major order into the grid cells.
// Column widths are computed by dividing available width by columns (accounting for gaps).
// Use SetGridGap to control spacing between items. This works with the existing
// fit content and scrolling systems.
func (p *Panel) SetGrid(columns int) {
	pd := p.PanelData()
	if columns <= 0 {
		columns = 3
		if pd.cssPaint {
			// With no explicit tracks, grid-auto-flow:row starts in one column.
			columns = 1
		}
	}
	if pd.layoutMode == LayoutModeGrid && pd.gridColumns == columns && pd.gridAutoFillMin == 0 {
		return
	}
	pd.gridAutoFillMin = 0
	pd.layoutMode = LayoutModeGrid
	pd.gridColumns = columns
	if len(pd.gridTemplateColumns) != columns {
		pd.gridTemplateColumns = nil
	}
	if !pd.cssPaint && pd.gridGap.X() == 0 && pd.gridGap.Y() == 0 {
		pd.gridGap = matrix.NewVec2(8, 8)
	}
	p.Base().SetDirty(DirtyTypeLayout)
}

// SetGridAutoFill repeats equal fractional columns with a minimum pixel width.
func (p *Panel) SetGridAutoFill(minimum float32) {
	pd := p.PanelData()
	minimum = max(1, minimum)
	if pd.layoutMode == LayoutModeGrid && pd.gridAutoFillMin == minimum {
		return
	}
	pd.layoutMode = LayoutModeGrid
	pd.gridAutoFillMin = minimum
	pd.gridColumns = 1
	pd.gridTemplateColumns = nil
	p.Base().SetDirty(DirtyTypeLayout)
}

// SetGridTemplateColumns configures explicit grid column widths.
// Positive values are fixed pixels, negative values are fr units.
func (p *Panel) SetGridTemplateColumns(columns []float32) {
	pd := p.PanelData()
	if pd.gridAutoFillMin > 0 {
		pd.gridAutoFillMin = 0
		pd.gridColumns = 1
		p.Base().SetDirty(DirtyTypeLayout)
	}
	if len(columns) == 0 {
		if len(pd.gridTemplateColumns) == 0 {
			return
		}
		pd.gridTemplateColumns = nil
		p.Base().SetDirty(DirtyTypeLayout)
		return
	}
	if pd.layoutMode == LayoutModeGrid && pd.gridColumns == len(columns) &&
		slices.Equal(pd.gridTemplateColumns, columns) {
		return
	}
	pd.gridTemplateColumns = append(pd.gridTemplateColumns[:0], columns...)
	pd.layoutMode = LayoutModeGrid
	pd.gridColumns = len(columns)
	if !pd.cssPaint && pd.gridGap.X() == 0 && pd.gridGap.Y() == 0 {
		pd.gridGap = matrix.NewVec2(8, 8)
	}
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetGridAutoColumns(width float32) {
	if width < 0 {
		width = 0
	}
	pd := p.PanelData()
	if matrix.Approx(pd.gridAutoColumns, width) {
		return
	}
	pd.gridAutoColumns = width
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetGridAutoRows(height float32) {
	if height < 0 {
		height = 0
	}
	pd := p.PanelData()
	if matrix.Approx(pd.gridAutoRows, height) {
		return
	}
	pd.gridAutoRows = height
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetGridGap(x, y float32) {
	pd := p.PanelData()
	if matrix.Approx(pd.gridGap.X(), matrix.Float(x)) && matrix.Approx(pd.gridGap.Y(), matrix.Float(y)) {
		return
	}
	pd.gridGap.SetX(matrix.Float(x))
	pd.gridGap.SetY(matrix.Float(y))
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlex() {
	pd := p.PanelData()
	if pd.layoutMode == LayoutModeFlex {
		return
	}
	pd.layoutMode = LayoutModeFlex
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlexDirection(direction FlexDirection) {
	pd := p.PanelData()
	if pd.flexDirection == direction {
		return
	}
	pd.flexDirection = direction
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlexWrap(wrap FlexWrap) {
	pd := p.PanelData()
	if pd.flexWrap == wrap {
		return
	}
	pd.flexWrap = wrap
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlexJustify(justify FlexJustify) {
	pd := p.PanelData()
	if pd.flexJustify == justify {
		return
	}
	pd.flexJustify = justify
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlexAlignItems(align FlexAlign) {
	if align == FlexAlignAuto {
		align = FlexAlignStretch
	}
	pd := p.PanelData()
	if pd.flexAlignItems == align {
		return
	}
	pd.flexAlignItems = align
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) SetFlexAlignContent(align FlexAlignContent) {
	pd := p.PanelData()
	if pd.flexAlignContent == align {
		return
	}
	pd.flexAlignContent = align
	p.Base().SetDirty(DirtyTypeLayout)
}

type flexLayoutItem struct {
	ui        *UI
	order     int
	baseMain  float32
	finalMain float32
	cross     float32
	margin    matrix.Vec4
	auto      [4]bool
}

type flexLayoutLine struct {
	items []*flexLayoutItem
	main  float32
	cross float32
}

// flexScratch is the reusable working memory for laying out one flex
// container. Containers lay out on several workers at once, so each layout
// borrows its own and returns it when the container is done.
type flexScratch struct {
	items   []flexLayoutItem  // item storage
	ordered []*flexLayoutItem // items in layout order; lines are runs of it
	lines   []flexLayoutLine
}

var flexScratches scratchList[flexScratch]

func (s *flexScratch) release() {
	clear(s.items)
	clear(s.ordered)
	clear(s.lines)
	s.items, s.ordered, s.lines = s.items[:0], s.ordered[:0], s.lines[:0]
	flexScratches.put(s)
}

func flexItemSize(kui *UI) matrix.Vec2 {
	if kui.elmType == ElementTypeLabel {
		size := kui.ToLabel().Measure()
		size[matrix.Vx] += 0.1
		return size
	}
	return kui.Layout().PixelSize()
}

func flexMainSize(size matrix.Vec2, row bool) float32 {
	if row {
		return float32(size.X())
	}
	return float32(size.Y())
}

func flexCrossSize(size matrix.Vec2, row bool) float32 {
	if row {
		return float32(size.Y())
	}
	return float32(size.X())
}

func flexMainMargin(margin matrix.Vec4, row bool) float32 {
	if row {
		return float32(margin.Horizontal())
	}
	return float32(margin.Vertical())
}

func flexCrossMargin(margin matrix.Vec4, row bool) float32 {
	if row {
		return float32(margin.Vertical())
	}
	return float32(margin.Horizontal())
}

func flexSetMainSize(kui *UI, row bool, size float32) {
	if !kui.IsType(ElementTypeLabel) && kui.ToPanel().CSSDisplay() != CSSDisplayLegacy {
		s := kui.Layout().PixelSize()
		if row {
			s.SetX(matrix.Float(max(1, size)))
			kui.ToPanel().PanelData().cssAllocatedSize.SetX(s.X())
		} else {
			s.SetY(matrix.Float(max(1, size)))
			kui.ToPanel().PanelData().cssAllocatedSize.SetY(s.Y())
		}
		kui.Layout().Scale(float32(s.X()), float32(s.Y()))
		return
	}
	if size < 1 {
		size = 1
	}
	if row {
		kui.Layout().ScaleWidth(size)
	} else {
		kui.Layout().ScaleHeight(size)
	}
}

func flexSetCrossSize(kui *UI, row bool, size float32) {
	if !kui.IsType(ElementTypeLabel) && kui.ToPanel().CSSDisplay() != CSSDisplayLegacy {
		s := kui.Layout().PixelSize()
		if row {
			s.SetY(matrix.Float(max(1, size)))
			kui.ToPanel().PanelData().cssAllocatedSize.SetY(s.Y())
		} else {
			s.SetX(matrix.Float(max(1, size)))
			kui.ToPanel().PanelData().cssAllocatedSize.SetX(s.X())
		}
		kui.Layout().Scale(float32(s.X()), float32(s.Y()))
		return
	}
	if size < 1 {
		size = 1
	}
	if row {
		kui.Layout().ScaleHeight(size)
	} else {
		kui.Layout().ScaleWidth(size)
	}
}

func clampFlexItemSize(kui *UI, row bool, size float32) float32 {
	if kui.IsType(ElementTypeLabel) {
		return size
	}
	p := kui.ToPanel()
	pd := p.PanelData()
	if row {
		if pd.HasMinWidth() && matrix.Float(size) < pd.minSize.X() {
			size = float32(pd.minSize.X())
		}
		if pd.HasMaxWidth() && matrix.Float(size) > pd.maxSize.X() {
			size = float32(pd.maxSize.X())
		}
	} else {
		if pd.HasMinHeight() && matrix.Float(size) < pd.minSize.Y() {
			size = float32(pd.minSize.Y())
		}
		if pd.HasMaxHeight() && matrix.Float(size) > pd.maxSize.Y() {
			size = float32(pd.maxSize.Y())
		}
	}
	return size
}

// collectFlexItems measures the in-flow children into s and returns them in
// layout order. The result points into s and is valid until s is released.
func (p *Panel) collectFlexItems(s *flexScratch, pd *panelData, row bool, containerMain float32) []*flexLayoutItem {
	items := s.items[:0]
	explicitOrder := false
	for _, kid := range p.entity.Children {
		if !kid.IsActive() || kid.IsDestroyed() {
			continue
		}
		kui := FirstOnEntity(kid)
		if kui == nil {
			slog.Error("No UI component on entity")
			continue
		}
		// Whitespace between tags does not generate an anonymous flex item.
		if pd.cssDisplay != CSSDisplayLegacy && isWhitespaceLabel(kui) {
			continue
		}
		kLayout := kui.Layout()
		switch kLayout.Positioning() {
		case PositioningAbsolute, PositioningFixed, PositioningSticky:
			continue
		}
		size := flexItemSize(kui)
		if !kui.IsType(ElementTypeLabel) && kui.ToPanel().CSSDisplay() != CSSDisplayLegacy {
			// The last used flex size includes the previous pass's grow,
			// shrink or stretch. Resolve against the current preferred size
			// so changes to the containing block can redistribute the line.
			preferred := kui.ToPanel().PanelData().cssPreferredSize
			if preferred.X() > 0 {
				size.SetX(preferred.X())
			}
			if preferred.Y() > 0 {
				size.SetY(preferred.Y())
			}
		}
		baseMain := flexMainSize(size, row)
		if !kLayout.FlexBasisAuto() {
			baseMain = kLayout.FlexBasis()
			if kLayout.FlexBasisPercent() {
				baseMain *= containerMain
			}
		}
		if !kui.IsType(ElementTypeLabel) && kui.ToPanel().CSSDisplay() != CSSDisplayLegacy {
			edges := flexMainMargin(kLayout.Padding().Add(kLayout.Border()), row)
			if !kLayout.FlexBasisAuto() && !kui.ToPanel().GetUsesBorderBox() {
				baseMain += edges
			}
			baseMain = max(baseMain, edges)
		}
		baseMain = clampFlexItemSize(kui, row, baseMain)
		item := flexLayoutItem{
			ui:        kui,
			order:     kLayout.FlexOrder(),
			baseMain:  baseMain,
			finalMain: baseMain,
			cross:     flexCrossSize(size, row),
			margin:    kLayout.Margin(),
		}
		if pd.cssDisplay != CSSDisplayLegacy && !kui.IsType(ElementTypeLabel) {
			item.auto = kui.ToPanel().PanelData().cssMarginAuto
		}
		explicitOrder = explicitOrder || item.order != 0
		items = append(items, item)
	}
	s.items = items
	// Take pointers only once items has stopped growing.
	ordered := s.ordered[:0]
	for i := range items {
		ordered = append(ordered, &items[i])
	}
	s.ordered = ordered
	if explicitOrder {
		slices.SortStableFunc(ordered, func(a, b *flexLayoutItem) int {
			return cmp.Compare(a.order, b.order)
		})
	}
	if pd.cssDisplay == CSSDisplayLegacy && (pd.flexDirection == FlexDirectionRowReverse || pd.flexDirection == FlexDirectionColumnReverse) {
		slices.Reverse(ordered)
	}
	return ordered
}

// buildFlexLines splits items into flex lines, stored in s. Each line's items
// are a run of the items slice, capped so appending to one line can never
// overwrite the next.
func buildFlexLines(s *flexScratch, items []*flexLayoutItem, row, wrap bool, containerMain, gapMain float32) []flexLayoutLine {
	lines := s.lines[:0]
	line := flexLayoutLine{}
	start := 0
	for i, item := range items {
		outerMain := item.baseMain + flexMainMargin(item.margin, row)
		if !wrap {
			outerMain = item.baseMain
		}
		if i > start {
			outerMain += gapMain
		}
		if wrap && i > start && line.main+outerMain > containerMain {
			line.items = items[start:i:i]
			lines = append(lines, line)
			line, start = flexLayoutLine{}, i
			outerMain = item.baseMain + flexMainMargin(item.margin, row)
		}
		line.main += outerMain
		line.cross = max(line.cross, item.cross)
	}
	if start < len(items) {
		line.items = items[start:len(items):len(items)]
		lines = append(lines, line)
	}
	s.lines = lines
	return lines
}

func (p *Panel) distributeFlexLine(line *flexLayoutLine, row bool, containerMain, gapMain float32) float32 {
	totalOuter := float32(0)
	totalGrow := float32(0)
	totalShrink := float32(0)
	for i := range line.items {
		item := line.items[i]
		totalOuter += item.baseMain + flexMainMargin(item.margin, row)
		totalGrow += item.ui.Layout().FlexGrow()
		totalShrink += item.ui.Layout().FlexShrink() * item.baseMain
	}
	if len(line.items) > 1 {
		totalOuter += float32(len(line.items)-1) * gapMain
	}
	free := containerMain - totalOuter
	growing := free > 0
	weightLeft := totalShrink
	if growing {
		weightLeft = totalGrow
	}
	css := p.CSSDisplay() != CSSDisplayLegacy
	// Blink resolves each share on a 1/64 CSS-pixel grid, with the
	// earliest flex item receiving the residual. Distributing the
	// remaining space preserves shared edges and the line's total size.
	spaceLeft := matrix.Round(free*64) / 64
	for i := range line.items {
		index := i
		if css {
			index = len(line.items) - 1 - i
		}
		item := line.items[index]
		item.finalMain = item.baseMain
		if css && weightLeft > 0 {
			weight := item.ui.Layout().FlexShrink() * item.baseMain
			if growing {
				weight = item.ui.Layout().FlexGrow()
			}
			share := matrix.Round(spaceLeft*(weight/weightLeft)*64) / 64
			item.finalMain += share
			spaceLeft -= share
			weightLeft -= weight
		} else if !css && free > 0 && totalGrow > 0 {
			item.finalMain += free * (item.ui.Layout().FlexGrow() / totalGrow)
		} else if !css && free < 0 && totalShrink > 0 {
			item.finalMain += free * ((item.ui.Layout().FlexShrink() * item.baseMain) / totalShrink)
		}
		if !item.ui.IsType(ElementTypeLabel) && item.ui.ToPanel().CSSDisplay() != CSSDisplayLegacy {
			layout := item.ui.Layout()
			item.finalMain = max(item.finalMain, flexMainMargin(layout.Padding().Add(layout.Border()), row))
		}
		item.finalMain = clampFlexItemSize(item.ui, row, item.finalMain)
		flexSetMainSize(item.ui, row, item.finalMain)
	}
	line.main = 0
	line.cross = 0
	for i := range line.items {
		item := line.items[i]
		size := flexItemSize(item.ui)
		if item.ui.IsType(ElementTypeLabel) || item.ui.ToPanel().CSSDisplay() == CSSDisplayLegacy {
			item.finalMain = flexMainSize(size, row)
			item.cross = flexCrossSize(size, row)
		}
		line.main += item.finalMain + flexMainMargin(item.margin, row)
		line.cross = max(line.cross, item.cross+flexCrossMargin(item.margin, row))
	}
	if len(line.items) > 1 {
		line.main += float32(len(line.items)-1) * gapMain
	}
	return totalOuter
}

func flexDistributedStart(free float32, count int, justify FlexJustify) (float32, float32) {
	if free < 0 {
		free = 0
	}
	switch justify {
	case FlexJustifyEnd:
		return free, 0
	case FlexJustifyCenter:
		return free * 0.5, 0
	case FlexJustifySpaceBetween:
		if count > 1 {
			return 0, free / float32(count-1)
		}
	case FlexJustifySpaceAround:
		if count > 0 {
			gap := free / float32(count)
			return gap * 0.5, gap
		}
	case FlexJustifySpaceEvenly:
		if count > 0 {
			gap := free / float32(count+1)
			return gap, gap
		}
	}
	return 0, 0
}

func flexAlignContentStart(free float32, count int, align FlexAlignContent) (float32, float32) {
	if free < 0 {
		free = 0
	}
	switch align {
	case FlexAlignContentEnd:
		return free, 0
	case FlexAlignContentCenter:
		return free * 0.5, 0
	case FlexAlignContentSpaceBetween:
		if count > 1 {
			return 0, free / float32(count-1)
		}
	case FlexAlignContentSpaceAround:
		if count > 0 {
			gap := free / float32(count)
			return gap * 0.5, gap
		}
	case FlexAlignContentSpaceEvenly:
		if count > 0 {
			gap := free / float32(count+1)
			return gap, gap
		}
	}
	return 0, 0
}

func flexItemCrossOffset(lineCross, itemCross float32, margin matrix.Vec4, row bool, align FlexAlign) float32 {
	outerCross := itemCross + flexCrossMargin(margin, row)
	switch align {
	case FlexAlignEnd:
		if row {
			return lineCross - outerCross + float32(margin.Top())
		}
		return lineCross - outerCross + float32(margin.Left())
	case FlexAlignCenter:
		if row {
			return (lineCross-outerCross)*0.5 + float32(margin.Top())
		}
		return (lineCross-outerCross)*0.5 + float32(margin.Left())
	default:
		if row {
			return float32(margin.Top())
		}
		return float32(margin.Left())
	}
}

func (p *Panel) layoutFlexChildren(pd *panelData, offsetStart matrix.Vec2, ps matrix.Vec2) (matrix.Vec2, float32) {
	defer tracing.NewFineRegion("Panel.layoutFlexChildren").End()
	row := pd.flexDirection == FlexDirectionRow || pd.flexDirection == FlexDirectionRowReverse
	reverse := pd.cssDisplay != CSSDisplayLegacy && (pd.flexDirection == FlexDirectionRowReverse || pd.flexDirection == FlexDirectionColumnReverse)
	innerLeft := p.layout.padding.Left() + p.layout.border.Left()
	innerTop := p.layout.padding.Top() + p.layout.border.Top()
	startX := offsetStart.X() + innerLeft
	startY := offsetStart.Y() + innerTop
	innerWidth := ps.X() - p.layout.padding.Horizontal() - p.layout.border.Horizontal()
	innerHeight := ps.Y() - p.layout.padding.Vertical() - p.layout.border.Vertical()
	if innerWidth < 1 {
		innerWidth = 1
	}
	if innerHeight < 1 {
		innerHeight = 1
	}
	containerMain := innerWidth
	containerCross := innerHeight
	gapMain := pd.gridGap.X()
	gapCross := pd.gridGap.Y()
	if !row {
		containerMain = innerHeight
		containerCross = innerWidth
		gapMain = pd.gridGap.Y()
		gapCross = pd.gridGap.X()
	}
	if gapMain < 0 {
		gapMain = 0
	}
	if gapCross < 0 {
		gapCross = 0
	}
	scratch := flexScratches.get()
	defer scratch.release()
	items := p.collectFlexItems(scratch, pd, row, float32(containerMain))
	if len(items) == 0 {
		return matrix.NewVec2(innerLeft+p.layout.padding.Right()+p.layout.border.Right(),
			innerTop+p.layout.padding.Bottom()+p.layout.border.Bottom()), 0
	}
	wrap := pd.flexWrap != FlexWrapNoWrap
	intrinsicMain := pd.cssDisplay != CSSDisplayLegacy && ((!row && p.FittingContentHeight() && p.CSSFlexSize().Y() == 0) ||
		(row && p.FittingContentWidth() && !p.htmlDefiniteWidth()))
	if intrinsicMain {
		// An indefinite main axis is content-sized. Last frame's height
		// or width must not shrink the children used to determine it.
		containerMain = matrix.Float(len(items)-1) * gapMain
		for _, item := range items {
			containerMain += matrix.Float(item.baseMain + flexMainMargin(item.margin, row))
		}
	}
	lines := buildFlexLines(scratch, items, row, wrap, float32(containerMain), float32(gapMain))
	var preferredHeight float32
	for i := range lines {
		baseMain := p.distributeFlexLine(&lines[i], row, float32(containerMain), float32(gapMain))
		// An auto-height column can itself be a flex item. Its parent needs
		// the children's unflexed height even after allocating it a shorter box.
		if !row && !wrap && pd.cssDisplay != CSSDisplayLegacy && p.FittingContentHeight() {
			preferredHeight = baseMain + float32(p.layout.padding.Vertical()) + float32(p.layout.border.Vertical())
		}
	}
	if pd.flexWrap == FlexWrapWrapReverse {
		for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
			lines[i], lines[j] = lines[j], lines[i]
		}
	}
	totalCross := float32(0)
	for i := range lines {
		totalCross += lines[i].cross
	}
	if len(lines) > 1 {
		totalCross += float32(len(lines)-1) * float32(gapCross)
	}
	fittingCrossContent := (row && p.FittingContentHeight()) || (!row && p.FittingContentWidth())
	if fittingCrossContent {
		containerCross = matrix.Float(totalCross)
		if pd.cssDisplay != CSSDisplayLegacy {
			// The parent may stretch an auto-sized item. Min/max sizes can
			// also make the space for alignment differ from the natural lines.
			insets := flexCrossMargin(p.layout.padding.Add(p.layout.border), row)
			used := flexCrossSize(p.cssUsedSize(), row)
			if used == 0 && !row {
				used, _ = p.htmlAutoBlockWidth()
			}
			if used == 0 {
				used = totalCross + insets
			}
			containerCross = matrix.Float(max(0, clampFlexItemSize(p.Base(), !row, used)-insets))
		}
	}
	extraCross := containerCross - matrix.Float(totalCross)
	if extraCross < 0 {
		extraCross = 0
	}
	if !wrap && pd.cssDisplay != CSSDisplayLegacy {
		// align-content only distributes multiple flex lines. A nowrap
		// line occupies the full inner cross size, even if an item overflows.
		lines[0].cross = float32(containerCross)
		extraCross = 0
	}
	if pd.flexAlignContent == FlexAlignContentStretch && len(lines) > 0 {
		add := extraCross / matrix.Float(len(lines))
		for i := range lines {
			lines[i].cross += float32(add)
		}
		extraCross = 0
	}
	lineStart, lineExtraGap := flexAlignContentStart(float32(extraCross), len(lines), pd.flexAlignContent)
	maxMainUsed := float32(0)
	maxCrossUsed := float32(0)
	crossPos := lineStart
	mainSide, crossSide := 0, 1
	if !row {
		mainSide, crossSide = crossSide, mainSide
	}
	for lineIdx := range lines {
		line := &lines[lineIdx]
		mainFree := containerMain - matrix.Float(line.main)
		// Auto margins absorb remaining space after flexing, before
		// justification. Only change the used margins for this layout pass.
		if mainFree > 0 && pd.cssDisplay != CSSDisplayLegacy {
			count := 0
			for _, item := range line.items {
				for side := mainSide; side < 4; side += 2 {
					if item.auto[side] {
						count++
					}
				}
			}
			if count > 0 {
				for _, item := range line.items {
					for side := mainSide; side < 4; side += 2 {
						if item.auto[side] {
							item.margin[side] = mainFree / matrix.Float(count)
						}
					}
				}
				line.main = float32(containerMain)
				mainFree = 0
			}
		}
		mainStart, extraMainGap := flexDistributedStart(float32(mainFree), len(line.items), pd.flexJustify)
		mainPos := mainStart
		for itemIdx := range line.items {
			item := line.items[itemIdx]
			align := item.ui.Layout().AlignSelf()
			if align == FlexAlignAuto {
				align = pd.flexAlignItems
			}
			itemCross := item.cross
			if item.auto[crossSide] || item.auto[crossSide+2] {
				align = FlexAlignStart
				if item.auto[crossSide] {
					space := max(0, line.cross-itemCross-flexCrossMargin(item.margin, row))
					if item.auto[crossSide+2] {
						space *= 0.5
					}
					item.margin[crossSide] = matrix.Float(space)
				}
			}
			stretch := align == FlexAlignStretch
			if stretch && pd.cssDisplay != CSSDisplayLegacy && !item.ui.IsType(ElementTypeLabel) {
				child := item.ui.ToPanel()
				stretch = (row && child.FittingContentHeight()) || (!row && child.FittingContentWidth())
			}
			if stretch {
				itemCross = line.cross - flexCrossMargin(item.margin, row)
				flexSetCrossSize(item.ui, row, itemCross)
				item.cross = flexCrossSize(flexItemSize(item.ui), row)
			}
			crossOffset := flexItemCrossOffset(line.cross, item.cross, item.margin, row, align)
			outerMain := item.finalMain + flexMainMargin(item.margin, row)
			physicalMain := mainPos
			if reverse {
				// Form lines in order-modified document order. Only the
				// physical origin changes when main-start is right/bottom.
				physicalMain = float32(containerMain - matrix.Float(mainPos) - matrix.Float(outerMain))
			}
			if row {
				x := startX + matrix.Float(physicalMain) + item.margin.Left()
				y := startY + matrix.Float(crossPos) + matrix.Float(crossOffset)
				item.ui.Layout().SetRowLayoutOffset(matrix.NewVec2(x, y))
			} else {
				x := startX + matrix.Float(crossPos) + matrix.Float(crossOffset)
				y := startY + matrix.Float(physicalMain) + item.margin.Top()
				item.ui.Layout().SetRowLayoutOffset(matrix.NewVec2(x, y))
			}
			mainPos += outerMain + float32(gapMain) + extraMainGap
		}
		maxMainUsed = max(maxMainUsed, line.main)
		maxCrossUsed = max(maxCrossUsed, crossPos+line.cross)
		crossPos += line.cross + float32(gapCross) + lineExtraGap
	}
	if fittingCrossContent && pd.cssDisplay != CSSDisplayLegacy {
		// Report the intrinsic contribution to the parent independently of
		// today's allocation, so stretched grid tracks can shrink on resize.
		maxCrossUsed = totalCross
	}
	if row {
		return matrix.NewVec2(maxMainUsed+float32(innerLeft+p.layout.padding.Right()+p.layout.border.Right()),
			maxCrossUsed+float32(innerTop+p.layout.padding.Bottom()+p.layout.border.Bottom())), 0
	}
	return matrix.NewVec2(maxCrossUsed+float32(innerLeft+p.layout.padding.Right()+p.layout.border.Right()),
		maxMainUsed+float32(innerTop+p.layout.padding.Bottom()+p.layout.border.Bottom())), preferredHeight
}

// gridScratch is the reusable working memory for laying out one grid
// container. Like flexScratch, each layout borrows its own and returns it
// when the container is done.
type gridScratch struct {
	items    []gridLayoutItem
	spanning []int     // indexes of items that span more than one row
	columns  []float32 // column widths, then column line offsets
	rows     []float32 // row heights, then row line offsets
	occupied gridOccupancy
}

var gridScratches scratchList[gridScratch]

// release returns the scratch. Only the items hold references; the tracks
// and occupancy are reset when they are next used.
func (s *gridScratch) release() {
	clear(s.items)
	s.items = s.items[:0]
	s.spanning = s.spanning[:0]
	gridScratches.put(s)
}

// gridTracks resizes tracks to n zeroed sizes, reusing its memory, and
// leaves room for the end line that gridLineOffsets appends.
func gridTracks(tracks []float32, n int) []float32 {
	tracks = slices.Grow(tracks[:0], n+1)[:n]
	clear(tracks)
	return tracks
}

// computeGridColumnWidths returns the widths of the grid's columns in newly
// allocated memory.
func (p *Panel) computeGridColumnWidths(innerWidth, gapX float32) []float32 {
	return p.gridColumnWidths(nil, innerWidth, gapX, p.PanelData().gridColumns)
}

// gridColumnWidths fills out with the widths of cols columns, reusing its
// memory. Columns past the explicit ones are implicit grid columns.
func (p *Panel) gridColumnWidths(out []float32, innerWidth, gapX float32, cols int) []float32 {
	pd := p.PanelData()
	if cols <= 0 {
		return out[:0]
	}
	out = gridTracks(out, cols)
	explicitCols := pd.gridColumns
	if explicitCols <= 0 {
		explicitCols = cols
	}
	if len(pd.gridTemplateColumns) != explicitCols {
		colW := (innerWidth - float32(explicitCols-1)*gapX) / float32(explicitCols)
		colW = max(1, pd.gridAutoFillMin, colW)
		for i := 0; i < cols; i++ {
			if i < explicitCols || pd.gridAutoColumns <= 0 {
				out[i] = colW
			} else {
				out[i] = pd.gridAutoColumns
			}
		}
		return out
	}
	totalFixed := float32(0)
	totalFr := float32(0)
	for i := 0; i < explicitCols; i++ {
		v := pd.gridTemplateColumns[i]
		if v >= 0 {
			totalFixed += v
		} else {
			totalFr += -v
		}
	}
	remaining := innerWidth - totalFixed - float32(cols-1)*gapX
	if remaining < 0 {
		remaining = 0
	}
	// CSS resolves a flexible track to whole 1/64px layout units and
	// carries the unused fraction into the next flexible track.
	frSize := remaining / max(1, totalFr)
	var frRemainder float32
	for i := 0; i < cols; i++ {
		if i >= explicitCols {
			if pd.gridAutoColumns > 0 {
				out[i] = pd.gridAutoColumns
			} else {
				out[i] = innerWidth / float32(explicitCols)
			}
			if out[i] < 1 {
				out[i] = 1
			}
			continue
		}
		v := pd.gridTemplateColumns[i]
		if v >= 0 {
			out[i] = v
		} else if pd.cssDisplay != CSSDisplayLegacy {
			share := -v*frSize + frRemainder
			out[i] = matrix.Floor(share*64) / 64
			frRemainder = share - out[i]
		} else if totalFr > 0 {
			out[i] = remaining * ((-v) / totalFr)
		}
		if out[i] < 1 {
			out[i] = 1
		}
	}
	return out
}

func gridTrackSpan(start, end int) int {
	if start > 0 && end > start {
		return end - start
	}
	return 1
}

// gridOccupancy records which cells of a grid are taken while its items are
// placed. Cells are stored row by row in memory reused between layouts, and
// rows past the end are free. Placement only ever returns areas inside the
// columns, so a cell index never spills into the next row.
type gridOccupancy struct {
	columns int
	cells   []bool
}

// reset empties the occupancy for a grid with the given number of columns.
func (o *gridOccupancy) reset(columns int) {
	o.columns = columns
	o.cells = o.cells[:0]
}

func (o *gridOccupancy) isFree(row, col, rowSpan, colSpan int) bool {
	if col < 0 || col+colSpan > o.columns {
		return false
	}
	for y := row; y < row+rowSpan; y++ {
		for x := col; x < col+colSpan; x++ {
			if i := y*o.columns + x; i < len(o.cells) && o.cells[i] {
				return false
			}
		}
	}
	return true
}

func (o *gridOccupancy) occupy(row, col, rowSpan, colSpan int) {
	if end := (row + rowSpan) * o.columns; end > len(o.cells) {
		// Add the missing rows as free cells, reusing spare capacity.
		o.cells = append(o.cells, make([]bool, end-len(o.cells))...)
	}
	for y := row; y < row+rowSpan; y++ {
		for x := col; x < col+colSpan; x++ {
			o.cells[y*o.columns+x] = true
		}
	}
}

// nextCell finds the first free area at or after row, col in row-major order.
func (o *gridOccupancy) nextCell(row, col, rowSpan, colSpan int) (int, int) {
	for {
		if col >= o.columns || col+colSpan > o.columns {
			row++
			col = 0
		}
		if o.isFree(row, col, rowSpan, colSpan) {
			return row, col
		}
		col++
	}
}

// nextCellInColumn finds the first free area in col at or below row.
func (o *gridOccupancy) nextCellInColumn(row, col, rowSpan, colSpan int) (int, int) {
	if col+colSpan > o.columns {
		return o.nextCell(row, 0, rowSpan, colSpan)
	}
	for {
		if o.isFree(row, col, rowSpan, colSpan) {
			return row, col
		}
		row++
	}
}

// firstCellInRow finds the first free area in row, or the next free area
// after that row when it is full.
func (o *gridOccupancy) firstCellInRow(row, rowSpan, colSpan int) (int, int) {
	for col := 0; col < o.columns; col++ {
		if o.isFree(row, col, rowSpan, colSpan) {
			return row, col
		}
	}
	return o.nextCell(row+1, 0, rowSpan, colSpan)
}

// requestedCell places an item at its requested 1-based start lines (0 is
// auto), continuing from the auto-placement cursor for any auto axis.
func (o *gridOccupancy) requestedCell(cursorRow, cursorCol, rowStart, colStart, rowSpan, colSpan int) (int, int) {
	if rowStart > 0 && colStart > 0 {
		return o.nextCellInColumn(rowStart-1, colStart-1, rowSpan, colSpan)
	}
	if rowStart > 0 {
		return o.firstCellInRow(rowStart-1, rowSpan, colSpan)
	}
	if colStart > 0 {
		return o.nextCellInColumn(cursorRow, colStart-1, rowSpan, colSpan)
	}
	return o.nextCell(cursorRow, cursorCol, rowSpan, colSpan)
}

func (p *Panel) layoutGridChildren(pd *panelData, offsetStart matrix.Vec2, ps matrix.Vec2) matrix.Vec2 {
	defer tracing.NewFineRegion("Panel.layoutGridChildren").End()
	innerLeft := p.layout.padding.Left() + p.layout.border.Left()
	innerTop := p.layout.padding.Top() + p.layout.border.Top()
	startX := offsetStart.X() + innerLeft
	startY := offsetStart.Y() + innerTop
	innerWidth := ps.X() - p.layout.padding.Horizontal() - p.layout.border.Horizontal()
	if innerWidth < 1 {
		innerWidth = 100
	}
	gapX := pd.gridGap.X()
	if gapX < 0 {
		gapX = 0
	}
	gapY := pd.gridGap.Y()
	if gapY < 0 {
		gapY = 0
	}
	if pd.gridAutoFillMin > 0 {
		pd.gridColumns = max(1, min(4096, int((innerWidth+gapX)/(matrix.Float(pd.gridAutoFillMin)+gapX))))
	}
	effectiveColumns := pd.gridColumns
	for _, kid := range p.entity.Children {
		if !kid.IsActive() || kid.IsDestroyed() {
			continue
		}
		kui := FirstOnEntity(kid)
		if kui == nil || (pd.cssDisplay != CSSDisplayLegacy && isWhitespaceLabel(kui)) {
			continue
		}
		kLayout := kui.Layout()
		switch kLayout.Positioning() {
		case PositioningAbsolute, PositioningFixed, PositioningSticky:
			continue
		}
		if start := kLayout.GridColumnStart(); start > 0 {
			span := gridTrackSpan(start, kLayout.GridColumnEnd())
			effectiveColumns = max(effectiveColumns, start+span-1)
		}
	}
	s := gridScratches.get()
	defer s.release()
	s.columns = p.gridColumnWidths(s.columns, float32(innerWidth), float32(gapX), effectiveColumns)
	s.occupied.reset(effectiveColumns)
	cursorRow := 0
	cursorCol := 0
	rowCount := 0
	for _, kid := range p.entity.Children {
		if !kid.IsActive() || kid.IsDestroyed() {
			continue
		}
		kui := FirstOnEntity(kid)
		if kui == nil {
			slog.Error("No UI component on entity")
			continue
		}
		if pd.cssDisplay != CSSDisplayLegacy && isWhitespaceLabel(kui) {
			continue
		}
		kLayout := kui.Layout()
		switch kLayout.Positioning() {
		case PositioningAbsolute, PositioningFixed, PositioningSticky:
			continue
		}
		rowSpan := gridTrackSpan(kLayout.GridRowStart(), kLayout.GridRowEnd())
		colSpan := gridTrackSpan(kLayout.GridColumnStart(), kLayout.GridColumnEnd())
		if colSpan > effectiveColumns {
			colSpan = effectiveColumns
		}
		row, col := s.occupied.requestedCell(cursorRow, cursorCol,
			kLayout.GridRowStart(), kLayout.GridColumnStart(), rowSpan, colSpan)
		if kLayout.GridRowStart() == 0 && kLayout.GridColumnStart() == 0 {
			cursorRow, cursorCol = row, col+colSpan
		}
		s.occupied.occupy(row, col, rowSpan, colSpan)
		rowCount = max(rowCount, row+rowSpan)
		s.items = append(s.items, gridLayoutItem{
			ui:      kui,
			row:     row,
			col:     col,
			rowSpan: rowSpan,
			colSpan: colSpan,
		})
	}
	if rowCount == 0 {
		return matrix.Vec2{innerWidth, innerTop + p.layout.padding.Bottom() + p.layout.border.Bottom()}
	}
	items := s.items
	s.rows = gridTracks(s.rows, rowCount)
	rowHeights := s.rows
	if pd.gridAutoRows > 0 {
		for i := range rowHeights {
			rowHeights[i] = pd.gridAutoRows
		}
	}
	// Size rows like CSS grid tracks: items in a single row first, then
	// spanning items by increasing span, each adding only the height its rows
	// still lack, shared equally. Counting a spanning item's whole height
	// against its first row oversizes that row, and a stretched spanning item
	// would then grow the grid on every layout pass.
	for i := range items {
		if items[i].rowSpan > 1 {
			s.spanning = append(s.spanning, i)
			continue
		}
		row := items[i].row
		rowHeights[row] = max(rowHeights[row], gridItemHeight(pd, items[i].ui))
	}
	slices.SortStableFunc(s.spanning, func(a, b int) int {
		return items[a].rowSpan - items[b].rowSpan
	})
	for _, i := range s.spanning {
		tracks := rowHeights[items[i].row : items[i].row+items[i].rowSpan]
		have := gapY * matrix.Float(len(tracks)-1)
		for _, h := range tracks {
			have += matrix.Float(h)
		}
		if missing := gridItemHeight(pd, items[i].ui) - float32(have); missing > 0 {
			share := missing / float32(len(tracks))
			for t := range tracks {
				tracks[t] += share
			}
		}
	}
	// Include the end grid line so spans can use a pair of offsets, also
	// avoiding a walk over every preceding column for every item.
	colOffsets := gridLineOffsets(s.columns, float32(startX), float32(gapX))
	rowOffsets := gridLineOffsets(rowHeights, float32(startY), float32(gapY))
	contentSize := matrix.Vec2{innerWidth, innerTop}
	for i := range items {
		kui := items[i].ui
		kLayout := kui.Layout()
		kSize := kLayout.PixelSize()
		margin := kLayout.Margin()
		cellX, cellY := colOffsets[items[i].col], rowOffsets[items[i].row]
		if pd.cssDisplay != CSSDisplayLegacy && !kui.IsType(ElementTypeLabel) {
			child := kui.ToPanel()
			area := matrix.Vec2{
				matrix.Float(colOffsets[items[i].col+items[i].colSpan] - float32(gapX) - cellX),
				matrix.Float(rowOffsets[items[i].row+items[i].rowSpan] - float32(gapY) - cellY),
			}
			childData := child.PanelData()
			if !matrix.Vec2ApproxTo(childData.cssAllocatedSize, area, fractionOfPixel) {
				childData.cssAllocatedSize = area
				kui.SetDirty(DirtyTypeLayout)
			}
			used := child.cssUsedSize()
			if used.X() > 0 {
				kLayout.ScaleWidth(float32(used.X()))
			}
			if used.Y() > 0 {
				kLayout.ScaleHeight(float32(used.Y()))
			}
			kSize = kLayout.PixelSize()
		}
		x := cellX + float32(margin.X()) // left aligned like CSS start
		itemY := cellY + float32(margin.Y())
		kLayout.SetRowLayoutOffset(matrix.NewVec2(x, itemY))
		right := matrix.Float(x) - startX + kSize.X() + margin.Z()
		contentSize.SetX(max(contentSize.X(), right))
		bottom := matrix.Float(itemY) - offsetStart.Y() + kSize.Y() + margin.W()
		contentSize.SetY(max(contentSize.Y(), bottom))
	}
	contentSize.SetY(contentSize.Y() + p.layout.padding.Bottom() + p.layout.border.Bottom())
	return contentSize
}

func (p *Panel) createScrollBar() *Panel {
	man := p.man.Value()
	scrollBarTex := controlTexture(man.Host, assets.TextureSquare)
	sb := man.Add().ToPanel()
	sb.Init(scrollBarTex, ElementTypePanel)
	// updateScrollBars gives the bar its size and position before showing it.
	sb.Base().Hide()
	sb.DontFitContent()
	sb.SetColor(matrix.ColorGray())
	sb.layout.SetPositioning(PositioningAbsolute)
	sb.layout.Scale(scrollBarWidth, scrollBarWidth)
	sb.layout.SetZ(10)
	sb.entity.OnDeactivate.Add(func() {
		// A hidden bar misses the release. Its panel still owns the drag
		// until the button comes up (see holdPointer).
		sb.flags &^= uiBitsIsDown | uiBitsIsRightDown | uiBitsDrag | uiBitsCantMiss
	})
	sb.Base().AddEvent(EventTypeEnter, func() {
		sb.EnforceColor(matrix.NewColor(0.575, 0.575, 0.575, 1.0))
	})
	sb.Base().AddEvent(EventTypeExit, func() {
		sb.UnEnforceColor()
	})
	sb.Base().AddEvent(EventTypeDown, func() {
		pd := p.PanelData()
		p.Base().Host().Window.CaptureTouchDrag()
		cp := p.Base().Host().Window.Cursor.Position()
		switch sb {
		case pd.scrollBarX:
			pd.scrollBarStart = float32(sb.layout.offset.X())
			pd.scrollBarDrag.SetX(cp.X())
		case pd.scrollBarY:
			pd.scrollBarStart = float32(sb.layout.offset.Y())
			pd.scrollBarDrag.SetY(cp.Y())
		}
		// The panel ends the drag when the button comes up, wherever the
		// cursor is by then (see Panel.update).
		if man := p.man.Value(); man != nil {
			man.holdPointer(p.Base())
		}
	})
	return sb
}

// A scroll bar is an absolute child that takes no space in the list.
// Lay out just the handle before paint so its clip, size and position
// agree without another layout of the list on the next frame.
func (bar *Panel) positionScrollBar(x, y, width, height float32) {
	previous := bar.layout.Offset()
	resized := bar.layout.Scale(width, height)
	bar.layout.SetOffset(x, y)
	base := bar.Base()
	if resized || bar.layout.Offset() != previous || !base.IsActive() {
		base.Show()
		base.layoutTree(nil, false)
	}
}

func (pd *panelData) hideScrollBars() {
	if pd.scrollBarX != nil {
		pd.scrollBarX.Base().Hide()
	}
	if pd.scrollBarY != nil {
		pd.scrollBarY.Base().Hide()
	}
}

func (p *Panel) updateScrollBars() {
	p.placeScrollBars(true)
}

func (p *Panel) placeScrollBars(drag bool) {
	pd := p.PanelData()
	if pd.scrollBarX == nil && pd.scrollBarY == nil {
		return
	}
	if pd.scrollBarsHidden {
		pd.hideScrollBars()
		return
	}
	hover := p.flags.hovering()
	if !drag && hover {
		// A hidden list can reopen after the pointer has moved away.
		base := p.Base()
		hover = base.containsCursor(base.cursorPos(&base.Host().Window.Cursor))
	}
	if !hover {
		pd.hideScrollBars()
		return
	}
	ps := p.layout.PixelSize()
	panelW, panelH := ps.X(), ps.Y()
	// Dragging requests a scroll after layout. Keep the thumbs aligned with
	// the content on screen until layout applies the request.
	if pd.scrollBarX != nil {
		y := panelH - scrollBarWidth
		maxX := pd.maxScroll.X()
		if maxX > 0 {
			barW := max(1, panelW*(panelW/(panelW+maxX)))
			if drag && !matrix.Approx(pd.scrollBarDrag.X(), 0) && panelW > barW {
				dx := p.Base().Host().Window.Cursor.Position().X() - pd.scrollBarDrag.X()
				x := matrix.Clamp((matrix.Float(pd.scrollBarStart)+dx)/(panelW-barW), 0, 1) * maxX
				if x != pd.scroll.X() {
					pd.scroll.SetX(x)
					p.invalidateScroll()
				}
			}
			offsetX := (pd.layoutScroll.X() / maxX) * (panelW - barW)
			pd.scrollBarX.positionScrollBar(float32(offsetX), float32(y), float32(barW), 12)
		} else {
			pd.scrollBarX.Base().Hide()
		}
	}
	if pd.scrollBarY != nil {
		x := panelW - matrix.Float(max(scrollBarWidth, pd.scrollGutter))
		if pd.cssViewport {
			x = panelW - matrix.Float(pd.cssGutter) + 2
		}
		maxY := pd.maxScroll.Y()
		if maxY > 0 {
			barH := max(1, panelH*(panelH/(panelH+maxY)))
			if drag && !matrix.Approx(pd.scrollBarDrag.Y(), 0) && panelH > barH {
				dy := pd.scrollBarDrag.Y() - p.Base().Host().Window.Cursor.Position().Y()
				y := -matrix.Clamp((matrix.Float(pd.scrollBarStart)+dy)/(panelH-barH), 0, 1) * maxY
				if y != pd.scroll.Y() {
					pd.scroll.SetY(y)
					p.invalidateScroll()
				}
			}
			offsetY := (-pd.layoutScroll.Y() / maxY) * (panelH - barH)
			pd.scrollBarY.positionScrollBar(float32(x), float32(offsetY), scrollThumbThickness, float32(barH))
		} else {
			pd.scrollBarY.Base().Hide()
		}
	}
}

func (p *Panel) ScrollDirection() PanelScrollDirection {
	return p.PanelData().scrollDirection
}

// SetScrollbarsVisible toggles whether this panel's scroll bars are ever shown.
// Scrolling (wheel, drag, programmatic SetScrollY/SetScrollX) still works when
// hidden; only the visual bars are suppressed. Used by views that drive their
// scroll externally (e.g. a line-number gutter slaved to a sibling's scroll).
func (p *Panel) SetScrollbarsVisible(visible bool) {
	pd := p.PanelData()
	if pd.scrollBarsHidden == !visible {
		return
	}
	pd.scrollBarsHidden = !visible
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) BorderSize() matrix.Vec4     { return p.layout.Border() }
func (p *Panel) BorderStyle() [4]BorderStyle { return p.PanelData().borderStyle }

func (p *Panel) BorderColor() [4]matrix.Color {
	return p.shaderData.BorderColor
}

func (p *Panel) OutlineOutset() float32 {
	used := p.usedOutlineSize()
	return float32(max(0, used.X()+used.Y()))
}

func (p *Panel) SetBorderRadius(topLeft, topRight, bottomRight, bottomLeft float32) {
	p.shaderData.BorderRadius = matrix.NewVec4(bottomLeft, bottomRight, topRight, topLeft)
	if s := p.paintState(false); s != nil {
		s.cornerRadii = nil
	}
	p.Base().paintChanged()
}

func (p *Panel) SetBorderRadiusTopLeft(r float32)     { p.setCircularCorner(CornerTopLeft, r) }
func (p *Panel) SetBorderRadiusTopRight(r float32)    { p.setCircularCorner(CornerTopRight, r) }
func (p *Panel) SetBorderRadiusBottomRight(r float32) { p.setCircularCorner(CornerBottomRight, r) }
func (p *Panel) SetBorderRadiusBottomLeft(r float32)  { p.setCircularCorner(CornerBottomLeft, r) }

func (p *Panel) SetBorderSize(left, top, right, bottom float32) {
	p.layout.SetBorder(left, top, right, bottom)
	// A border creates a draw even on an otherwise unpainted CSS box.
	if !p.HasBackground() && p.UsesCSSPaint() {
		p.shaderData.FgColor = matrix.Color{}
	}
	if host := p.Base().Host(); host.HasRenderer() {
		p.ensureBGExists(nil)
	}
	p.shaderData.BorderSize = p.layout.Border()
	p.Base().paintChanged()
}

func (p *Panel) SetBorderStyle(left, top, right, bottom BorderStyle) {
	p.PanelData().borderStyle = [4]BorderStyle{left, top, right, bottom}
}

func (p *Panel) SetBorderColor(left, top, right, bottom matrix.Color) {
	p.shaderData.BorderColor = [4]matrix.Color{left, top, right, bottom}
	p.Base().paintChanged()
}

func (p *Panel) OutlineColor() matrix.Color { return p.shaderData.OutlineColor }

func (p *Panel) OutlineWidth() float32 { return float32(p.shaderData.OutlineSize.X()) }

func (p *Panel) OutlineOffset() float32 { return float32(p.shaderData.OutlineSize.Y()) }

func (p *Panel) SetOutline(width, offset float32, color matrix.Color) {
	if width < 0 {
		width = 0
	}
	if width > 0 && color.A() > 0 {
		p.ensureBGExists(nil)
	}
	outlineSize := matrix.NewVec2(width, offset)
	sizeChanged := !p.shaderData.OutlineSize.Equals(outlineSize)
	colorChanged := !p.shaderData.OutlineColor.Equals(color)
	if !sizeChanged && !colorChanged {
		return
	}
	p.shaderData.OutlineSize = outlineSize
	p.shaderData.OutlineColor = color
	if sizeChanged {
		p.Base().SetDirty(DirtyTypeLayout)
	} else {
		p.Base().SetDirty(DirtyTypeColorChange)
	}
}

func (p *Panel) SetUseBlending(useBlending bool) {
	p.recreateDrawing()
	pd := p.PanelData()
	if !pd.drawing.IsValid() {
		return // Nothing draws the panel, as on a host without a renderer.
	}
	host := p.Base().Host()
	host.Drawings.AddDrawing(pd.drawing)
	if useBlending {
		pd.transparentDrawing = pd.drawing
		m, err := host.MaterialCache().Material(assets.MaterialDefinitionUITransparent)
		if err != nil {
			slog.Error("failed to load the material",
				"material", assets.MaterialDefinitionUITransparent, "error", err)
			return
		}
		pd.transparentDrawing.Material = m.CreateInstance(pd.drawing.Material.Textures)
		host.Drawings.AddDrawing(pd.transparentDrawing)
	}
}

func (p *Panel) Overflow() Overflow { return p.PanelData().overflow }

func (p *Panel) SetOverflow(overflow Overflow) {
	pd := p.PanelData()
	if pd.overflow != overflow {
		pd.overflow = overflow
		p.Base().SetDirty(DirtyTypeLayout)
	}
}

func (p *Panel) HasEnforcedColor() bool {
	return len(p.PanelData().enforcedColorStack) > 0
}

func (p *Panel) setColorInternal(bgColor matrix.Color) {
	p.ensureBGExists(nil)
	if p.shaderData.FgColor.Equals(bgColor) {
		return
	}
	host := p.Base().Host()
	hasBlending := p.shaderData.FgColor.A() < 1.0
	shouldBlend := bgColor.A() < 1.0
	if pd := p.PanelData(); pd.drawing.IsValid() && hasBlending != shouldBlend {
		p.recreateDrawing()
		pd := p.PanelData()
		host.Drawings.AddDrawing(pd.drawing)
		if shouldBlend {
			sd := pd.transparentDrawing.ShaderData
			pd.transparentDrawing = pd.drawing
			pd.transparentDrawing.ShaderData = sd
			m, err := host.MaterialCache().Material(assets.MaterialDefinitionUITransparent)
			if err != nil {
				slog.Error("failed to load the material",
					"material", assets.MaterialDefinitionUITransparent, "error", err)
			} else {
				pd.transparentDrawing.Material = m.CreateInstance(pd.drawing.Material.Textures)
				host.Drawings.AddDrawing(pd.transparentDrawing)
			}
		}
	}
	p.shaderData.FgColor = bgColor
	// A fill change shifts the calculated ("used") background that descendant
	// text composites against, so re-render the subtree to refresh glyph colors
	// (labels recompute their surface from this panel each render pass).
	p.Base().SetDirty(DirtyTypeColorChange)
}

func (p *Panel) AllowClickThrough() {
	pd := p.PanelData()
	pd.flags.setAllowClickThrough()
	p.Base().clearEvent(EventTypeDown)
	p.Base().clearEvent(EventTypeUp)
	p.Base().clearEvent(EventTypeClick)
	p.Base().clearEvent(EventTypeRightClick)
	p.Base().clearEvent(EventTypeRightDown)
	p.Base().clearEvent(EventTypeRightUp)
}

func (p *Panel) FlexDirection() FlexDirection { return p.PanelData().flexDirection }

// gridItemHeight is the height, margins included, that a grid item asks its
// rows for. A CSS box contributes its preferred (intrinsic) height when it
// has one, so a stretch applied on the previous pass doesn't keep its rows
// from shrinking.
func gridItemHeight(pd *panelData, kui *UI) float32 {
	kLayout := kui.Layout()
	height := kLayout.PixelSize().Y()
	if pd.cssDisplay != CSSDisplayLegacy && !kui.IsType(ElementTypeLabel) {
		if preferred := kui.ToPanel().PanelData().cssPreferredSize.Y(); preferred > 0 {
			height = preferred
		}
	}
	return float32(height + kLayout.Margin().Vertical())
}

// gridLineOffsets turns track sizes into the offsets of their start lines in
// place and appends the end line. Tracks from gridTracks have room for it, so
// the result shares their memory.
func gridLineOffsets(tracks []float32, start, gap float32) []float32 {
	for i, size := range tracks {
		tracks[i] = start
		start += size + gap
	}
	return append(tracks, start)
}

func (p *Panel) usedOutlineSize() matrix.Vec2 {
	size := p.shaderData.OutlineSize
	if size.X() > 0 && p.PanelData().paint != 0 {
		if s := p.paintState(false); s != nil && s.autoOutline {
			// The desktop focus indicator lies inside the control border. Keep
			// the computed width and offset for longhands and restyling.
			width := min(float32(2), float32(size.X()))
			return matrix.NewVec2(width, size.Y()-matrix.Float(width))
		}
	}
	return size
}

func (p *Panel) SetCSSCornerRadius(corner BoxCorner, pixels, fractions matrix.Vec2) {
	for axis := range pixels {
		if fractions[axis] == 0 {
			pixels[axis] = max(0, pixels[axis])
		}
	}
	p.shaderData.BorderRadius[corner] = pixels.X()
	p.Base().paintChanged()
	s := p.paintState(false)
	if s == nil {
		p.shaderData.BorderRadius[corner] += fractions.X() * p.layout.PixelSize().X()
		return
	}
	r := cornerRadius{float32(pixels.Y() - pixels.X()), fractions}
	if s.cornerRadii == nil {
		if r == (cornerRadius{}) {
			return
		}
		s.cornerRadii = new([4]cornerRadius)
	}
	s.cornerRadii[corner] = r
}

func resolveCSSRadii(rx matrix.Vec4, corners *[4]cornerRadius, borderBox, paintBox matrix.Vec2) (matrix.Vec4, matrix.Vec4) {
	ry := rx
	if corners != nil {
		for i, r := range corners {
			ry[i] = max(0, ry[i]+matrix.Float(r.verticalExtra)+r.fractions.Y()*borderBox.Y())
			rx[i] = max(0, rx[i]+r.fractions.X()*borderBox.X())
		}
	}
	// Percentages use layout dimensions. Reduce all radii together if
	// neighboring corners would overlap on the snapped paint box.
	scale := float32(1)
	if width := max(rx[0]+rx[1], rx[2]+rx[3]); width > paintBox.X() && width > 0 {
		scale = float32(paintBox.X() / width)
	}
	if height := max(ry[0]+ry[3], ry[1]+ry[2]); height > paintBox.Y() && height > 0 {
		scale = min(scale, float32(paintBox.Y()/height))
	}
	return rx.Scale(matrix.Float(scale)), ry.Scale(matrix.Float(scale))
}

func (p *Panel) setCircularCorner(corner BoxCorner, radius float32) {
	p.shaderData.BorderRadius[corner] = matrix.Float(radius)
	p.Base().paintChanged()
	if s := p.paintState(false); s != nil && s.cornerRadii != nil {
		s.cornerRadii[corner] = cornerRadius{}
	}
}

func (p *Panel) SetSortKey(sortKey float32) {
	if pd := p.PanelData(); pd.sortKey != sortKey {
		pd.sortKey = sortKey
		// The sort key lifts the root Z of everything painted below the panel.
		p.Base().paintStructureChanged()
	}
}

func (p *Panel) SortKey() float32 { return p.PanelData().sortKey }

type BoxCorner int

const (
	CornerBottomLeft BoxCorner = iota
	CornerBottomRight
	CornerTopRight
	CornerTopLeft
)

type cornerRadius struct {
	verticalExtra float32
	fractions     matrix.Vec2
}

// SetCSSCornerRadius retains the percentage components so a resized border
// box resolves its horizontal and vertical radii independently at paint time.

func controlTexture(host *engine.Host, key string) *rendering.Texture {
	if !host.HasRenderer() {
		return nil
	}
	tex, _ := host.TextureCache().Texture(key, textures.TextureFilterLinear)
	return tex
}
