package ui

import (
	"kaijuengine.com/matrix"
	"math"
)

// Table tracks belong to the formatting context. Rows, groups and cells keep
// their pooled UI boxes for styling, paint order, event handling and clipping.
type tableLayoutState struct {
	captionTop, captionAfter       float32
	fixed, collapse, captionBottom bool
	spacing                        matrix.Vec2
	rows, captions                 []*Panel
	columns                        []float32
}

func (p *Panel) tableState() *tableLayoutState {
	pd := p.PanelData()
	if pd.cssTable == nil {
		pd.cssTable = new(tableLayoutState)
	}
	return pd.cssTable
}
func (p *Panel) SetTableFixed(v bool)    { p.tableState().fixed = v }
func (p *Panel) SetTableCollapse(v bool) { p.tableState().collapse = v }
func (p *Panel) SetCaptionBottom(v bool) { p.tableState().captionBottom = v }
func (p *Panel) SetTableSpacing(x, y float32) {
	p.tableState().spacing = matrix.NewVec2(x, y)
}

func eachTableChild(p *Panel, visit func(*Panel)) {
	for _, ent := range p.entity.Children {
		u := FirstOnEntity(ent)
		if u != nil && u.IsActive() && !u.IsType(ElementTypeLabel) {
			visit(u.ToPanel())
		}
	}
}

func cellIntrinsicWidth(p *Panel) float32 {
	var width float32
	for _, ent := range p.entity.Children {
		u := FirstOnEntity(ent)
		if u == nil || !u.IsActive() || u.layout.Positioning() == PositioningAbsolute {
			continue
		}
		if u.IsType(ElementTypeLabel) {
			width += float32(u.ToLabel().measure(math.MaxFloat32).X())
		} else {
			width += float32(u.layout.PixelSize().X() + u.layout.margin.Horizontal())
		}
	}
	return width + float32(p.layout.padding.Horizontal()) + float32(p.layout.border.Horizontal())
}

// In fixed layout the first row's specified cell widths establish the tracks.
// The remaining tracks share the unassigned space. With no auto tracks, extra
// space is distributed in proportion to the specified widths.
func distributeFixedColumns(columns []float32, available float32) float32 {
	specified := float32(0)
	auto := 0
	for _, width := range columns {
		specified += width
		if width == 0 {
			auto++
		}
	}
	remaining := max(0, available-specified)
	for i, width := range columns {
		if auto > 0 {
			if width == 0 {
				share := matrix.Floor(remaining/float32(auto)*64) / 64
				columns[i] = share
				remaining -= share
				auto--
			}
		} else if remaining > 0 && specified > 0 {
			share := matrix.Floor(remaining*(width/specified)*64) / 64
			columns[i] += share
			remaining -= share
			specified -= width
		}
	}
	var result float32
	for _, width := range columns {
		result += width
	}
	return result
}

func (p *Panel) layoutTable(offset matrix.Vec2) matrix.Vec2 {
	t := p.tableState()
	t.rows = t.rows[:0]
	t.captions = t.captions[:0]
	eachTableChild(p, func(child *Panel) {
		switch child.CSSDisplay() {
		case CSSDisplayTableCaption:
			t.captions = append(t.captions, child)
		case CSSDisplayTableRow:
			t.rows = append(t.rows, child)
		case CSSDisplayTableRowGroup:
			eachTableChild(child, func(row *Panel) {
				if row.CSSDisplay() == CSSDisplayTableRow {
					t.rows = append(t.rows, row)
				}
			})
		}
	})
	if len(t.rows) == 0 && len(t.captions) == 0 {
		return p.layoutHTMLChildren(offset)
	}
	t.columns = t.columns[:0]
	gap := t.spacing
	if t.collapse {
		gap = matrix.Vec2{}
	}
	fixed := t.fixed && !p.FittingContentWidth()
	for r, row := range t.rows {
		col := 0
		eachTableChild(row, func(cell *Panel) {
			if cell.CSSDisplay() != CSSDisplayTableCell {
				return
			}
			if col == len(t.columns) {
				t.columns = append(t.columns, 0)
			}
			if !fixed {
				t.columns[col] = max(t.columns[col], cellIntrinsicWidth(cell))
			} else if r == 0 && !cell.FittingContentWidth() {
				t.columns[col] = float32(cell.PanelData().cssPreferredSize.X())
			}
			col++
		})
	}
	width := gap.X() * matrix.Float(len(t.columns)+1)
	for _, column := range t.columns {
		width += matrix.Float(column)
	}
	if !p.FittingContentWidth() && len(t.columns) > 0 {
		available := p.layout.ContentSize().X()
		if fixed {
			spacing := gap.X() * matrix.Float(len(t.columns)+1)
			width = spacing + matrix.Float(distributeFixedColumns(t.columns, float32(available-spacing)))
		} else if available > width {
			extra := (available - width) / matrix.Float(len(t.columns))
			for i := range t.columns {
				t.columns[i] += float32(extra)
			}
			width = available
		}
	}
	left := offset.X() + p.layout.border.Left() + p.layout.padding.Left()
	rowLeft := left + gap.X()
	rowWidth := max(1, width-2*gap.X())
	y := offset.Y()
	positionCaptions := func(bottom bool) float32 {
		start := y
		for _, c := range t.captions {
			if c.tableState().captionBottom != bottom {
				continue
			}
			c.DontFitContentWidth()
			c.layout.ScaleWidth(float32(max(1, width+p.layout.border.Horizontal()+p.layout.padding.Horizontal())))
			c.layout.SetRowLayoutOffset(matrix.Vec2{offset.X(), y})
			y += c.layout.PixelSize().Y()
		}
		return float32(y - start)
	}
	t.captionTop = positionCaptions(false)
	y += p.layout.border.Top() + p.layout.padding.Top() + gap.Y()
	var group *Panel
	var groupStart float32
	finishGroup := func() {
		if group != nil {
			group.layout.Scale(float32(rowWidth), float32(max(1, y-matrix.Float(groupStart)-gap.Y())))
		}
	}
	for _, row := range t.rows {
		parent := FirstPanelOnEntity(row.entity.Parent)
		if parent == p {
			parent = nil
		}
		if parent != group {
			finishGroup()
			group = parent
			groupStart = float32(y)
			if group != nil {
				group.layout.SetRowLayoutOffset(matrix.Vec2{rowLeft, y})
			}
		}
		pos := matrix.Vec2{rowLeft, y}
		if group != nil {
			pos = matrix.Vec2{0, y - matrix.Float(groupStart)}
		}
		row.layout.SetRowLayoutOffset(pos)
		x, h, col := float32(0), float32(1), 0
		eachTableChild(row, func(cell *Panel) {
			if cell.CSSDisplay() != CSSDisplayTableCell {
				return
			}
			w := t.columns[col]
			cell.PanelData().cssAllocatedSize.SetX(matrix.Float(max(1, w)))
			cell.layout.ScaleWidth(max(1, w))
			cell.layout.SetRowLayoutOffset(matrix.NewVec2(x, 0))
			h = max(h, float32(cell.layout.PixelSize().Y()))
			x += w + float32(gap.X())
			col++
		})
		row.layout.Scale(float32(rowWidth), h)
		y += matrix.Float(h + float32(gap.Y()))
	}
	finishGroup()
	bottom := p.layout.border.Bottom() + p.layout.padding.Bottom()
	y += bottom
	t.captionAfter = positionCaptions(true)
	y -= bottom // the panel adds its bottom edges once when resolving the wrapper
	return matrix.Vec2{width, y - offset.Y()}
}

// Captions occupy space in the wrapper. Table borders and backgrounds paint
// only around its grid, while HTML metrics and pointer events use the wrapper.
func (p *Panel) paintSizeAndCenter() (matrix.Vec2, matrix.Vec3) {
	size, center := p.layout.PixelSize(), p.entity.Transform.WorldPosition()
	height, offset := p.inlinePaintBounds(float32(size.Y()))
	size.SetY(matrix.Float(height))
	center[1] += matrix.Float(offset)
	if t := p.PanelData().cssTable; t != nil && len(t.captions) > 0 {
		size.SetY(max(1, size.Y()-matrix.Float(t.captionTop)-matrix.Float(t.captionAfter)))
		center.SetY(center.Y() + matrix.Float((t.captionAfter-t.captionTop)*.5))
	}
	return size, center
}
