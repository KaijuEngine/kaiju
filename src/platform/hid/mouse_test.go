/******************************************************************************/
/* mouse_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestMouseTapPolling(t *testing.T) {
	for button := 0; button < MouseButtonLast; button++ {
		m := NewMouse()
		m.SetDown(button)
		m.SetUp(button)
		m.SetUp(button)
		if !m.Pressed(button) || !m.Released(button) || m.Held(button) || m.Down(button) ||
			m.ButtonState(button) != MouseRelease {
			t.Fatalf("button %d lost its tap or stayed down", button)
		}
		m.EndUpdate()
		if m.Pressed(button) || m.Released(button) || m.Held(button) {
			t.Fatalf("button %d repeated a consumed edge", button)
		}
		m.SetDown(button)
		m.SetUp(button)
		m.SetDown(button)
		if !m.Down(button) || !m.Pressed(button) || m.Released(button) {
			t.Fatal("fresh press should be down")
		}
		m.EndUpdate()
		if !m.Down(button) || !m.Held(button) || m.Pressed(button) || m.Released(button) {
			t.Fatalf("button %d lost the next press", button)
		}
		m.SetDown(button)
		m.SetUp(button)
		if m.Pressed(button) || !m.Released(button) {
			t.Fatalf("button %d reported a held release as a tap", button)
		}
	}
}

func TestMouseDeltaTracksInputOnly(t *testing.T) {
	m := NewMouse()
	m.MoveTo(100, 140, 800, 600)
	if !m.Moved() || m.Delta() != matrix.Vec2Zero() {
		t.Fatal("first sample should establish a baseline")
	}
	m.MoveTo(104, 138, 800, 600)
	m.TeleportTo(200, 100, 800, 600)
	m.MoveTo(203, 105, 800, 600)
	if got := m.Delta(); got != matrix.NewVec2(7, -3) || m.RelativeMotion() != matrix.Vec2Zero() {
		t.Fatalf("unlocked delta = %v, locked motion = %v", got, m.RelativeMotion())
	}
	m.EndUpdate()
	m.TeleportTo(400, 300, 800, 600)
	m.MoveTo(400, 300, 800, 600)
	if m.Moved() || m.Delta() != matrix.Vec2Zero() {
		t.Fatal("warp or its echo produced motion")
	}
	m.MoveTo(400, 300, 1000, 700)
	if m.Delta() != matrix.Vec2Zero() || m.CenteredPosition() != matrix.NewVec2(-100, 50) {
		t.Fatal("resize should refresh coordinates without adding travel")
	}
	m.SetMoveDelta(4, -1)
	m.SetMoveDelta(4, -1)
	if got := m.Delta(); got != matrix.NewVec2(8, -2) || got != m.RelativeMotion() ||
		m.ScreenPosition() != matrix.NewVec2(400, 300) {
		t.Fatalf("locked motion = %v at %v", got, m.ScreenPosition())
	}
	m.Reset()
	m.MoveTo(12, 14, 800, 600)
	if m.Delta() != matrix.Vec2Zero() || m.RelativeMotion() != matrix.Vec2Zero() {
		t.Fatal("focus change leaked motion")
	}
}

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
		yaw += float32(m.CenteredPosition().X() * sens)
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
