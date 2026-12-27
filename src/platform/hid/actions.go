/******************************************************************************/
/* actions.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// ActionConfig is the JSON array of named gameplay actions for one player.
type ActionConfig []Action

// Action describes one logical control. Repeat times are in seconds. A zero
// interval disables repeat. A zero delay uses the interval as the first delay.
type Action struct {
	Name           string       `json:"name"`
	Bindings       []Binding    `json:"bindings"`
	RepeatDelay    matrix.Float `json:"repeatDelay,omitempty"`
	RepeatInterval matrix.Float `json:"repeatInterval,omitempty"`
}

// Binding selects one keyboard key, gamepad button, gamepad axis or touchpad gesture. Device
// is a zero-based gamepad index. A zero scale means 1. Deadzone removes the
// center of an axis and remaps the remaining travel to the full range.
type Binding struct {
	Gesture  string       `json:"gesture,omitempty"`
	Momentum bool         `json:"momentum,omitempty"`
	Key      string       `json:"key,omitempty"`
	Button   string       `json:"button,omitempty"`
	Axis     string       `json:"axis,omitempty"`
	Device   int          `json:"device,omitempty"`
	Scale    matrix.Float `json:"scale,omitempty"`
	Deadzone matrix.Float `json:"deadzone,omitempty"`
}

// ParseActionConfig decodes and validates a single JSON array. An empty array
// clears all actions. Reject unknown fields to catch misspelled settings.
func ParseActionConfig(data []byte) (ActionConfig, error) {
	var config ActionConfig
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&config); err != nil {
		return nil, fmt.Errorf("input actions: %w", err)
	}
	if config == nil {
		return nil, errors.New("input actions must be an array")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after input actions")
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return config, nil
}

// Validate checks name uniqueness, physical bindings and repeat settings.
func (config ActionConfig) Validate() error {
	var m ActionMap
	return m.Configure(config)
}

// ActionState is a snapshot of one action after Update. A complete tap
// between updates sets both Pressed and Released without staying Held.
// Repeats counts repeat pulses in this update, excluding the initial press.
type ActionState struct {
	Pressed  bool         `json:"pressed"`
	Released bool         `json:"released"`
	Held     bool         `json:"held"`
	Repeated bool         `json:"repeated"`
	Repeats  int          `json:"repeats"`
	Value    matrix.Float `json:"value"`
}

// ActionMap samples keys, gamepads and gestures once per simulation tick.
// The zero value has no bindings. All queries return zero for missing names.
type ActionMap struct {
	actions map[string]*mappedAction
}

type mappedAction struct {
	bindings                   []mappedBinding
	delay, interval, remaining float64
	state                      ActionState
}

type control struct {
	gesture      string
	key          KeyboardKey
	button       GamepadButton
	axis, device int
}

type mappedBinding struct {
	momentum bool
	control
	scale, deadzone matrix.Float
}

func (b Binding) compile() (mappedBinding, error) {
	var out mappedBinding
	if b.Device < 0 || b.Device >= GamepadMaxDevices {
		return out, fmt.Errorf("device must be in 0..%d", GamepadMaxDevices-1)
	}
	sources := 0
	for _, name := range [...]string{b.Key, b.Button, b.Axis, b.Gesture} {
		if name != "" {
			sources++
		}
	}
	if sources != 1 {
		return out, errors.New("specify exactly one key, button, axis or gesture")
	}
	if b.Momentum && (b.Gesture == "" || strings.HasPrefix(b.Gesture, "swipe_")) {
		return out, errors.New("momentum requires a continuous gesture")
	}
	if (b.Key != "" || b.Gesture != "") && b.Device != 0 {
		return out, errors.New("device applies only to gamepads")
	}
	if b.Axis == "" && b.Deadzone != 0 {
		return out, errors.New("deadzone applies only to axes")
	}
	if !(b.Deadzone >= 0 && b.Deadzone < 1) {
		return out, errors.New("deadzone must be in [0,1)")
	}
	if matrix.IsNaN(b.Scale) || matrix.IsInf(b.Scale, 0) {
		return out, errors.New("scale must be finite")
	}
	out.scale, out.deadzone = b.Scale, b.Deadzone
	if out.scale == 0 {
		out.scale = 1
	}
	out.control = control{key: KeyBoardKeyInvalid, button: GamepadButtonMax, axis: -1, device: b.Device}
	var ok bool
	switch {
	case b.Gesture != "":
		if !slices.Contains(GestureControls(), b.Gesture) {
			return out, fmt.Errorf("unknown gesture %q", b.Gesture)
		}
		out.gesture = b.Gesture
		out.momentum = b.Momentum
	case b.Key != "":
		if out.key, ok = LookupKey(b.Key); !ok {
			return out, fmt.Errorf("unknown key %q", b.Key)
		}
	case b.Button != "":
		if out.button, ok = LookupGamepadButton(b.Button); !ok {
			return out, fmt.Errorf("unknown button %q", b.Button)
		}
	case b.Axis != "":
		if out.axis, ok = LookupGamepadAxis(b.Axis); !ok {
			return out, fmt.Errorf("unknown axis %q", b.Axis)
		}
	}
	return out, nil
}

// NewActionMap validates and compiles a set of bindings for use at runtime.
func NewActionMap(config ActionConfig) (*ActionMap, error) {
	m := new(ActionMap)
	if err := m.Configure(config); err != nil {
		return nil, err
	}
	return m, nil
}

// Configure replaces the bindings and resets all state. On failure the old
// bindings and their current states are unchanged.
func (m *ActionMap) Configure(config ActionConfig) error {
	actions := make(map[string]*mappedAction, len(config))
	for i, a := range config {
		if a.Name == "" || strings.TrimSpace(a.Name) != a.Name {
			return fmt.Errorf("action %d needs a name without surrounding spaces", i)
		}
		if _, ok := actions[a.Name]; ok {
			return fmt.Errorf("duplicate action %q", a.Name)
		}
		if len(a.Bindings) == 0 {
			return fmt.Errorf("action %q needs at least one binding", a.Name)
		}
		if !(a.RepeatDelay >= 0 && a.RepeatInterval >= 0) || matrix.IsInf(a.RepeatDelay, 0) || matrix.IsInf(a.RepeatInterval, 0) {
			return fmt.Errorf("action %q requires finite nonnegative repeat times", a.Name)
		}
		if a.RepeatDelay > 0 && a.RepeatInterval == 0 {
			return fmt.Errorf("action %q requires repeatInterval when repeatDelay is set", a.Name)
		}
		act := &mappedAction{delay: float64(a.RepeatDelay), interval: float64(a.RepeatInterval)}
		if act.delay == 0 {
			act.delay = act.interval
		}
		seen := make(map[control]bool, len(a.Bindings))
		for j, b := range a.Bindings {
			binding, err := b.compile()
			if err != nil {
				return fmt.Errorf("action %q binding %d: %w", a.Name, j, err)
			}
			if seen[binding.control] {
				return fmt.Errorf("action %q binding %d duplicates an earlier control", a.Name, j)
			}
			seen[binding.control] = true
			act.bindings = append(act.bindings, binding)
		}
		actions[a.Name] = act
	}
	m.actions = actions
	return nil
}

// Names returns a sorted snapshot of the configured action names.
func (m *ActionMap) Names() []string { return slices.Sorted(maps.Keys(m.actions)) }

// State returns the current sample without consuming its edges.
func (m *ActionMap) State(name string) ActionState {
	if a := m.actions[name]; a != nil {
		return a.state
	}
	return ActionState{}
}
func (m *ActionMap) Pressed(name string) bool       { return m.State(name).Pressed }
func (m *ActionMap) Released(name string) bool      { return m.State(name).Released }
func (m *ActionMap) Held(name string) bool          { return m.State(name).Held }
func (m *ActionMap) Repeated(name string) bool      { return m.State(name).Repeated }
func (m *ActionMap) Value(name string) matrix.Float { return m.State(name).Value }

// Update samples input before EndUpdate. Call once per tick, passing the
// simulation delta in seconds. Nil devices are inactive. Values are summed
// and clamped to [-1,1], so opposing directions cancel each other.
func (m *ActionMap) Update(keys *Keyboard, pads *Gamepad, dt float64) {
	m.UpdateWithTouchpad(keys, pads, nil, dt)
}

// UpdateWithTouchpad samples all controls once before gameplay.
func (m *ActionMap) UpdateWithTouchpad(keys *Keyboard, pads *Gamepad, pad *Touchpad, dt float64) {
	if dt < 0 || matrix.IsNaN(dt) || matrix.IsInf(dt, 0) {
		dt = 0
	}
	for _, a := range m.actions {
		var value matrix.Float
		tapped := false
		for _, b := range a.bindings {
			var v matrix.Float
			var tap bool
			if b.gesture != "" {
				v, tap = pad.action(b.gesture, b.momentum)
				v *= b.scale
			} else {
				v, tap = b.sample(keys, pads)
			}
			value += v
			tapped = tapped || tap
		}
		held := value != 0
		s := ActionState{Value: min(1, max(-1, value)), Held: held, Pressed: held && !a.state.Held, Released: !held && a.state.Held}
		if tapped && !held && !a.state.Held {
			s.Pressed, s.Released = true, true
		}
		if s.Pressed {
			a.remaining = a.delay
		} else if held && a.interval > 0 {
			s.Repeats = a.advanceRepeat(dt)
			s.Repeated = s.Repeats > 0
		}
		a.state = s
	}
}

// Use the host's delta precision for the timer. Tolerate the rounding of
// configured seconds to matrix.Float at exact tick boundaries.
func (a *mappedAction) advanceRepeat(dt float64) int {
	a.remaining -= dt
	epsilon := min(a.interval*1e-5, 1e-7)
	if a.remaining > epsilon {
		return 0
	}
	count := 1 + matrix.Floor((epsilon-a.remaining)/a.interval)
	const limit = int(^uint(0) >> 1)
	if count >= float64(limit) {
		a.remaining = a.interval
		return limit
	}
	a.remaining += count * a.interval
	// Snap to the boundary rather than accumulating Float conversion error
	// on each repeat. Keep any real excess time from an irregular frame.
	if a.remaining >= a.interval-epsilon {
		a.remaining = a.interval
	}
	return int(count)
}

// sample reports the final value and any complete digital tap in this tick.
func (b mappedBinding) sample(keys *Keyboard, pads *Gamepad) (matrix.Float, bool) {
	if b.key != KeyBoardKeyInvalid {
		if keys == nil {
			return 0, false
		}
		switch keys.keyStates[b.key] {
		case KeyStateHeld, KeyStateDown:
			return b.scale, false
		case KeyStatePressedAndReleased:
			return 0, true
		case KeyStateUp:
			for _, press := range keys.KeyPresses() {
				if press.Key == b.key {
					return 0, true
				}
			}
		}
		return 0, false
	}
	if pads == nil || !pads.Available(b.device) {
		return 0, false
	}
	if b.button != GamepadButtonMax {
		switch pads.devices[b.device].buttons[b.button] {
		case gamepadButtonStateDown, gamepadButtonStateHeld:
			return b.scale, false
		case gamepadButtonStateTap:
			return 0, true
		}
		return 0, false
	}
	axis := matrix.Float(pads.Axis(b.device, b.axis))
	magnitude := min(matrix.Abs(axis), 1)
	if magnitude <= b.deadzone {
		return 0, false
	}
	value := (magnitude - b.deadzone) / (1 - b.deadzone) * b.scale
	if axis < 0 {
		value = -value
	}
	return value, false
}
