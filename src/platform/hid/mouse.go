/******************************************************************************/
/* mouse.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"math"

	"kaijuengine.com/matrix"
)

const (
	MouseButtonLeft = iota
	MouseButtonMiddle
	MouseButtonRight
	MouseButtonX1
	MouseButtonX2
	MouseButtonLast
)

const (
	MouseRelease = iota
	MousePress
	MouseRepeat
	mouseTap
	MouseInvalid            = -1
	MouseButtonStateInvalid = -1
)

type Mouse struct {
	X, Y             float32
	DX, DY           float32 // Accumulated motion this frame, positive right and up.
	SX, SY           float32
	CX, CY           float32
	relativeMotion   matrix.Vec2
	hasPosition      bool
	ScrollX, ScrollY float32
	buttonStates     [MouseButtonLast]int
	moved            bool
	buttonChanged    bool
	scrollPending    bool
}

func NewMouse() Mouse {
	m := Mouse{}
	for i := 0; i < MouseButtonLast; i++ {
		m.buttonStates[i] = MouseButtonStateInvalid
	}
	return m
}

func (m Mouse) Moved() bool {
	return m.moved
}

func (m Mouse) ButtonChanged() bool {
	return m.buttonChanged
}

func (m *Mouse) EndUpdate() {
	for i := 0; i < MouseButtonLast; i++ {
		switch m.buttonStates[i] {
		case MouseRelease, mouseTap:
			m.buttonStates[i] = MouseButtonStateInvalid
		case MousePress:
			m.buttonStates[i] = MouseRepeat
			m.buttonChanged = true
		}
	}
	m.ScrollX = 0.0
	m.ScrollY = 0.0
	m.ClearMotion()
}

// ClearMotion discards pending motion when changing input modes, keeping buttons and scroll.
func (m *Mouse) ClearMotion() {
	m.DX, m.DY = 0, 0
	m.relativeMotion = matrix.Vec2{}
	m.moved = false
}

// MoveTo records user input in client coordinates (origin at top left).
// The first sample establishes a baseline, including after focus loss.
func (m *Mouse) MoveTo(x, y, windowWidth, windowHeight float32) {
	if m.hasPosition {
		m.DX += x - m.SX
		m.DY += m.SY - y
	}
	m.SetPosition(x, y, windowWidth, windowHeight)
}

// SetPosition reports position changes to Moved without adding travel.
func (m *Mouse) SetPosition(x, y, windowWidth, windowHeight float32) {
	if m.SX != x || m.SY != y || m.Y != windowHeight-y || m.CX != x-windowWidth/2 || m.CY != windowHeight/2-y {
		m.moved = true
	}
	m.TeleportTo(x, y, windowWidth, windowHeight)
}

// TeleportTo places the cursor without changing Moved or this frame's delta.
func (m *Mouse) TeleportTo(x, y, windowWidth, windowHeight float32) {
	m.hasPosition = true
	m.X, m.Y = x, windowHeight-y
	m.SX, m.SY = x, y
	m.CX, m.CY = x-windowWidth/2, windowHeight/2-y
}

// SetMoveDelta accumulates locked motion while exposing the latest
// sample through CenteredPosition. Positive axes point right and up.
func (m *Mouse) SetMoveDelta(dx, dy float32) {
	m.DX += dx
	m.DY += dy
	m.relativeMotion[0] += matrix.Float(dx)
	m.relativeMotion[1] += matrix.Float(dy)
	m.CX = dx
	m.CY = dy
	m.moved = true
}

// Delta returns this frame's unlocked or locked travel in Position axes.
func (m Mouse) Delta() matrix.Vec2 { return matrix.NewVec2(m.DX, m.DY) }

// RelativeMotion is this input frame's accumulated locked-pointer travel,
// positive right and up. Placing or warping the cursor does not add travel.
func (m Mouse) RelativeMotion() matrix.Vec2 { return m.relativeMotion }

func (m *Mouse) SetDown(index int) {
	switch m.buttonStates[index] {
	case MouseInvalid, MouseRelease, mouseTap:
		m.buttonStates[index] = MousePress
		m.buttonChanged = true
	}
}

func (m *Mouse) SetUp(index int) {
	switch m.buttonStates[index] {
	case MousePress:
		m.buttonStates[index] = mouseTap
		m.buttonChanged = true
	case MouseRepeat:
		m.buttonStates[index] = MouseRelease
		m.buttonChanged = true
	}
}

func (m *Mouse) ForceHeld(index int) {
	m.buttonStates[index] = MouseRepeat
}

// Pressed reports a press this frame, including a completed click.
func (m Mouse) Pressed(index int) bool {
	if index > MouseButtonLast {
		return false
	}
	return m.buttonStates[index] == MousePress || m.buttonStates[index] == mouseTap
}

func (m Mouse) Released(index int) bool {
	if index > MouseButtonLast {
		return false
	}
	return m.buttonStates[index] == MouseRelease || m.buttonStates[index] == mouseTap
}

// Down reports the current button state, including the first frame of a
// press. A completed tap is Pressed and Released, but no longer Down.
func (m Mouse) Down(index int) bool {
	return index >= 0 && index < MouseButtonLast && (m.buttonStates[index] == MousePress || m.buttonStates[index] == MouseRepeat)
}

func (m Mouse) Held(index int) bool {
	if index > MouseButtonLast {
		return false
	}
	return m.buttonStates[index] == MouseRepeat
}

func (m Mouse) ButtonState(index int) int {
	if index > MouseButtonLast {
		return MouseButtonStateInvalid
	}
	if m.buttonStates[index] == mouseTap {
		return MouseRelease
	}
	return m.buttonStates[index]
}

func (m Mouse) Scrolled() bool {
	return matrix.Abs(m.ScrollY) >= math.SmallestNonzeroFloat32 ||
		matrix.Abs(m.ScrollX) >= math.SmallestNonzeroFloat32
}

func (m Mouse) Position() matrix.Vec2 {
	return matrix.NewVec2(m.X, m.Y)
}

func (m Mouse) CenteredPosition() matrix.Vec2 {
	return matrix.NewVec2(m.CX, m.CY)
}

func (m Mouse) ScreenPosition() matrix.Vec2 {
	return matrix.NewVec2(m.SX, m.SY)
}

func (m Mouse) Scroll() matrix.Vec2 {
	return matrix.NewVec2(m.ScrollX, m.ScrollY)
}

func (m *Mouse) SetScroll(x, y float32) {
	m.ScrollX = x
	m.ScrollY = y
	m.scrollPending = true
}

func (m *Mouse) Reset() {
	m.ClearMotion()
	m.hasPosition = false
	for i := 0; i < MouseButtonLast; i++ {
		switch m.buttonStates[i] {
		case MousePress, MouseRepeat, mouseTap:
			m.buttonStates[i] = MouseRelease
		}
	}
}
