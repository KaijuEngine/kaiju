/******************************************************************************/
/* layout_queue_test.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

// root returns the scene's root panel.
func (s *uiPerfScene) root() *Panel { return FirstPanelOnEntity(s.content.entity.Parent) }

// addPanel adds a w by h panel to parent. A fitting panel sizes itself to
// its content instead.
func (s *uiPerfScene) addPanel(parent *Panel, w, h float32, fit bool) *Panel {
	p := s.man.Add().ToPanel()
	p.Init(nil, ElementTypePanel)
	if !fit {
		p.DontFitContent()
	}
	p.layout.Scale(w, h)
	parent.AddChild(p.Base())
	return p
}

// resetUpdated clears the flag that wasUpdated reads on every element.
func (s *uiPerfScene) resetUpdated() {
	s.man.pools.Each(func(elm *UI) { elm.flags.resetLastActive() })
}

type layoutBox struct {
	pos     matrix.Vec3
	size    matrix.Vec2
	scissor matrix.Vec4
}

func layoutBoxOf(elm *UI) layoutBox {
	return layoutBox{elm.entity.Transform.WorldPosition(), elm.layout.PixelSize(), elm.selfScissor()}
}

// requireFullLayoutAgrees lays out the whole tree again from its root and
// fails if any element moves, resizes or clips differently: subtree layout
// must leave the tree as a full layout would.
func requireFullLayoutAgrees(t *testing.T, s *uiPerfScene) {
	t.Helper()
	root := s.root().Base()
	tree := appendUITree([]*UI{root}, root.Entity())
	before := make([]layoutBox, len(tree))
	for i, elm := range tree {
		before[i] = layoutBoxOf(elm)
	}
	root.SetDirty(DirtyTypeGenerated)
	s.frame()
	for i, elm := range tree {
		after := layoutBoxOf(elm)
		if !matrix.Vec3Approx(before[i].pos, after.pos) || !matrix.Vec2Approx(before[i].size, after.size) ||
			!matrix.Vec4Approx(before[i].scissor, after.scissor) {
			t.Errorf("element %d: subtree layout left it at %v size %v scissor %v, a full layout at %v size %v scissor %v",
				i, before[i].pos, before[i].size, before[i].scissor, after.pos, after.size, after.scissor)
		}
	}
}

// layoutCounter is a stylizer that counts the layouts of its element.
type layoutCounter struct{ layouts int }

func (c *layoutCounter) ProcessStyle(*Layout) []error {
	c.layouts++
	return nil
}

// countLayouts has elm count its layouts from now on.
func countLayouts(elm *UI) *layoutCounter {
	c := &layoutCounter{}
	elm.layout.Stylizer = c
	return c
}

func TestSubtreeLayoutClimbsWhenAFitContentParentGrows(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	column := s.addPanel(s.root(), 600, 1000, false)
	group := s.addPanel(column, 0, 0, true)
	item := s.addPanel(group, 500, 40, false)
	sibling := s.addPanel(column, 500, 40, false)
	s.frame()
	s.settleCursor()
	s.frame()
	before := sibling.entity.Transform.WorldPosition().Y()
	s.resetUpdated()

	item.layout.ScaleHeight(100)
	s.frame()

	if got := group.layout.PixelSize().Y(); got < 100 {
		t.Errorf("the fit-content group is %v tall, want it grown to fit its 100 tall item", got)
	}
	if moved := before - sibling.entity.Transform.WorldPosition().Y(); !matrix.ApproxTo(moved, 60, 1e-5) {
		t.Errorf("the sibling below the group moved down %v, want 60", moved)
	}
	if wasUpdated(s.content.Base()) {
		t.Error("an element outside the column was laid out and updated")
	}
	requireFullLayoutAgrees(t, s)
}

func TestSubtreeLayoutStaysInsideAFixedSizePanel(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	column := s.addPanel(s.root(), 600, 1000, false)
	box := s.addPanel(column, 300, 300, false)
	leaf := s.addPanel(box, 50, 50, false)
	sibling := s.addPanel(column, 500, 40, false)
	s.frame()
	s.settleCursor()
	s.frame()
	before := leaf.entity.Transform.WorldPosition()
	s.resetUpdated()

	leaf.layout.SetMargin(10, 10, 0, 0)
	s.frame()

	moved := leaf.entity.Transform.WorldPosition().Subtract(before)
	if !matrix.ApproxTo(moved.X(), 10, 0.01) || !matrix.ApproxTo(moved.Y(), -10, 0.01) {
		t.Errorf("the leaf moved by %v, want 10 right and 10 down", moved)
	}
	if !wasUpdated(box.Base()) || !wasUpdated(leaf.Base()) {
		t.Error("the laid out box and leaf were not updated")
	}
	for _, elm := range []*UI{column.Base(), sibling.Base(), s.content.Base()} {
		if wasUpdated(elm) {
			t.Error("an element outside the fixed-size box was laid out and updated")
		}
	}
	requireFullLayoutAgrees(t, s)
}

func TestSubtreeLayoutRefitsAncestorsAroundAFixedSizePanel(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	// A native fit-content panel fits every descendant, not only its
	// children (see Panel.boundsChildren), so a leaf that outgrows its
	// fixed-size parent still grows the fitting panel above both.
	outer := s.addPanel(s.root(), 0, 0, true)
	box := s.addPanel(outer, 100, 100, false)
	leaf := s.addPanel(box, 50, 50, false)
	s.frame()
	s.settleCursor()
	s.frame()

	leaf.layout.Scale(300, 300)
	s.frame()

	if size := outer.layout.PixelSize(); size.X() < 300 || size.Y() < 300 {
		t.Errorf("the fit-content panel is %v, want it grown to fit the 300x300 leaf", size)
	}
	requireFullLayoutAgrees(t, s)
}

func TestSubtreeLayoutOfManyChangesInOneFrame(t *testing.T) {
	s := newUIPerfScene(t, 20, false)
	s.settleCursor()
	s.frame()
	rows := s.content.entity.Children
	for i, row := range rows {
		if i%3 == 0 {
			FirstOnEntity(row.Children[i%len(row.Children)]).layout.ScaleHeight(30 + float32(i))
		}
		if i%4 == 0 {
			FirstOnEntity(row.Children[0]).layout.SetOffset(float32(i), 0)
		}
	}
	s.frame()
	requireFullLayoutAgrees(t, s)
}

func TestMoveLaysOutNothing(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	column := s.addPanel(s.root(), 600, 1000, false)
	box := s.addPanel(column, 300, 300, false)
	box.SetOverflow(OverflowHidden)
	leaf := s.addPanel(box, 50, 50, false)
	sibling := s.addPanel(column, 500, 40, false)
	s.frame()
	s.settleCursor()
	s.frame()
	boxLayouts, leafLayouts := countLayouts(box.Base()), countLayouts(leaf.Base())
	before, siblingBefore := leaf.entity.Transform.WorldPosition(), sibling.entity.Transform.WorldPosition()
	s.resetUpdated()

	box.layout.SetOffset(10, 400)
	s.frame()

	moved := leaf.entity.Transform.WorldPosition().Subtract(before)
	if !matrix.ApproxTo(moved.X(), 10, 0.01) || !matrix.ApproxTo(moved.Y(), -400, 0.01) {
		t.Errorf("the leaf moved by %v, want 10 right and 400 down with its box", moved)
	}
	if !matrix.Vec3Approx(sibling.entity.Transform.WorldPosition(), siblingBefore) {
		t.Error("the box's sibling moved: an offset must not change its parent's flow")
	}
	if boxLayouts.layouts != 0 || leafLayouts.layouts != 0 {
		t.Errorf("moving the box laid it out %d times and its leaf %d times, want neither laid out",
			boxLayouts.layouts, leafLayouts.layouts)
	}
	if !wasUpdated(box.Base()) || !wasUpdated(leaf.Base()) {
		t.Error("the moved box and leaf were not updated")
	}
	for _, elm := range []*UI{column.Base(), sibling.Base(), s.content.Base()} {
		if wasUpdated(elm) {
			t.Error("an element outside the moved box was updated")
		}
	}
	box.layout.Stylizer, leaf.layout.Stylizer = nil, nil
	requireFullLayoutAgrees(t, s)
}

func TestMovesInsideAMovedPanel(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	outer := s.addPanel(s.root(), 600, 600, false)
	outer.SetOverflow(OverflowHidden)
	inner := s.addPanel(outer, 300, 300, false)
	inner.SetOverflow(OverflowHidden)
	leaf := s.addPanel(inner, 50, 50, false)
	s.frame()
	before := leaf.entity.Transform.WorldPosition()

	// Moved in either order, each element is placed before the scissors
	// below it are cut, so the leaf ends up clipped at its final place.
	leaf.layout.SetOffset(0, 280)
	inner.layout.SetOffset(400, 0)
	outer.layout.SetOffset(5, 5)
	s.frame()

	moved := leaf.entity.Transform.WorldPosition().Subtract(before)
	if !matrix.ApproxTo(moved.X(), 405, 0.01) || !matrix.ApproxTo(moved.Y(), -285, 0.01) {
		t.Errorf("the leaf moved by %v, want 405 right and 285 down", moved)
	}
	requireFullLayoutAgrees(t, s)
}

func TestMoveLaysOutAFixedDescendant(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	box := s.addPanel(s.root(), 300, 300, false)
	pinned := s.addPanel(box, 50, 50, false)
	pinned.layout.SetPositioning(PositioningFixed)
	pinned.layout.SetOffset(20, 20)
	s.frame()
	layouts := countLayouts(pinned.Base())

	// A fixed or sticky element may be placed from outside the moved box
	// (CSS places it from the viewport or its scroll container), so moving
	// the box lays out its subtree instead.
	box.layout.SetOffset(100, 100)
	s.frame()

	if layouts.layouts == 0 {
		t.Error("the fixed element below the moved box was not laid out")
	}
	pinned.layout.Stylizer = nil
	requireFullLayoutAgrees(t, s)
}

func TestNativeFlowScrollLaysOutNothing(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	list := s.addPanel(s.root(), 300, 200, false)
	list.SetScrollDirection(PanelScrollDirectionVertical)
	first := s.addPanel(list, 280, 50, false)
	for range 9 {
		s.addPanel(list, 280, 50, false)
	}
	pinned := s.addPanel(list, 20, 20, false)
	pinned.layout.SetPositioning(PositioningAbsolute)
	s.frame()
	s.settleCursor()
	s.frame()
	listLayouts, rowLayouts := countLayouts(list.Base()), countLayouts(first.Base())
	before, pinnedBefore := first.entity.Transform.WorldPosition(), pinned.entity.Transform.WorldPosition()

	list.SetScrollY(100)
	s.frame()

	if moved := first.entity.Transform.WorldPosition().Subtract(before); !matrix.ApproxTo(moved.Y(), 100, 0.01) {
		t.Errorf("the first row moved by %v, want it scrolled 100 up", moved)
	}
	if !matrix.Vec3Approx(pinned.entity.Transform.WorldPosition(), pinnedBefore) {
		t.Error("an absolute child scrolled: native flow scrolls only the children it places")
	}
	if listLayouts.layouts != 0 || rowLayouts.layouts != 0 {
		t.Errorf("scrolling laid out the list %d times and a row %d times, want neither laid out",
			listLayouts.layouts, rowLayouts.layouts)
	}
	list.layout.Stylizer, first.layout.Stylizer = nil, nil
	requireFullLayoutAgrees(t, s)
}
