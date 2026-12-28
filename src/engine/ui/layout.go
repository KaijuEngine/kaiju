/******************************************************************************/
/* layout.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

const (
	fractionOfPixel = 0.2
)

type Positioning = int
type FlexAlign = int

const (
	PositioningStatic = Positioning(iota)
	PositioningAbsolute
	PositioningFixed
	PositioningRelative
	PositioningSticky
)

const (
	FlexAlignAuto = FlexAlign(iota)
	FlexAlignStart
	FlexAlignEnd
	FlexAlignCenter
	FlexAlignStretch
)

type Layout struct {
	offset           matrix.Vec2
	rowLayoutOffset  matrix.Vec2
	innerOffset      matrix.Vec4
	localInnerOffset matrix.Vec4
	z                float32
	// pixelSize is the element's size in pixels, which layout also writes to
	// its transform as the world scale. Reading it here keeps layout, scissor
	// and hit tests from decomposing world matrices (see SyncPixelSizes).
	pixelSize        matrix.Vec2
	ui               *UI
	border           matrix.Vec4
	padding          matrix.Vec4
	margin           matrix.Vec4
	gridRowStart     int
	gridRowEnd       int
	gridColumnStart  int
	gridColumnEnd    int
	flexGrow         float32
	flexShrink       float32
	flexBasis        float32
	flexBasisAuto    bool
	flexBasisPercent bool
	flexOrder        int
	alignSelf        FlexAlign
	positioning      Positioning
	Stylizer         LayoutStylizer
	runningStylizer  bool
}

// A hidden box can still be one pixel wide or tall when its styles change.
// Removing its old padding or border can give it a negative scale and
// leave descendants mirrored even after the box is laid out again.
func (l *Layout) adjustBoxSize(dx, dy float32) {
	ps := l.PixelSize()
	l.Scale(float32(max(1, ps.Width()+matrix.Float(dx))), float32(max(1, ps.Height()+matrix.Float(dy))))
}

func (l *Layout) ClearStyles() {
	if l.padding.Horizontal() != 0 || l.padding.Vertical() != 0 ||
		l.border.Horizontal() != 0 || l.border.Vertical() != 0 {
		insets := l.padding.Add(l.border)
		l.adjustBoxSize(float32(-insets.Horizontal()), float32(-insets.Vertical()))
	}
	l.offset = matrix.Vec2{}
	l.rowLayoutOffset = matrix.Vec2{}
	l.innerOffset = matrix.Vec4{}
	l.localInnerOffset = matrix.Vec4{}
	l.z = 0
	l.border = matrix.Vec4{}
	l.padding = matrix.Vec4{}
	l.margin = matrix.Vec4{}
	l.gridRowStart = 0
	l.gridRowEnd = 0
	l.gridColumnStart = 0
	l.gridColumnEnd = 0
	l.flexGrow = 0
	l.flexShrink = 1
	l.flexBasis = 0
	l.flexBasisAuto = true
	l.flexBasisPercent = false
	l.flexOrder = 0
	l.alignSelf = FlexAlignAuto
	l.positioning = PositioningStatic
}

// PixelSize returns the element's size in pixels: the X and Y of its world
// scale, as last set by layout.
func (l *Layout) PixelSize() matrix.Vec2 { return l.pixelSize }

func (l *Layout) Ui() *UI { return l.ui }

func (l *Layout) CalcOffset() matrix.Vec2 {
	return l.rowLayoutOffset.Add(l.offset)
}

// SetOffset moves the element by (x, y) pixels from where layout places it.
// Its descendants move with it. A panel that scrolls absolute children
// updates its scroll range when one moves (see UI.offsetChanged).
func (l *Layout) SetOffset(x, y float32) {
	if matrix.Vec2ApproxTo(l.offset, matrix.NewVec2(x, y), fractionOfPixel) {
		return
	}
	l.offset.SetX(matrix.Float(x))
	l.offset.SetY(matrix.Float(y))
	l.ui.offsetChanged()
}

func (l *Layout) SetOffsetX(x float32) {
	if matrix.ApproxTo(l.offset.X(), matrix.Float(x), fractionOfPixel) {
		return
	}
	l.offset.SetX(matrix.Float(x))
	l.ui.offsetChanged()
}

func (l *Layout) SetOffsetY(y float32) {
	if matrix.ApproxTo(l.offset.Y(), matrix.Float(y), fractionOfPixel) {
		return
	}
	l.offset.SetY(matrix.Float(y))
	l.ui.offsetChanged()
}

func (l *Layout) SetInnerOffset(left, top, right, bottom float32) {
	io := matrix.NewVec4(left, top, right, bottom)
	if matrix.Vec4ApproxTo(l.innerOffset, io, fractionOfPixel) {
		return
	}
	l.innerOffset = io
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetInnerOffsetLeft(offset float32) {
	if matrix.Approx(l.innerOffset.X(), matrix.Float(offset)) {
		return
	}
	l.innerOffset.SetX(matrix.Float(offset))
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetInnerOffsetTop(offset float32) {
	if matrix.Approx(l.innerOffset[matrix.Vy], matrix.Float(offset)) {
		return
	}
	l.innerOffset.SetY(matrix.Float(offset))
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetInnerOffsetRight(offset float32) {
	if matrix.Approx(l.innerOffset.Right(), matrix.Float(offset)) {
		return
	}
	l.innerOffset.SetRight(matrix.Float(offset))
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetInnerOffsetBottom(offset float32) {
	if matrix.Approx(l.innerOffset.Bottom(), matrix.Float(offset)) {
		return
	}
	l.innerOffset.SetBottom(matrix.Float(offset))
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) LocalInnerOffset() matrix.Vec4 {
	return l.localInnerOffset
}

func (l *Layout) SetLocalInnerOffset(left, top, right, bottom float32) {
	if matrix.Vec4ApproxTo(l.localInnerOffset, matrix.NewVec4(left, top, right, bottom), fractionOfPixel) {
		return
	}
	l.localInnerOffset = matrix.NewVec4(left, top, right, bottom)
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) InnerOffset() matrix.Vec4 {
	return matrix.Vec4{
		l.localInnerOffset.Left() + l.innerOffset.Left(),
		l.localInnerOffset.Top() + l.innerOffset.Top(),
		l.localInnerOffset.Right() + l.innerOffset.Right(),
		l.localInnerOffset.Bottom() + l.innerOffset.Bottom(),
	}
}

func (l *Layout) Scale(width, height float32) bool {
	ps := l.PixelSize()
	if matrix.Vec2ApproxTo(ps, matrix.NewVec2(width, height), fractionOfPixel) {
		return false
	}
	if matrix.Approx(width, 0) || matrix.Approx(height, 0) {
		return false
	}
	if !l.setPixelSize(width, height) {
		return false
	}
	l.ui.layoutChanged(DirtyTypeResize)
	return true
}

func (l *Layout) ScaleWidth(width float32) bool {
	ps := l.PixelSize()
	if matrix.ApproxTo(ps[matrix.Vx], matrix.Float(width), fractionOfPixel) {
		return false
	}
	if matrix.Approx(width, 0) {
		return false
	}
	if !l.setPixelSize(width, float32(ps.Height())) {
		return false
	}
	l.prepare()
	l.ui.layoutChanged(DirtyTypeResize)
	return true
}

func (l *Layout) ScaleHeight(height float32) bool {
	ps := l.PixelSize()
	if matrix.ApproxTo(ps.Y(), matrix.Float(height), fractionOfPixel) {
		return false
	}
	if matrix.Approx(height, 0) {
		return false
	}
	if !l.setPixelSize(float32(ps.Width()), height) {
		return false
	}
	l.prepare()
	l.ui.layoutChanged(DirtyTypeResize)
	return true
}

func (l *Layout) setPixelSize(width, height float32) bool {
	entity := l.ui.Entity()
	size := matrix.NewVec3(width, height, 1)
	if entity.Parent != nil {
		parentScale := parentWorldScale(entity.Parent)
		if matrix.Approx(parentScale.X(), 0) || matrix.Approx(parentScale.Y(), 0) {
			return false
		}
		size.DivideAssign(parentScale)
	}
	// A large parent can shrink a visible pixel delta below SetScale's
	// local tolerance. Re-dirtying that unchanged transform never converges.
	if entity.Transform.Scale().Equals(size) {
		return false
	}
	// Children keep their world scale, so their pixel sizes stay valid.
	entity.Transform.ScaleWithoutChildren(size)
	l.pixelSize = matrix.NewVec2(width, height)
	return true
}

// parentWorldScale returns the world scale of an element's parent entity. A
// UI parent's world scale is its pixel size (layout keeps the Z scale of UI at
// 1). A UI tree can also hang off a non-UI entity, which is read from its
// transform.
func parentWorldScale(parent *engine.Entity) matrix.Vec3 {
	if pui := FirstOnEntity(parent); pui != nil {
		return matrix.Vec3{pui.layout.pixelSize.X(), pui.layout.pixelSize.Y(), 1}
	}
	return parent.Transform.WorldScale()
}

// SyncPixelSizes re-reads the pixel size of ui and of every element below it
// from their transforms. Layout keeps pixel sizes current on its own; this is
// only needed after code outside layout changes world scales, by scaling a UI
// entity's transform directly or by rescaling a non-UI entity that a UI tree
// is attached to. Either rescales everything below, so call it on the topmost
// element affected, then dirty it so layout runs with the new sizes.
func (ui *UI) SyncPixelSizes() {
	ui.layout.pixelSize = ui.entity.Transform.WorldScale().AsVec2()
	for _, child := range ui.entity.Children {
		if cui := FirstOnEntity(child); cui != nil {
			cui.SyncPixelSizes()
		}
	}
}

func (l *Layout) Positioning() Positioning { return l.positioning }
func (l *Layout) Border() matrix.Vec4      { return l.border }
func (l *Layout) Padding() matrix.Vec4     { return l.padding }
func (l *Layout) Margin() matrix.Vec4      { return l.margin }
func (l *Layout) Offset() matrix.Vec2      { return matrix.Vec2{l.offset.X(), l.offset.Y()} }
func (l *Layout) GridRowStart() int        { return l.gridRowStart }
func (l *Layout) GridRowEnd() int          { return l.gridRowEnd }
func (l *Layout) GridColumnStart() int     { return l.gridColumnStart }
func (l *Layout) GridColumnEnd() int       { return l.gridColumnEnd }
func (l *Layout) FlexGrow() float32        { return l.flexGrow }
func (l *Layout) FlexShrink() float32      { return l.flexShrink }
func (l *Layout) FlexBasis() float32       { return l.flexBasis }
func (l *Layout) FlexBasisAuto() bool      { return l.flexBasisAuto }
func (l *Layout) FlexBasisPercent() bool   { return l.flexBasisPercent }
func (l *Layout) FlexOrder() int           { return l.flexOrder }
func (l *Layout) AlignSelf() FlexAlign     { return l.alignSelf }

func (l *Layout) SetFlexGrow(grow float32) {
	if grow < 0 {
		grow = 0
	}
	if matrix.Approx(l.flexGrow, grow) {
		return
	}
	l.flexGrow = grow
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetFlexShrink(shrink float32) {
	if shrink < 0 {
		shrink = 0
	}
	if matrix.Approx(l.flexShrink, shrink) {
		return
	}
	l.flexShrink = shrink
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetFlexBasisAuto() {
	if l.flexBasisAuto && matrix.Approx(l.flexBasis, 0) && !l.flexBasisPercent {
		return
	}
	l.flexBasis = 0
	l.flexBasisAuto = true
	l.flexBasisPercent = false
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetFlexBasis(basis float32, percent bool) {
	if basis < 0 {
		basis = 0
	}
	if !l.flexBasisAuto && matrix.Approx(l.flexBasis, basis) && l.flexBasisPercent == percent {
		return
	}
	l.flexBasis = basis
	l.flexBasisAuto = false
	l.flexBasisPercent = percent
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetFlexOrder(order int) {
	if l.flexOrder == order {
		return
	}
	l.flexOrder = order
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetAlignSelf(align FlexAlign) {
	if l.alignSelf == align {
		return
	}
	l.alignSelf = align
	l.ui.layoutChanged(DirtyTypeLayout)
}

// maxGridLine is the largest grid line an item can name. Grid placement keeps
// a dense occupancy map of rows times columns, so an unbounded line number
// (grid-row: 100000) would reserve memory for every cell before it. Browsers
// clamp lines the same way; the CSS Grid spec leaves the limit to the agent.
const maxGridLine = 1000

func (l *Layout) SetGridRow(start, end int) {
	start, end = clampGridLines(start, end)
	if l.gridRowStart == start && l.gridRowEnd == end {
		return
	}
	l.gridRowStart = start
	l.gridRowEnd = end
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) SetGridColumn(start, end int) {
	start, end = clampGridLines(start, end)
	if l.gridColumnStart == start && l.gridColumnEnd == end {
		return
	}
	l.gridColumnStart = start
	l.gridColumnEnd = end
	l.ui.layoutChanged(DirtyTypeLayout)
}

// clampGridLines keeps a grid placement's start and end lines within
// [0, maxGridLine], where 0 means the side is auto.
func clampGridLines(start, end int) (int, int) {
	return min(max(start, 0), maxGridLine), min(max(end, 0), maxGridLine)
}

func (l *Layout) SetBorder(left, top, right, bottom float32) {
	b := matrix.NewVec4(left, top, right, bottom)
	if matrix.Vec4ApproxTo(l.border, b, fractionOfPixel) {
		return
	}
	old := l.border
	l.border = b
	l.adjustBoxSize(float32(b.Horizontal()-old.Horizontal()), float32(b.Vertical()-old.Vertical()))
	l.ui.layoutChanged(DirtyTypeResize)
}

func (l *Layout) SetPadding(left, top, right, bottom float32) {
	newPadding := matrix.NewVec4(left, top, right, bottom)
	if matrix.Vec4ApproxTo(l.padding, newPadding, fractionOfPixel) {
		return
	}
	old := l.padding
	l.padding = newPadding
	l.adjustBoxSize(float32(newPadding.Horizontal()-old.Horizontal()), float32(newPadding.Vertical()-old.Vertical()))
	l.ui.layoutChanged(DirtyTypeResize)
}

func (l *Layout) SetMargin(left, top, right, bottom float32) {
	m := matrix.NewVec4(left, top, right, bottom)
	if matrix.Vec4ApproxTo(m, l.margin, fractionOfPixel) {
		return
	}
	l.margin = m
	l.ui.layoutChanged(DirtyTypeResize)
}

func (l *Layout) Z() float32 {
	return l.z
}

func (l *Layout) SetZ(z float32) {
	l.z = z
}

func (l *Layout) SetPositioning(pos Positioning) {
	if l.positioning != pos {
		l.positioning = pos
		l.SetInnerOffset(0, 0, 0, 0)
		l.SetRowLayoutOffset(matrix.Vec2Zero())
		l.ui.SetDirty(DirtyTypeLayout)
	}
}

func (l *Layout) ContentSize() matrix.Vec2 {
	ps := l.PixelSize()
	gutter := float32(0)
	if l.ui != nil && l.ui.elmData != nil && !l.ui.IsType(ElementTypeLabel) {
		gutter = l.ui.ToPanel().PanelData().cssGutter
	}
	return matrix.NewVec2(ps.X()-l.padding.Horizontal()-l.border.Horizontal()-matrix.Float(gutter),
		ps.Y()-l.padding.Vertical()-l.border.Vertical())
}

func (l *Layout) SetRowLayoutOffset(offset matrix.Vec2) {
	if matrix.Vec2ApproxTo(l.rowLayoutOffset, offset, fractionOfPixel) {
		return
	}
	l.rowLayoutOffset = offset
	// Layout, not Generated: a move must not rebuild text. Glyph drawings
	// follow the label's transform (their models are relative to it), and
	// Clean runs every element's render after layout, which refreshes the
	// glyph scissors. Text snapped to the pixel grid rebuilds itself when a
	// move changes its sub-pixel phase (Label.pixelGridChanged).
	l.ui.layoutChanged(DirtyTypeLayout)
}

func (l *Layout) update() {
	l.prepare()
	layoutFloating(l)
}

func (l *Layout) totalOffsetBounds() matrix.Vec4 {
	offset := l.CalcOffset()
	if l.positioning == PositioningAbsolute && !l.ui.Entity().IsRoot() {
		if parentUI := FirstOnEntity(l.ui.Entity().Parent); parentUI != nil {
			border := parentUI.Layout().Border()
			offset.SetX(offset.X() + border.Left())
			offset.SetY(offset.Y() + border.Top())
		}
	}
	return matrix.Vec4{
		offset.X(),
		offset.Y(),
		offset.X(),
		offset.Y(),
	}
}

func al(edges matrix.Vec4, w float32, size matrix.Vec2) matrix.Float {
	return -matrix.Float(w)*0.5 + size.X()*0.5 + edges.Left()
}

func at(edges matrix.Vec4, h float32, size matrix.Vec2) matrix.Float {
	return matrix.Float(h)*0.5 - size.Y()*0.5 - edges.Top()
}

func anchorTopLeft(self *Layout, w, h float32, size matrix.Vec2) matrix.Vec4 {
	edges := self.totalOffsetBounds()
	inner := self.InnerOffset()
	return matrix.Vec4{al(edges, w, size) + inner.Left(), at(edges, h, size) + inner.Top(), 0, 0}
}

func layoutFloating(self *Layout) {
	t := &self.ui.Entity().Transform
	s := self.PixelSize()
	bounds := self.bounds()
	pos := anchorTopLeft(self, float32(bounds.X()), float32(bounds.Y()), s)
	pos.SetZ(matrix.Float(self.z + 0.01))
	t.SetPosition(pos.AsVec3())
}

// ApplyStyleSample lets property setters update geometry together before the
// manager cleans the root. Layout will resolve the same values during stabilization.
func (l *Layout) ApplyStyleSample(apply func()) {
	previous := l.runningStylizer
	l.runningStylizer = true
	defer func() { l.runningStylizer = previous }()
	apply()
}

func (l *Layout) prepare() {
	switch l.ui.elmType {
	case ElementTypeInput:
		if l.runningStylizer {
			l.ui.ToInput().onLayoutUpdating()
		} else {
			l.runningStylizer = true
			l.ui.ToInput().onLayoutUpdating()
			l.runningStylizer = false
		}
	case ElementTypeTextArea:
		if l.runningStylizer {
			l.ui.ToTextArea().onLayoutUpdating()
		} else {
			l.runningStylizer = true
			l.ui.ToTextArea().onLayoutUpdating()
			l.runningStylizer = false
		}
	case ElementTypeSlider:
		if l.runningStylizer {
			l.ui.ToSlider().onLayoutUpdating()
		} else {
			l.runningStylizer = true
			l.ui.ToSlider().onLayoutUpdating()
			l.runningStylizer = false
		}
	case ElementTypeProgressBar:
		if l.runningStylizer {
			l.ui.ToProgressBar().onLayoutUpdating()
		} else {
			l.runningStylizer = true
			l.ui.ToProgressBar().onLayoutUpdating()
			l.runningStylizer = false
		}
	case ElementTypeVirtualList:
		if l.runningStylizer {
			l.ui.ToVirtualList().onLayoutUpdating()
		} else {
			l.runningStylizer = true
			l.ui.ToVirtualList().onLayoutUpdating()
			l.runningStylizer = false
		}
	}
	if !l.runningStylizer && l.Stylizer != nil {
		l.runningStylizer = true
		l.Stylizer.ProcessStyle(l)
		l.runningStylizer = false
	}
}

func (l *Layout) bounds() matrix.Vec2 {
	if l.ui.Entity().IsRoot() {
		w := l.ui.Host().Window
		return matrix.Vec2{
			matrix.Float(w.GameWidth()),
			matrix.Float(w.GameHeight()),
		}
	} else {
		return parentWorldScale(l.ui.Entity().Parent).AsVec2()
	}
}

func (l *Layout) initialize(ui *UI) {
	l.ui = ui
	l.pixelSize = ui.entity.Transform.WorldScale().AsVec2()
	l.flexShrink = 1
	l.flexBasisAuto = true
	l.alignSelf = FlexAlignAuto
	//l.prepare()
	//l.update()
}
