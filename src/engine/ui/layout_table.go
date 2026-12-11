package ui

import "kaijuengine.com/matrix"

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
func (p *Panel) SetTableFixed(v bool)         { p.tableState().fixed = v }
func (p *Panel) SetTableCollapse(v bool)      { p.tableState().collapse = v }
func (p *Panel) SetCaptionBottom(v bool)      { p.tableState().captionBottom = v }
func (p *Panel) SetTableSpacing(x, y float32) { p.tableState().spacing = matrix.Vec2{x, y} }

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
			width += u.ToLabel().measure(matrix.FloatMax).X()
		} else {
			width += u.layout.PixelSize().X() + u.layout.margin.Horizontal()
		}
	}
	return width + p.layout.padding.Horizontal() + p.layout.border.Horizontal()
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
				t.columns[col] = cell.PanelData().cssPreferredSize.X()
			}
			col++
		})
	}
	width := gap.X() * float32(len(t.columns)+1)
	for _, column := range t.columns {
		width += column
	}
	if !p.FittingContentWidth() && len(t.columns) > 0 {
		available := p.layout.ContentSize().X()
		if fixed {
			spacing := gap.X() * float32(len(t.columns)+1)
			width = spacing + distributeFixedColumns(t.columns, available-spacing)
		} else if available > width {
			extra := (available - width) / float32(len(t.columns))
			for i := range t.columns {
				t.columns[i] += extra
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
			c.layout.ScaleWidth(max(1, width+p.layout.border.Horizontal()+p.layout.padding.Horizontal()))
			c.layout.SetRowLayoutOffset(matrix.Vec2{offset.X(), y})
			y += c.layout.PixelSize().Y()
		}
		return y - start
	}
	t.captionTop = positionCaptions(false)
	y += p.layout.border.Top() + p.layout.padding.Top() + gap.Y()
	var group *Panel
	var groupStart float32
	finishGroup := func() {
		if group != nil {
			group.layout.Scale(rowWidth, max(1, y-groupStart-gap.Y()))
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
			groupStart = y
			if group != nil {
				group.layout.SetRowLayoutOffset(matrix.Vec2{rowLeft, y})
			}
		}
		pos := matrix.Vec2{rowLeft, y}
		if group != nil {
			pos = matrix.Vec2{0, y - groupStart}
		}
		row.layout.SetRowLayoutOffset(pos)
		x, h, col := float32(0), float32(1), 0
		eachTableChild(row, func(cell *Panel) {
			if cell.CSSDisplay() != CSSDisplayTableCell {
				return
			}
			w := t.columns[col]
			cell.PanelData().cssAllocatedSize.SetX(max(1, w))
			cell.layout.ScaleWidth(max(1, w))
			cell.layout.SetRowLayoutOffset(matrix.Vec2{x, 0})
			h = max(h, cell.layout.PixelSize().Y())
			x += w + gap.X()
			col++
		})
		row.layout.Scale(rowWidth, h)
		y += h + gap.Y()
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
	height, offset := p.inlinePaintBounds(size.Y())
	size.SetY(height)
	center[1] += offset
	if t := p.PanelData().cssTable; t != nil && len(t.captions) > 0 {
		size.SetY(max(1, size.Y()-t.captionTop-t.captionAfter))
		center.SetY(center.Y() + (t.captionAfter-t.captionTop)*.5)
	}
	return size, center
}
