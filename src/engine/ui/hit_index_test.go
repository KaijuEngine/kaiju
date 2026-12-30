/******************************************************************************/
/* hit_index_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// setTestBackground gives p a stand-in background texture, which
// Manager.Hovered requires, without a renderer.
func setTestBackground(p *Panel) {
	p.PanelData().drawing.Material = &rendering.Material{Textures: []*rendering.Texture{{}}}
}

// pointAt moves the cursor to the center of elm, shifted right by dx and up
// by dy pixels, and polls it the way the window does at the start of a frame.
func (s *uiPerfScene) pointAt(elm *UI, dx, dy float32) {
	pos := elm.entity.Transform.WorldPosition()
	w := s.host.Window
	w.Mouse.EndUpdate()
	w.Mouse.SetPosition(float32(pos.X())+dx+uiPerfWindowWidth/2, uiPerfWindowHeight/2-float32(pos.Y())-dy,
		uiPerfWindowWidth, uiPerfWindowHeight)
	w.Cursor.Poll()
}

// cell returns cell col of row row.
func (s *uiPerfScene) cell(row, col int) *Panel {
	return FirstPanelOnEntity(s.content.entity.Children[row].Children[col])
}

// requireHovered fails unless want is exactly the elements Hovered returns.
func requireHovered(t *testing.T, s *uiPerfScene, want ...*UI) {
	t.Helper()
	if got := s.man.Hovered(); !slices.Equal(got, want) {
		t.Errorf("Hovered() = %v, want %v", got, want)
	}
}

func TestPointerMoveUpdatesOnlyHoverCandidates(t *testing.T) {
	s := newUIPerfScene(t, 3, false)
	a, b := s.cell(0, 0).Base(), s.cell(2, 2).Base()
	setTestBackground(a.ToPanel())
	setTestBackground(b.ToPanel())
	entered, exited := 0, 0
	a.AddEvent(EventTypeEnter, func() { entered++ })
	a.AddEvent(EventTypeExit, func() { exited++ })

	s.pointAt(a, 0, 0)
	s.resetUpdated()
	s.frame()
	s.man.Group.lateUpdate()
	if !a.flags.hovering() || entered != 1 {
		t.Errorf("the cell under the cursor: hovering %v after %d enter events, want hovering after 1",
			a.flags.hovering(), entered)
	}
	requireHovered(t, s, a)
	if wasUpdated(b) {
		t.Error("a cell away from the cursor was updated on a frame where only the cursor moved")
	}

	s.pointAt(b, 0, 0)
	s.frame()
	s.man.Group.lateUpdate()
	if a.flags.hovering() || exited != 1 {
		t.Errorf("the cell the cursor left: hovering %v after %d exit events, want not hovering after 1",
			a.flags.hovering(), exited)
	}
	requireHovered(t, s, b)
}

func TestLayoutMovingAnElementUnderAStillCursorUpdatesItsHover(t *testing.T) {
	s := newUIPerfScene(t, 1, false)
	last := s.cell(0, 2)
	elm := last.Base()
	setTestBackground(last)
	// Right of the row's last cell, over the empty rest of the row.
	s.pointAt(elm, 150, 0)
	s.frame()
	s.settleCursor()
	s.frame()
	requireHovered(t, s)

	last.layout.SetOffset(150, 0)
	s.frame()
	if !elm.flags.hovering() {
		t.Error("an element that layout moved under the cursor is not hovered")
	}
	requireHovered(t, s, elm)

	last.layout.SetOffset(0, 0)
	s.frame()
	if elm.flags.hovering() {
		t.Error("an element that layout moved away from the cursor is still hovered")
	}
	requireHovered(t, s)
}

func TestHoverFollowsElementsAddedDeactivatedAndDestroyed(t *testing.T) {
	s := newUIPerfScene(t, 2, false)
	s.pointAt(s.leaf.Base(), 0, 0)
	s.frame() // Builds the hit index.

	extra := s.addPanel(FirstPanelOnEntity(s.content.entity.Children[1]), 100, 20, false)
	setTestBackground(extra)
	elm := extra.Base()
	s.settleCursor()
	s.frame()
	s.pointAt(elm, 0, 0)
	s.frame()
	if !elm.flags.hovering() {
		t.Error("an element added after the hit index was built is not hovered")
	}
	requireHovered(t, s, elm)

	elm.entity.Deactivate()
	s.frame()
	requireHovered(t, s)
	s.pointAt(elm, 1, 0)
	s.frame()
	requireHovered(t, s)

	elm.entity.Activate()
	s.frame()
	requireHovered(t, s, elm)

	s.host.DestroyEntity(elm.Entity())
	s.pointAt(s.leaf.Base(), 0, 0)
	s.frame()
	requireHovered(t, s)
}

func TestHoverAfterLayoutMovedMoreElementsThanTheHitIndexTracks(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	// Keep a painted row in the list so workers also check the ancestors
	// of the other cells for CSS transforms during the full hover pass.
	row := FirstPanelOnEntity(s.content.entity.Children[90])
	row.SetCSSAffine([6]float64{1, 0, 0, 1, 4, 0}, true)
	defer s.man.paint.release(row.PanelData().paint)
	cell := s.cell(1, 1).Base()
	setTestBackground(cell.ToPanel())
	s.pointAt(cell, 0, 0)
	s.frame()
	requireHovered(t, s, cell)

	// Moving the whole list moves every element, more than the index keeps
	// track of one by one, so the hover check after the layout builds it
	// again instead of patching it.
	s.content.layout.SetOffset(0, 300)
	s.settleCursor()
	s.frame()
	requireHovered(t, s)
	if len(s.man.hits.moved) > 0 || len(s.man.hits.extra) > 0 {
		t.Error("the hit index was patched element by element after every element moved")
	}
	s.pointAt(cell, 0, 0)
	s.frame()
	requireHovered(t, s, cell)
}

// containsForHover is the containment test of containedCheck.
func containsForHover(elm *UI, p matrix.Vec2) bool {
	if elm.cssPaintOwner() != nil {
		return elm.PaintContainsPoint(p)
	}
	return elm.entity.Transform.ContainsPoint2D(p) &&
		(!elm.hasScissor() || elm.shaderData.Scissor.ScreenAreaContains(p.X(), p.Y()))
}

// requireHitIndexComplete fails unless the hit index finds, at points all
// over the window, every element that contains the point.
func requireHitIndexComplete(t *testing.T, s *uiPerfScene) {
	t.Helper()
	var elems []*UI
	s.man.pools.Each(func(elm *UI) { elems = append(elems, elm) })
	for x := float32(0); x <= uiPerfWindowWidth; x += 17 {
		for y := float32(0); y <= uiPerfWindowHeight; y += 13 {
			p := matrix.NewVec2(x-uiPerfWindowWidth/2, y-uiPerfWindowHeight/2)
			found := s.man.hits.appendAt(p, nil)
			for _, elm := range found {
				elm.flags &^= uiBitsTargeted
			}
			for _, elm := range elems {
				if elm.hitTestable() && containsForHover(elm, p) && !slices.Contains(found, elm) {
					t.Fatalf("the hit index missed an element containing %v", p)
				}
			}
		}
	}
}

func TestHitIndexFindsEveryElementContainingAPoint(t *testing.T) {
	s := newUIPerfScene(t, 40, false)
	// Painted elements are hit tested through their CSS transforms, which
	// apply to their descendants too.
	sin, cos := math.Sincos(0.3)
	for _, i := range []int{2, 5} {
		row := FirstPanelOnEntity(s.content.entity.Children[i])
		row.SetCSSAffine([6]float64{1.5 * cos, 1.5 * sin, -sin, cos, 40, -10}, true)
		defer s.man.paint.release(row.PanelData().paint)
	}
	if s.cell(2, 0).Base().cssPaintOwner() == nil {
		t.Fatal("the cells of a transformed row are not hit tested through its transform")
	}
	s.pointAt(s.leaf.Base(), 0, 0)
	s.frame()
	requireHitIndexComplete(t, s)

	// Cells laid out after the index was built are found at their new
	// places through their current rects.
	for i := 0; i < 40; i += 7 {
		s.cell(i, 1).layout.SetOffset(float32(i), 3)
	}
	s.settleCursor()
	s.frame()
	requireHitIndexComplete(t, s)
	if len(s.man.hits.extra) == 0 {
		t.Error("no moved element inside the window was given its current rect")
	}
}

func TestHitIndexRepacksOnceManyElementsMoved(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	s.pointAt(s.leaf.Base(), 0, 0)
	s.frame()
	// shift moves each of rows [from, to), which moves their cells too, then
	// moves the cursor so the index is used.
	shift := func(from, to int) {
		for i := from; i < to; i++ {
			FirstOnEntity(s.content.entity.Children[i]).layout.SetOffset(5, 0)
		}
		s.pointAt(s.leaf.Base(), float32(from%7+1), 0)
		s.frame()
	}
	shift(0, 50)
	if hits := &s.man.hits; !hits.built || len(hits.moved) == 0 {
		t.Fatal("the hit index did not keep track of the moved elements one by one")
	}
	shift(50, 100)
	if hits := &s.man.hits; !hits.built || len(hits.moved) != 0 || len(hits.extra) != 0 {
		t.Error("the hit index was not packed again once many elements moved")
	}
	requireHitIndexComplete(t, s)
}

func TestHitIndexWithoutElements(t *testing.T) {
	var h hitIndex
	h.window = windowRect(uiPerfWindowWidth, uiPerfWindowHeight)
	h.clearSpaces()
	h.pack()
	if found := h.appendAt(matrix.Vec2{}, nil); len(found) != 0 {
		t.Errorf("an empty hit index found %v", found)
	}
}

// A layout worker that invalidates the index must leave the flags of other
// roots alone. Their own workers may still be laying them out.
func TestHitIndexLeavesMovedFlagsUntilRebuild(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	other := s.man.Add().ToPanel()
	other.Init(nil, ElementTypePanel)
	other.DontFitContent()
	other.layout.Scale(80, 40)
	s.pointAt(s.leaf.Base(), 0, 0)
	s.frame()
	s.settleCursor()
	other.layout.SetOffset(5, 0)
	s.frame()
	if other.flags&uiBitsHitMoved == 0 {
		t.Fatal("the hit index did not record a moved panel")
	}

	// Moving the entire list overflows the pending list. A full update
	// runs both layouts but does not query the hit index afterwards.
	s.man.fullUpdates = true
	other.Base().SetDirty(DirtyTypeLayout)
	s.shiftContent(1)
	s.frame()
	if s.man.hits.built || other.flags&uiBitsHitMoved == 0 {
		t.Fatal("layout must invalidate the index without clearing the other root's flags")
	}

	s.man.fullUpdates = false
	s.pointAt(other.Base(), 0, 0)
	s.frame()
	if !s.man.hits.built || other.flags&(uiBitsHitPending|uiBitsHitMoved) != 0 || !other.flags.hovering() {
		t.Fatal("the next lookup did not rebuild the index and find the moved panel")
	}
}
