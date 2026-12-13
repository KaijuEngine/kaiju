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
	pos  matrix.Vec3
	size matrix.Vec2
}

// requireFullLayoutAgrees lays out the whole tree again from its root and
// fails if any element moves or resizes: subtree layout must leave the tree
// as a full layout would.
func requireFullLayoutAgrees(t *testing.T, s *uiPerfScene) {
	t.Helper()
	root := s.root().Base()
	tree := appendUITree([]*UI{root}, root.Entity())
	before := make([]layoutBox, len(tree))
	for i, elm := range tree {
		before[i] = layoutBox{elm.entity.Transform.WorldPosition(), elm.layout.PixelSize()}
	}
	root.SetDirty(DirtyTypeGenerated)
	s.frame()
	for i, elm := range tree {
		after := layoutBox{elm.entity.Transform.WorldPosition(), elm.layout.PixelSize()}
		if !matrix.Vec3Approx(before[i].pos, after.pos) || !matrix.Vec2Approx(before[i].size, after.size) {
			t.Errorf("element %d: subtree layout left it at %v size %v, a full layout at %v size %v",
				i, before[i].pos, before[i].size, after.pos, after.size)
		}
	}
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
	if moved := before - sibling.entity.Transform.WorldPosition().Y(); !matrix.Approx(moved, 60) {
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

	leaf.layout.SetOffset(10, 10)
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
