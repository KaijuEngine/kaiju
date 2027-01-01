package win32

import "kaijuengine.com/platform/hid"

type Kind uint8

const (
	Close Kind = iota
	Focus
	Blur
	Move
	Resize
	MouseMove
	MouseDelta
	MouseScroll
	MouseButton
	Key
	Text
	Gamepad
	DPIChanged
	Touch
	TouchpadReady
	Touchpad
)

const (
	MouseLeft = iota
	MouseMiddle
	MouseRight
	MouseX1
	MouseX2
)

type Bounds struct {
	Width, Height            int32
	Left, Top, Right, Bottom int32
}

type GamepadState struct {
	ID                                 uint8
	Connected                          bool
	Buttons                            uint16
	LeftTrigger, RightTrigger          uint8
	ThumbLX, ThumbLY, ThumbRX, ThumbRY int16
}

type Event struct {
	Gesture        hid.GestureEvent
	ContactID      uint16
	ContactState   hid.TouchAction
	Kind           Kind
	X, Y           int32
	Bounds         Bounds
	DPI            int32
	DeltaX, DeltaY float32
	Button         int32
	Down           bool
	Gamepad        GamepadState
}

func (s *Window) push(e Event) {
	s.events = append(s.events, e)
	if len(s.events) >= 128 {
		s.flushEvents()
	}
}

// Synchronous window operations inside a callback can deliver more messages.
// Drain them in order without recursively dispatching the current batch.
func (s *Window) flushEvents() {
	if s.flushing || s.dispatch == nil || len(s.events) == 0 {
		return
	}
	s.flushing = true
	for i := 0; i < len(s.events) && s.dispatch != nil; i++ {
		s.dispatch(s.events[i])
	}
	s.events = s.events[:0]
	s.flushing = false
}

func (s *Window) pushWheelMessage(msg, wParam uintptr, cursor point) {
	delta := float32(highWord(wParam)) / wheelDelta
	e := Event{Kind: MouseScroll, X: cursor.x, Y: cursor.y}
	if msg == wmMouseHWheel {
		e.DeltaX = delta
	} else {
		e.DeltaY = delta
	}
	s.push(e)
}
