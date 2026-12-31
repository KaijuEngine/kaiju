package ui

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestScrollBarPaintsAboveDescendants(t *testing.T) {
	sortedOrder := func(root *UI) []cssPaintEntry {
		entries := root.collectCSSPaint(nil, 0)
		slices.SortStableFunc(entries, comparePaintPhase)
		return entries
	}
	indexOf := func(entries []cssPaintEntry, target *UI) int {
		for i, e := range entries {
			if e.ui == target {
				return i
			}
		}
		return -1
	}
	panel := func(s *paintScene, w, h float32) *Panel {
		p := s.man.Add().ToPanel()
		p.Init(nil, ElementTypePanel)
		p.DontFitContent()
		p.layout.Scale(w, h)
		p.EnableCSSPaint()
		return p
	}

	t.Run("relative rows and later sibling", func(t *testing.T) {
		s := newPaintRoot(t)
		defer runtime.KeepAlive(s.man)
		root := panel(s, 240, 200)
		list := panel(s, 224, 160)
		row := panel(s, 224, 22)
		header := panel(s, 224, 22)
		icon := panel(s, 21, 22)
		sibling := panel(s, 224, 22)

		root.SetCSSZIndex(4)
		root.layout.SetPositioning(PositioningAbsolute)
		list.SetScrollDirection(PanelScrollDirectionVertical)
		bar := list.PanelData().scrollBarY.Base()
		bar.Show()

		header.layout.SetPositioning(PositioningRelative)
		icon.layout.SetPositioning(PositioningAbsolute)
		sibling.layout.SetPositioning(PositioningAbsolute)

		root.AddChild(list.Base())
		list.AddChild(row.Base())
		row.AddChild(header.Base())
		header.AddChild(icon.Base())
		root.AddChild(sibling.Base())

		entries := sortedOrder(root.Base())
		barIdx := indexOf(entries, bar)
		if barIdx < 0 {
			t.Fatal("scroll bar missing from paint list")
		}
		for name, u := range map[string]*UI{"row": row.Base(), "header": header.Base(), "icon": icon.Base()} {
			if idx := indexOf(entries, u); idx >= barIdx {
				t.Errorf("%s painted at %d, want before scroll bar at %d", name, idx, barIdx)
			}
		}
		if sibIdx := indexOf(entries, sibling.Base()); barIdx >= sibIdx {
			t.Errorf("scroll bar painted at %d, want before later sibling at %d", barIdx, sibIdx)
		}
		if entries[barIdx].phase != 1 {
			t.Errorf("scroll bar phase = %d, want 1", entries[barIdx].phase)
		}
	})

	t.Run("descendant with z-index and higher sibling", func(t *testing.T) {
		s := newPaintRoot(t)
		defer runtime.KeepAlive(s.man)
		root := panel(s, 240, 200)
		list := panel(s, 224, 160)
		wrapper := panel(s, 224, 22)
		highRow := panel(s, 224, 22)
		higherSibling := panel(s, 224, 22)

		list.SetScrollDirection(PanelScrollDirectionVertical)
		bar := list.PanelData().scrollBarY.Base()
		bar.Show()

		highRow.layout.SetPositioning(PositioningRelative)
		highRow.SetCSSZIndex(5)
		higherSibling.layout.SetPositioning(PositioningAbsolute)
		higherSibling.SetCSSZIndex(10)

		root.AddChild(list.Base())
		list.AddChild(wrapper.Base())
		wrapper.AddChild(highRow.Base())
		root.AddChild(higherSibling.Base())

		entries := sortedOrder(root.Base())
		barIdx := indexOf(entries, bar)
		rowIdx := indexOf(entries, highRow.Base())
		sibIdx := indexOf(entries, higherSibling.Base())
		if !(rowIdx < barIdx && barIdx < sibIdx) {
			t.Fatalf("indices row=%d bar=%d sibling=%d, want row < bar < sibling", rowIdx, barIdx, sibIdx)
		}
		if entries[barIdx].phase != 6 {
			t.Errorf("scroll bar phase = %d, want 6", entries[barIdx].phase)
		}
	})

	t.Run("explicit scroll bar z-index preserved", func(t *testing.T) {
		s := newPaintRoot(t)
		defer runtime.KeepAlive(s.man)
		list := panel(s, 224, 160)
		row := panel(s, 224, 22)

		list.SetScrollDirection(PanelScrollDirectionVertical)
		bar := list.PanelData().scrollBarY
		bar.SetCSSZIndex(1)
		bar.Base().Show()
		row.layout.SetPositioning(PositioningRelative)
		list.AddChild(row.Base())

		entries := sortedOrder(list.Base())
		barIdx := indexOf(entries, bar.Base())
		rowIdx := indexOf(entries, row.Base())
		if rowIdx >= barIdx {
			t.Fatalf("row painted at %d, want before scroll bar at %d", rowIdx, barIdx)
		}
		if entries[barIdx].phase != 2 || !entries[barIdx].context {
			t.Errorf("explicit z-index scroll bar entry = %+v, want phase=2 context=true", entries[barIdx])
		}
	})

	t.Run("nested scroll containers", func(t *testing.T) {
		s := newPaintRoot(t)
		defer runtime.KeepAlive(s.man)
		outer := panel(s, 240, 200)
		inner := panel(s, 200, 120)
		row := panel(s, 200, 22)

		outer.SetScrollDirection(PanelScrollDirectionVertical)
		inner.SetScrollDirection(PanelScrollDirectionVertical)
		outerBar := outer.PanelData().scrollBarY.Base()
		innerBar := inner.PanelData().scrollBarY.Base()
		outerBar.Show()
		innerBar.Show()
		row.layout.SetPositioning(PositioningRelative)

		outer.AddChild(inner.Base())
		inner.AddChild(row.Base())

		entries := sortedOrder(outer.Base())
		rowIdx := indexOf(entries, row.Base())
		innerBarIdx := indexOf(entries, innerBar)
		outerBarIdx := indexOf(entries, outerBar)
		if !(rowIdx < innerBarIdx && innerBarIdx < outerBarIdx) {
			t.Fatalf("indices row=%d innerBar=%d outerBar=%d, want row < innerBar < outerBar", rowIdx, innerBarIdx, outerBarIdx)
		}
	})
}

func TestRetainedPaintScrollBarAboveRelativeRows(t *testing.T) {
	s := newPaintScene(t)
	bar := s.list.PanelData().scrollBarY
	s.giveBackground(bar)
	for _, row := range s.rows {
		row.EnableCSSPaint()
		row.layout.SetPositioning(PositioningRelative)
	}
	w := s.host.Window
	pos := s.list.entity.Transform.WorldPosition()
	w.Mouse.SetPosition(float32(pos.X()+uiPerfWindowWidth/2), float32(uiPerfWindowHeight/2-pos.Y()),
		uiPerfWindowWidth, uiPerfWindowHeight)
	w.Cursor.Poll()
	s.settle()
	if !bar.Base().IsActive() {
		t.Fatal("hovering the list did not show the scroll bar")
	}
	s.requirePaintMatchesFullWalk("relative rows with scroll bar")

	snap := snapshotPaint(s.man)
	barPrim, ok := snap[primitiveKey{ui: bar.Base(), slot: 0}]
	if !ok {
		t.Fatal("scroll bar was not painted")
	}
	for i, row := range s.rows {
		rowPrim, ok := snap[primitiveKey{ui: row.Base(), slot: 0}]
		if !ok {
			t.Fatalf("row %d was not painted", i)
		}
		if rowPrim.placement.Order >= barPrim.placement.Order {
			t.Fatalf("row %d order %d >= scroll bar order %d", i, rowPrim.placement.Order, barPrim.placement.Order)
		}
	}

	s.list.SetScrollY(40)
	s.rows[2].SetColor(matrix.ColorRGBInt(80, 80, 90))
	s.frame()
	s.requirePaintMatchesFullWalk("after scroll and hover")
}
