package ui

import (
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

// Zero preserves the native pooled UI's existing row-flow policy.
type CSSDisplay uint8

const (
	CSSDisplayLegacy CSSDisplay = iota
	CSSDisplayInline
	CSSDisplayInlineBlock
	CSSDisplayBlock
	CSSDisplayTable
	CSSDisplayTableRowGroup
	CSSDisplayTableRow
	CSSDisplayTableCell
	CSSDisplayTableCaption
)

func isWhitespaceLabel(u *UI) bool {
	return u.IsType(ElementTypeLabel) && strings.Trim(u.ToLabel().Text(), " \t\r\n\f") == ""
}

func (p *Panel) SetCSSDisplay(display CSSDisplay) {
	if p.PanelData().cssDisplay == display {
		return
	}
	p.PanelData().cssDisplay = display
	p.Base().SetDirty(DirtyTypeLayout)
}
func (p *Panel) SetCSSWidth(width float32) {
	if !p.GetUsesBorderBox() {
		width += float32(p.layout.padding.Horizontal() + p.layout.border.Horizontal())
	}
	if p.CSSDisplay() == CSSDisplayTableCell {
		// Resolve cell widths to CSS layout units before allocating tracks
		// so the table and its first row use the same edges.
		width = matrix.Floor(width*64) / 64
	}
	p.PanelData().cssPreferredSize.SetX(matrix.Float(max(1, width)))
	if used := p.cssUsedSize().X(); used > 0 {
		width = float32(used)
	}
	p.layout.ScaleWidth(max(1, width))
}
func (p *Panel) SetCSSHeight(height float32) {
	if !p.GetUsesBorderBox() {
		height += float32(p.layout.padding.Vertical() + p.layout.border.Vertical())
	}
	p.PanelData().cssPreferredSize.SetY(matrix.Float(max(1, height)))
	if used := p.cssUsedSize().Y(); used > 0 {
		height = float32(used)
	}
	p.layout.ScaleHeight(max(1, height))
}

func (p *Panel) CSSFlexSize() matrix.Vec2 {
	if pe := p.entity.Parent; pe != nil {
		if u := FirstOnEntity(pe); u != nil && !u.IsType(ElementTypeLabel) && u.ToPanel().IsFlex() {
			return p.PanelData().cssAllocatedSize
		}
	}
	return matrix.Vec2{}
}

func (p *Panel) cssUsedSize() matrix.Vec2 {
	pos := p.layout.Positioning()
	if p.entity.Parent == nil || pos == PositioningAbsolute || pos == PositioningFixed {
		return matrix.Vec2{}
	}
	parent := FirstPanelOnEntity(p.entity.Parent)
	if parent == nil || parent.Base().IsType(ElementTypeLabel) {
		return matrix.Vec2{}
	}
	size := p.PanelData().cssAllocatedSize
	switch {
	case parent.IsFlex(), p.CSSDisplay() == CSSDisplayTableCell && parent.CSSDisplay() == CSSDisplayTableRow:
		return size
	case parent.IsGrid() && p.CSSDisplay() != CSSDisplayLegacy:
		// Percentages resolve against the entire grid area. Only auto-sized
		// boxes stretch into the space remaining between the item margins.
		var used matrix.Vec2
		if size.X() > 0 && p.FittingContentWidth() {
			used.SetX(matrix.Float(clampFlexItemSize(p.Base(), true, float32(max(1, size.X()-p.layout.margin.Horizontal())))))
		}
		align := p.layout.AlignSelf()
		if align == FlexAlignAuto {
			align = parent.PanelData().flexAlignItems
		}
		if size.Y() > 0 && p.FittingContentHeight() && align == FlexAlignStretch {
			used.SetY(matrix.Float(clampFlexItemSize(p.Base(), false, float32(max(1, size.Y()-p.layout.margin.Vertical())))))
		}
		return used
	}
	return matrix.Vec2{}
}

// CSSContainingSize supplies the percentage basis for style resolution.
// An in-flow grid item uses its assigned columns, including gaps in a span.
func (p *Panel) CSSContainingSize() matrix.Vec2 {
	if p.entity.Parent == nil {
		return matrix.Vec2{}
	}
	parent := FirstOnEntity(p.entity.Parent)
	if parent == nil {
		return matrix.Vec2{}
	}
	if p.layout.Positioning() == PositioningAbsolute && !p.Base().IsType(ElementTypeLabel) && p.UsesCSSPaint() {
		block := p.CSSAbsoluteContainingBlock()
		if block != nil {
			box := block.layout.PixelSize()
			return matrix.Vec2{box.X() - block.layout.border.Horizontal() - matrix.Float(block.PanelData().cssGutter), box.Y() - block.layout.border.Vertical()}
		}
	}
	size := parent.Layout().ContentSize()
	pos := p.layout.Positioning()
	if !p.Base().IsType(ElementTypeLabel) && !parent.IsType(ElementTypeLabel) &&
		parent.ToPanel().IsGrid() && p.UsesCSSPaint() && pos != PositioningAbsolute && pos != PositioningFixed {
		if area := p.PanelData().cssAllocatedSize.X(); area > 0 {
			size.SetX(area)
		}
	}
	return size
}

// Absolute boxes use the padding box of the nearest positioned, transformed
// or filtered ancestor. The viewport supplies the initial containing block.
func (p *Panel) CSSAbsoluteContainingBlock() *Panel {
	for ancestor := p.entity.Parent; ancestor != nil; ancestor = ancestor.Parent {
		panel := FirstPanelOnEntity(ancestor)
		if panel == nil || panel.Base().IsType(ElementTypeLabel) {
			continue
		}
		if panel.layout.Positioning() != PositioningStatic || panel.PanelData().cssViewport || ancestor.Parent == nil {
			return panel
		}
		if s := panel.paintState(false); s != nil {
			if _, filtered := s.compositingOpacity(); filtered || s.hasTransform() {
				return panel
			}
		}
	}
	return nil
}

func (p *Panel) SetCSSMarginAuto(side int, auto bool) {
	if side < 0 || side >= 4 || p.PanelData().cssMarginAuto[side] == auto {
		return
	}
	p.PanelData().cssMarginAuto[side] = auto
	p.Base().SetDirty(DirtyTypeLayout)
}

func (p *Panel) EnableCSSViewport() {
	pd := p.PanelData()
	pd.cssViewport = true
	if h := p.Base().Host(); h != nil && h.Window != nil {
		p.SetOverflow(OverflowScroll)
		p.SetScrollDirection(PanelScrollDirectionVertical)
	}
}
func (p *Panel) CSSDisplay() CSSDisplay { return p.PanelData().cssDisplay }

func (p *Panel) usesHTMLFlow() bool {
	switch p.CSSDisplay() {
	case CSSDisplayLegacy, CSSDisplayTable, CSSDisplayTableRowGroup, CSSDisplayTableRow:
		return false
	default:
		return !p.IsFlex() && !(p.IsGrid() && p.PanelData().gridColumns > 0)
	}
}

func (p *Panel) usedCSSDisplay() CSSDisplay {
	display := p.CSSDisplay()
	if (display == CSSDisplayInline || display == CSSDisplayInlineBlock) && p.BlockifiesInlineDisplay() {
		return CSSDisplayBlock
	}
	return display
}

// BlockifiesInlineDisplay reports whether layout changes an inline outer box
// to block while preserving its inner formatting context (flow, flex or grid).
func (p *Panel) BlockifiesInlineDisplay() bool {
	pos := p.layout.Positioning()
	if p.UsesCSSPaint() && (pos == PositioningAbsolute || pos == PositioningFixed) {
		return true
	}
	if p.entity.Parent == nil {
		return false
	}
	parent := FirstOnEntity(p.entity.Parent)
	return parent != nil && !parent.IsType(ElementTypeLabel) && (parent.ToPanel().IsFlex() || parent.ToPanel().IsGrid())
}

func (p *Panel) htmlAutoBlockWidth() (float32, bool) {
	if p.layout.Positioning() == PositioningAbsolute || p.layout.Positioning() == PositioningFixed || p.usedCSSDisplay() != CSSDisplayBlock || !p.FittingContentWidth() || p.entity.Parent == nil {
		return 0, false
	}
	pu := FirstOnEntity(p.entity.Parent)
	if pu == nil || pu.IsType(ElementTypeLabel) || pu.ToPanel().IsFlex() || pu.ToPanel().IsGrid() {
		return 0, false
	}
	parent := pu.ToPanel()
	if parent.FittingContentWidth() && parent.cssUsedSize().X() == 0 && (parent.usedCSSDisplay() != CSSDisplayBlock || !parent.htmlDefiniteWidth()) {
		return 0, false
	}
	return float32(max(1, pu.Layout().ContentSize().X()-p.layout.margin.Horizontal())), true
}

// An auto block fills a definite ancestor. Inside a shrink-to-fit inline
// container it instead contributes its intrinsic width to that container.
func (p *Panel) SetInlineMetrics(height, descent, leading float32, verticalAlign, textAlign string) {
	if s := p.paintState(false); s != nil {
		s.lineHeight, s.descent, s.lineLeading, s.verticalAlign, s.textAlign = height, descent, leading, verticalAlign, textAlign
	}
}

// A text inline's background, border and hit box use the font's ascent and
// descent. The extra half-leading above and below belongs to the line box.
func (p *Panel) inlinePaintBounds(height float32) (inkHeight, centerOffsetY float32) {
	pos := p.layout.Positioning()
	if p.usedCSSDisplay() == CSSDisplayInline && p.Base().IsType(ElementTypePanel) && pos != PositioningAbsolute && pos != PositioningFixed {
		if s := p.paintState(false); s != nil && s.lineHeight > 0 && matrix.Abs(height-s.lineHeight) < fractionOfPixel {
			halfLeading := s.lineLeading / 2
			// CSS line metrics floor the leading above the baseline. Shift
			// the paint box up by the remainder in the engine's y-up space.
			return max(0, height-s.lineLeading), halfLeading - matrix.Floor(halfLeading)
		}
	}
	return height, 0
}

// A nonmodal dialog takes its static block position among its siblings.
func (p *Panel) SetDialogStaticPosition(active bool) {
	if s := p.paintState(false); s != nil {
		s.staticDialogPosition = active
	}
}

func inlineBaseline(u *UI, parentDescent float32) (float32, string) {
	h := u.layout.PixelSize().Y()
	if u.IsType(ElementTypeLabel) {
		return float32(h - matrix.Float(parentDescent)), "baseline"
	}
	if s := u.ToPanel().paintState(false); s != nil {
		// Single-line controls align their text with the surrounding line.
		// Their internal editor and caption do not generate DOM line boxes.
		if (u.IsType(ElementTypeSelect) || u.IsType(ElementTypeInput)) && s.lineHeight > 0 {
			insets := u.layout.Padding().Add(u.layout.Border())
			return float32(insets.Top() + (h-insets.Vertical()+matrix.Float(s.lineHeight))/2 - matrix.Float(s.descent)), s.verticalAlign
		}
		if s.lastBaseline > 0 && u.ToPanel().Overflow() == OverflowVisible {
			return s.lastBaseline, s.verticalAlign
		}
		return float32(h + u.layout.margin.Bottom()), s.verticalAlign
	}
	return float32(h), "baseline"
}
func (p *Panel) htmlDefiniteWidth() bool {
	for q := p; q != nil; {
		if !q.FittingContentWidth() || (q.CSSDisplay() == CSSDisplayTableCell && q.cssUsedSize().X() > 0) {
			return true
		}
		if q.layout.Positioning() == PositioningAbsolute || q.layout.Positioning() == PositioningFixed {
			return false
		}
		if q.entity.Parent == nil {
			return true
		}
		if q.usedCSSDisplay() != CSSDisplayBlock {
			return false
		}
		u := FirstOnEntity(q.entity.Parent)
		if u == nil || u.IsType(ElementTypeLabel) {
			break
		}
		if parent := u.ToPanel(); parent.IsFlex() {
			if parent.FlexDirection() == FlexDirectionRow || parent.FlexDirection() == FlexDirectionRowReverse {
				return q.layout.FlexGrow() > 0 || !q.layout.FlexBasisAuto()
			}
			return q.CSSFlexSize().X() > 0
		}
		q = u.ToPanel()
	}
	return false
}
func (p *Panel) htmlAvailableWidth() float32 {
	width := p.layout.ContentSize().X()
	if p.entity.Parent == nil && p.layout.Positioning() != PositioningStatic && p.FittingContentWidth() {
		if h := p.Base().Host(); h != nil && h.Window != nil {
			return max(1, float32(h.Window.GameWidth())-float32(p.layout.Padding().Horizontal())-float32(p.layout.Border().Horizontal()))
		}
	}
	if p.htmlDefiniteWidth() {
		return float32(max(1, width))
	}
	for parent := p.entity.Parent; parent != nil; parent = parent.Parent {
		u := FirstOnEntity(parent)
		if u == nil || u.IsType(ElementTypeLabel) {
			break
		}
		pp := u.ToPanel()
		if parent.Parent == nil && !pp.htmlDefiniteWidth() && pp.Base().Host() != nil {
			return max(1, pp.htmlAvailableWidth()-float32(p.layout.padding.Horizontal()+p.layout.border.Horizontal()+p.layout.margin.Horizontal()))
		}
		if pp.htmlDefiniteWidth() {
			return float32(max(1, u.Layout().ContentSize().X()-p.layout.padding.Horizontal()-p.layout.border.Horizontal()-p.layout.margin.Horizontal()))
		}
	}
	return float32(max(1, width))
}

func collapsedMargin(a, b float32) float32 {
	return max(0, a, b) + min(0, a, b)
}

// movesNeedLayout reports whether an element below a moved element, or below
// a scrolled child of a scroller, must be laid out instead of moving with it
// (see anchoredOutside). A scroller's direct children are placed again by
// the scroll itself.
func movesNeedLayout(tree []*UI, moved []*UI, scrollers []*Panel) bool {
	if len(moved) == 0 && len(scrollers) == 0 {
		return false
	}
	for _, u := range tree {
		if !u.IsActive() || u.IsType(ElementTypeLabel) || u.layout.Positioning() == PositioningStatic {
			continue
		}
		for _, m := range moved {
			if u != m && u.entity.HasParent(&m.entity) && u.anchoredOutside(m, true) {
				return true
			}
		}
		for _, p := range scrollers {
			if u.entity.Parent != &p.entity && u.entity.HasParent(&p.entity) && u.anchoredOutside(p.Base(), false) {
				return true
			}
		}
	}
	return false
}

// anchoredOutside reports whether u, a panel below mover, is placed from
// something that does not move with mover's subtree: fixed and sticky
// elements follow the viewport or their scroll container, and a CSS absolute
// box needs fresh insets unless its containing block moves with it. mover
// moves with its subtree when it was moved, but not when it is a scroller,
// whose children move.
func (u *UI) anchoredOutside(mover *UI, moverMoves bool) bool {
	switch u.layout.Positioning() {
	case PositioningFixed, PositioningSticky:
		return true
	case PositioningAbsolute:
		if !u.ToPanel().UsesCSSPaint() {
			return false
		}
		block := u.ToPanel().CSSAbsoluteContainingBlock()
		if block == nil {
			return true
		}
		if block.Base() == mover {
			return !moverMoves
		}
		return !block.entity.HasParent(&mover.entity)
	}
	return false
}

// A scroll-only clean reuses the settled line breaks and row sizes. Move
// direct flow children once and let their transforms carry descendants.
// When the renderer moves p's content (see Panel.scrollsInPlace), nothing
// derived from the content's world positions needs a refresh, and
// scrollChildren reports true: the scrolled children's subtrees are then
// left out of the elements updated after the move (see
// cleanScratch.updatedElements).
func (p *Panel) scrollChildren() (inPlace bool) {
	p.flags &^= uiBitsScrollPending
	pd := p.PanelData()
	pd.resolveScroll()
	delta := pd.scrollDelta()
	pd.layoutScroll = pd.scroll
	inPlace = p.scrollsInPlace(delta)
	if man := p.man.Value(); man != nil {
		man.native.nodesMoved.Store(true)
	}
	for _, child := range p.entity.Children {
		u := FirstOnEntity(child)
		if u == nil || !u.IsActive() || child.IsDestroyed() {
			continue
		}
		if !p.isScrollBar(u) {
			if delta == (matrix.Vec2{}) || !p.scrollsChild(u) {
				continue
			}
			u.layout.rowLayoutOffset.AddAssign(delta)
		}
		layoutFloating(&u.layout)
		if !inPlace || p.isScrollBar(u) {
			u.refreshMovedSubtree()
		}
	}
	return inPlace
}

// refreshMovedSubtree refreshes what depends on world positions in a subtree
// that moved without layout: it regenerates the scissors, has the panels
// check their visibility against them on their next update, and marks each
// element as a paint target for the Clean pass in progress. Rendering a
// label refreshes its glyph scissors; glyphs follow the label's transform,
// so only text snapped to the pixel grid is rebuilt, and only after a move
// by a fraction of a pixel (see Label.pixelGridChanged).
func (u *UI) refreshMovedSubtree() {
	u.GenerateScissor()
	u.flags |= uiBitsPaintTarget
	if u.IsType(ElementTypeLabel) {
		return
	}
	u.ToPanel().PanelData().flags.setWasDirtied()
	for _, child := range u.entity.Children {
		if c := FirstOnEntity(child); c != nil && c.IsActive() {
			c.refreshMovedSubtree()
		}
	}
}

// htmlLines lends layoutHTMLChildren a buffer for the inline boxes of the
// current line. HTML blocks lay out on several workers at once, so each call
// borrows its own.
var htmlLines scratchList[[]*UI]

// HTML flow is opt-in cold panel state; native pooled UI keeps flowRow.
func (p *Panel) layoutHTMLChildren(offset matrix.Vec2) matrix.Vec2 {
	lineBuf := htmlLines.get()
	line := (*lineBuf)[:0]
	defer func() {
		clear(line[:cap(line)])
		*lineBuf = line[:0]
		htmlLines.put(lineBuf)
	}()
	left := offset.X() + p.layout.padding.Left() + p.layout.border.Left()
	y := offset.Y() + p.layout.padding.Top() + p.layout.border.Top()
	area := p.htmlAvailableWidth()
	own := p.paintState(false)
	adjoins := own != nil && !p.entity.IsRoot() && p.CSSDisplay() == CSSDisplayBlock && p.Overflow() == OverflowVisible && p.layout.Positioning() != PositioningAbsolute && p.layout.Positioning() != PositioningFixed
	if own != nil {
		own.adjoiningTop, own.adjoiningBottom = 0, 0
	}
	hasFlow := false
	maxWidth := float32(0)
	var pendingSpace *UI
	previousBlock := false
	previousBottom := float32(0)
	lineWidth, lineHeight := float32(0), float32(0)
	markerAdvance := insideMarkerAdvance(own)
	if markerAdvance > 0 {
		lineWidth, lineHeight = markerAdvance, own.lineHeight
	}
	flush := func() {
		x := left + matrix.Float(markerAdvance)
		state := p.paintState(false)
		if state != nil {
			// Align in this block's allocated content box. The wider space
			// used to measure a shrink-to-fit ancestor is not its line box.
			lineArea := p.layout.ContentSize().X()
			switch state.textAlign {
			case "right", "end":
				x += lineArea - matrix.Float(lineWidth)
			case "center":
				freeUnits := matrix.Round((lineArea - matrix.Float(lineWidth)) * 64)
				x += matrix.Floor(freeUnits/2) / 64
			}
		}
		ascent, descent := float32(0), float32(0)
		if state != nil && len(line) > 0 {
			ascent, descent = state.lineHeight-state.descent, state.descent
			for _, u := range line {
				b, align := inlineBaseline(u, state.descent)
				m := u.layout.margin
				switch align {
				case "top", "bottom", "middle", "text-top", "text-bottom":
					continue
				}
				ascent = max(ascent, b+float32(m.Top()))
				descent = max(descent, float32(u.layout.PixelSize().Y()+m.Bottom()-matrix.Float(b)))
			}
			lineHeight = max(lineHeight, ascent+descent)
			state.lastBaseline = float32(y - offset.Y() + matrix.Float(ascent))
		}
		for _, u := range line {
			m := u.layout.margin
			dy := m.Top()
			if state != nil {
				b, align := inlineBaseline(u, state.descent)
				switch align {
				case "top", "text-top":
				case "middle":
					dy += (matrix.Float(lineHeight) - u.layout.PixelSize().Y() - m.Vertical()) / 2
				case "bottom", "text-bottom":
					dy = matrix.Float(lineHeight) - u.layout.PixelSize().Y() - m.Bottom()
				default:
					dy = matrix.Float(ascent - b)
				}
			}
			u.layout.SetRowLayoutOffset(matrix.Vec2{x + m.Left(), y + dy})
			x += u.layout.PixelSize().X() + m.Horizontal()
		}
		maxWidth = max(maxWidth, lineWidth)
		y += matrix.Float(lineHeight)
		line = line[:0]
		pendingSpace = nil
		lineWidth = 0
		lineHeight = 0
		markerAdvance = 0
	}
	for _, kid := range p.entity.Children {
		if !kid.IsActive() || kid.IsDestroyed() {
			continue
		}
		u := FirstOnEntity(kid)
		if u == nil {
			continue
		}
		if u.IsType(ElementTypeLabel) {
			// A stretched, absolute control label gets both dimensions from
			// its parent. Measuring it as inline text would undo that layout.
			if u.layout.Positioning() == PositioningAbsolute && u.layout.stylizerControlsSize() {
				continue
			}
			label := u.ToLabel()
			width := area + fractionOfPixel
			if !label.LabelData().wordWrap {
				width = math.MaxFloat32
			}
			measured := label.measure(width)
			if label.LabelData().textOverflowEllipsis && !label.LabelData().wordWrap {
				measured[0] = min(measured.X(), matrix.Float(area))
			}
			u.layout.Scale(float32(max(1, measured.X())), float32(max(1, measured.Y())))
		}
		if pos := u.layout.Positioning(); pos == PositioningAbsolute || pos == PositioningFixed {
			if !u.IsType(ElementTypeLabel) {
				if state := u.ToPanel().paintState(false); state != nil && state.staticDialogPosition {
					x := left + (matrix.Float(area)-u.layout.PixelSize().X())/2
					u.layout.SetRowLayoutOffset(matrix.Vec2{x - p.layout.Border().Left(), y + matrix.Float(lineHeight) - p.layout.Border().Top()})
				}
			}
			continue
		}
		if isWhitespaceLabel(u) {
			if len(line) > 0 {
				pendingSpace = u
			}
			continue
		}
		block := !u.IsType(ElementTypeLabel) && (u.ToPanel().CSSDisplay() == CSSDisplayBlock || u.ToPanel().CSSDisplay() == CSSDisplayTable)
		m := u.layout.margin
		if block {
			collapse := u.ToPanel().CSSDisplay() == CSSDisplayBlock && !u.ToPanel().IsFlex() && !u.ToPanel().IsGrid()
			if child := u.ToPanel().paintState(false); collapse && child != nil {
				m[1] = matrix.Float(collapsedMargin(float32(m.Top()), child.adjoiningTop))
				m[3] = matrix.Float(collapsedMargin(float32(m.Bottom()), child.adjoiningBottom))
			}
			if !hasFlow && collapse && adjoins && p.layout.border.Top()+p.layout.padding.Top() == 0 {
				own.adjoiningTop = float32(m.Top())
				m[1] = 0
			}
			if previousBlock && collapse {
				y += matrix.Float(collapsedMargin(previousBottom, float32(m.Top())) - previousBottom - float32(m.Top()))
			}
			previousBlock = collapse
			previousBottom = float32(m.Bottom())
			flush()
			if w, ok := u.ToPanel().htmlAutoBlockWidth(); ok {
				u.layout.ScaleWidth(w)
			}
			x := left + m.Left()
			extra := max(0, area-float32(u.layout.PixelSize().X())-float32(m.Horizontal()))
			auto := u.ToPanel().PanelData().cssMarginAuto
			if auto[0] {
				if auto[2] {
					x += matrix.Float(extra * .5)
				} else {
					x += matrix.Float(extra)
				}
			}
			u.layout.SetRowLayoutOffset(matrix.Vec2{x, y + m.Top()})
			if own := p.paintState(false); own != nil {
				if child := u.ToPanel().paintState(false); child != nil && child.lastBaseline > 0 {
					own.lastBaseline = float32(y + m.Top() - offset.Y() + matrix.Float(child.lastBaseline))
				}
			}
			size := u.layout.PixelSize()
			width := size.X()
			if preferred := u.ToPanel().PanelData().cssPreferredSize.X(); p.FittingContentWidth() && !p.htmlDefiniteWidth() && u.ToPanel().FittingContentWidth() && preferred > 0 {
				width = preferred
			}
			maxWidth = max(maxWidth, float32(width+m.Horizontal()))
			y += size.Y() + m.Vertical()
			hasFlow = true
		} else {
			hasFlow = true
			previousBlock = false
			size := u.layout.PixelSize()
			w := size.X() + m.Horizontal()
			spaceWidth := float32(0)
			if pendingSpace != nil {
				spaceWidth = float32(pendingSpace.layout.PixelSize().X())
			}
			if len(line) > 0 && lineWidth+spaceWidth+float32(w) > area+fractionOfPixel {
				flush()
				spaceWidth = 0
			}
			if pendingSpace != nil && len(line) > 0 {
				line = append(line, pendingSpace)
				lineWidth += spaceWidth
			}
			pendingSpace = nil
			line = append(line, u)
			lineWidth += float32(w)
			lineHeight = max(lineHeight, float32(size.Y()+m.Vertical()))
		}
	}
	flush()
	if previousBlock && adjoins && p.FittingContentHeight() && p.layout.padding.Bottom()+p.layout.border.Bottom() == 0 {
		own.adjoiningBottom = previousBottom
		y -= matrix.Float(previousBottom)
	}
	return matrix.NewVec2(maxWidth, y-offset.Y())
}
