package ui

func (p *Panel) SetCSSZIndex(z int) {
	if s := p.paintState(true); s != nil {
		s.zIndex = z
		s.hasZIndex = true
		p.Base().paintChanged() // A new stacking order makes the repaint walk.
	}
}

func (p *Panel) ClearCSSZIndex() {
	if s := p.paintState(false); s != nil {
		s.zIndex, s.hasZIndex = 0, false
		p.Base().paintChanged()
	}
}

type cssPaintEntry struct {
	ui      *UI
	phase   int
	context bool
}

// Positioned descendants of an ordinary flow box participate in the nearest
// stacking context, even when their immediate parent is a static flex or grid.
// A scroll container's own scroll bars paint after the descendants they scroll
// over, without moving ahead of later siblings in the same stacking context
// when no descendant has a higher z-index.
func (u *UI) collectCSSPaint(list []cssPaintEntry, inheritedPhase int) []cssPaintEntry {
	var owner *Panel
	if !u.IsType(ElementTypeLabel) {
		if p := u.ToPanel(); p.PanelData().scrollBarX != nil || p.PanelData().scrollBarY != nil {
			owner = p
		}
	}
	start := len(list)
	var scrollBars [2]cssPaintEntry
	scrollBarCount := 0
	for _, entity := range u.entity.Children {
		child := FirstOnEntity(entity)
		if child == nil || !child.canPaint() {
			continue
		}
		if man := child.man.Value(); man != nil && (child == man.modal || child == man.backdrop) {
			continue
		}
		entry := cssPaintEntry{ui: child, phase: inheritedPhase}
		if !child.IsType(ElementTypeLabel) {
			p := child.ToPanel()
			if s := p.paintState(false); s != nil {
				opacity, filtered := s.compositingOpacity()
				if opacity == 0 || s.clipEmpty || s.legacyClipEmpty {
					if child.Host().HasRenderer() {
						child.suppressPaintSubtree()
					}
					continue
				}
				pos := child.layout.Positioning()
				positioned := pos != PositioningStatic
				stacked := s.hasZIndex && (positioned || u.ToPanel().IsFlex() || u.ToPanel().IsGrid())
				entry.context = stacked || pos == PositioningFixed || pos == PositioningSticky ||
					filtered || s.opacity < 1 || s.hasTransform()
				if positioned || entry.context {
					entry.phase = 1
					if stacked && s.zIndex != 0 {
						entry.phase = s.zIndex
						if s.zIndex > 0 {
							entry.phase++
						}
					}
				}
			}
		}
		if owner != nil && owner.isScrollBar(child) {
			scrollBars[scrollBarCount] = entry
			scrollBarCount++
			continue
		}
		list = append(list, entry)
		if !entry.context && !child.IsType(ElementTypeLabel) {
			list = child.collectCSSPaint(list, entry.phase)
		}
	}
	if scrollBarCount > 0 {
		phase := max(1, inheritedPhase)
		for i := start; i < len(list); i++ {
			if list[i].phase > phase {
				phase = list[i].phase
			}
		}
		for i := range scrollBarCount {
			if scrollBars[i].phase < phase {
				scrollBars[i].phase = phase
			}
			list = append(list, scrollBars[i])
		}
	}
	return list
}
