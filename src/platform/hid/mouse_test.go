/******************************************************************************/
/* mouse_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import "testing"

func TestRelativeMotionIgnoresCursorPlacement(t *testing.T) {
	m := NewMouse()
	m.SetPosition(100, 140, 800, 600)
	if m.RelativeMotion().Length() != 0 {
		t.Fatal("absolute cursor movement changed look")
	}
	m.EndUpdate()
	m.SetPosition(100, 140, 800, 600)
	if m.Moved() {
		t.Fatal("duplicate client position reported movement")
	}
	m.SetMoveDelta(3, -2)
	m.SetPosition(600, 470, 800, 600)
	m.SetMoveDelta(-1, 4)
	if d := m.RelativeMotion(); d[0] != 2 || d[1] != 2 {
		t.Fatalf("locked travel %v", d)
	}
	m.EndUpdate()
	if m.RelativeMotion().Length() != 0 {
		t.Fatal("stationary frame reused look movement")
	}
}

// TestSetMoveDeltaRepeatedDeltasSurvive pins the locked-look regression: a
// position-encoded move drops every event whose position repeats the
// previous one (Mouse.SetPosition dedupes unchanged positions), so steady
// slow mouse drags — whose per-frame delta is nearly constant — lost most
// of their rotation while fast flicks kept it. Delta events must deliver
// every frame, identical deltas included.
func TestSetMoveDeltaRepeatedDeltasSurvive(t *testing.T) {
	m := NewMouse()
	const sens = 0.0007
	var yaw float32
	// Simulate a steady slow drag: the same 1-count delta every frame.
	for i := 0; i < 100; i++ {
		m.SetMoveDelta(1, 0)
		if !m.Moved() {
			t.Fatalf("frame %d: repeated delta was dropped (Moved() = false)", i)
		}
		yaw += m.CenteredPosition().X() * sens
		m.EndUpdate()
	}
	// 100 counts must yield 100 counts' worth of rotation.
	if yaw < 100*sens*0.999 || yaw > 100*sens*1.001 {
		t.Fatalf("100 repeated 1-count deltas produced yaw %f, want %f", yaw, 100*sens)
	}
}

// TestSetMoveDeltaOverwritesPerFrame checks the one-emit-per-frame contract:
// each delta replaces the previous one (the game reads it once per frame),
// and a frame without an emit reports no movement.
func TestSetMoveDeltaOverwritesPerFrame(t *testing.T) {
	m := NewMouse()
	m.SetMoveDelta(5, -3)
	if dx, dy := m.CenteredPosition().X(), m.CenteredPosition().Y(); dx != 5 || dy != -3 {
		t.Fatalf("after SetMoveDelta(5, -3): centered = (%f, %f), want (5, -3)", dx, dy)
	}
	m.EndUpdate()
	if m.Moved() {
		t.Fatal("Moved() still true after EndUpdate")
	}
	// A frame with no emit must not re-report the stale delta as movement.
	if m.Moved() {
		t.Fatal("Moved() true on a frame without an emit")
	}
	m.SetMoveDelta(2, 0)
	if dx, dy := m.CenteredPosition().X(), m.CenteredPosition().Y(); dx != 2 || dy != 0 {
		t.Fatalf("after SetMoveDelta(2, 0): centered = (%f, %f), want (2, 0)", dx, dy)
	}
}
