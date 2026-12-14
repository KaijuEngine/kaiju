/******************************************************************************/
/* ui_idle_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

// settleCursor ends the current input frame and polls the cursor again
// without moving it, so the next frame has no pointer input.
func (s *uiPerfScene) settleCursor() {
	s.host.Window.Mouse.EndUpdate()
	s.host.Window.Cursor.Poll()
}

// wasUpdated reports whether elm's update ran since its lastActive flag was
// cleared: UI.Update sets the flag on every update of an active element.
func wasUpdated(elm *UI) bool { return elm.flags.lastActive() }

func TestIdleFramesUpdateOnlyTickersAndFocus(t *testing.T) {
	s := newUIPerfScene(t, 2, false)
	ticker := s.leaf.Base()
	focused := FirstOnEntity(s.leaf.entity.Parent.Children[1])
	other := FirstOnEntity(s.leaf.entity.Parent.Children[2])
	s.man.addTicker(ticker)
	s.man.Group.focus = focused
	t.Cleanup(func() { s.man.Group.focus = nil })
	for _, elm := range []*UI{ticker, focused, other} {
		elm.flags.resetLastActive()
	}
	s.frame()
	if !wasUpdated(ticker) {
		t.Error("a registered ticker was not updated on an idle frame")
	}
	if !wasUpdated(focused) {
		t.Error("the focused element was not updated on an idle frame")
	}
	if wasUpdated(other) {
		t.Error("an element with nothing to do was updated on an idle frame")
	}

	// A press away from an element reaches it only through a miss handler,
	// so it updates the element only once it has one.
	s.host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	s.host.Window.Cursor.Poll()
	s.frame()
	if wasUpdated(other) {
		t.Error("a press updated an element away from it that has no miss handler")
	}
	other.AddEvent(EventTypeMiss, func() {})
	s.host.Window.Mouse.EndUpdate()
	s.host.Window.Mouse.SetUp(hid.MouseButtonLeft)
	s.host.Window.Cursor.Poll()
	s.frame()
	s.settleCursor()
	s.host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	s.host.Window.Cursor.Poll()
	s.frame()
	if !wasUpdated(other) {
		t.Error("a press did not update an element away from it with a miss handler")
	}
}

func TestIdleFramesDropReusedTickers(t *testing.T) {
	s := newUIPerfScene(t, 1, false)
	ticker := s.leaf.Base()
	s.man.addTicker(ticker)
	// Manager.Add resets the flags of a reused pooled UI, which drops the
	// stale registration.
	ticker.flags &^= uiBitsTicking
	ticker.flags.resetLastActive()
	s.settleCursor()
	s.frame()
	if wasUpdated(ticker) {
		t.Error("an element whose ticker registration was reset was still updated")
	}
	if n := len(s.man.tickers); n != 0 {
		t.Errorf("%d tickers left after an idle frame, want the stale one dropped", n)
	}
}

func TestHoveredSkipsElementsDeactivatedSinceTheirLastUpdate(t *testing.T) {
	s := newUIPerfScene(t, 1, false)
	elm := s.leaf.Base()
	setTestBackground(s.leaf)
	elm.flags.setHovering()
	s.man.resetEngaged(1)
	s.man.engaged[0] = append(s.man.engaged[0], elm)
	if got := s.man.Hovered(); len(got) != 1 || got[0] != elm {
		t.Fatalf("Hovered() = %v, want the hovered element", got)
	}
	elm.entity.Deactivate()
	if got := s.man.Hovered(); len(got) != 0 {
		t.Errorf("Hovered() = %v after deactivating the element, want none", got)
	}
}
