/******************************************************************************/
/* gamepad.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"errors"

	"kaijuengine.com/matrix"
)

type GamepadButton uint8

const GamepadMaxDevices = 8

// Action buttons are named for their positions on the gamepad.
const (
	GamepadButtonUp GamepadButton = iota
	GamepadButtonDown
	GamepadButtonLeft
	GamepadButtonRight
	GamepadButtonStart
	GamepadButtonSelect
	GamepadButtonLeftStick
	GamepadButtonRightStick
	GamepadButtonLeftBumper
	GamepadButtonRightBumper
	GamepadButtonEx1 // TODO:  Name this correctly
	GamepadButtonEx2 // TODO:  Name this correctly
	GamepadButtonActionBottom
	GamepadButtonActionRight
	GamepadButtonActionLeft
	GamepadButtonActionTop
	GamepadButtonMax
)

const (
	GamepadAxisLeftVertical = iota
	GamepadAxisLeftHorizontal
	GamepadAxisRightVertical
	GamepadAxisRightHorizontal
	GamepadAxisLeftTrigger
	GamepadAxisRightTrigger
	GamepadAxisMax
)

const (
	gamepadButtonStateIdle = iota
	gamepadButtonStateDown
	gamepadButtonStateHeld
	gamepadButtonStateUp
	gamepadButtonStateTap // pressed and released before EndUpdate
)

type GamepadDevice struct {
	buttons [GamepadButtonMax]int
	axis    [GamepadAxisMax]float32
	id      int
}

type Gamepad struct {
	devices [GamepadMaxDevices]GamepadDevice
}

func validateJoystick(id int) error {
	if id < 0 || id >= GamepadMaxDevices {
		return errors.New("invalid joystick id")
	} else {
		return nil
	}
}

// NewGamepad creates a new gamepad. This is called
// automatically by the system and should not be called by the end-developer
func NewGamepad() Gamepad {
	c := Gamepad{}
	for i := 0; i < GamepadMaxDevices; i++ {
		c.devices[i].id = -1
	}
	return c
}

// Available returns true if the gamepad is available. This is called
// automatically by the system and should not be called by the end-developer
func (c *Gamepad) Available(id int) bool {
	err := validateJoystick(id)
	return err == nil && c.devices[id].id >= 0
}

// Connected marks a gamepad slot as available.
func (c *Gamepad) Connected(id int) {
	err := validateJoystick(id)
	if err == nil && c.devices[id].id < 0 {
		c.devices[id] = GamepadDevice{id: id}
	}
}

// Disconnected marks a gamepad slot as unavailable.
func (c *Gamepad) Disconnected(id int) {
	err := validateJoystick(id)
	if err == nil && c.devices[id].id >= 0 {
		c.devices[id].id = -1
	}
}

func (device *GamepadDevice) endUpdate() {
	// A disconnect can report button releases in the same frame.
	for i := range device.buttons {
		switch device.buttons[i] {
		case gamepadButtonStateDown:
			device.buttons[i] = gamepadButtonStateHeld
		case gamepadButtonStateUp, gamepadButtonStateTap:
			device.buttons[i] = gamepadButtonStateIdle
		}
	}
}

// EndUpdate is called at the end of the frame. It updates the state of each
// gamepad for the next frame. This is called automatically by the system
// and should not be called by the end-developer
func (c *Gamepad) EndUpdate() {
	for i := 0; i < GamepadMaxDevices; i++ {
		c.devices[i].endUpdate()
	}
}

// SetButtonDown sets the button down on the given gamepad. This is called
// automatically by the system and should not be called by the end-developer
func (c *Gamepad) SetButtonDown(id int, button GamepadButton) {
	switch c.devices[id].buttons[button] {
	case gamepadButtonStateIdle, gamepadButtonStateUp, gamepadButtonStateTap:
		c.devices[id].buttons[button] = gamepadButtonStateDown
	}
}

// SetButtonUp sets the button up on the given gamepad. This is called
// automatically by the system and should not be called by the end-developer
func (c *Gamepad) SetButtonUp(id int, button GamepadButton) {
	switch c.devices[id].buttons[button] {
	case gamepadButtonStateDown:
		c.devices[id].buttons[button] = gamepadButtonStateTap
	case gamepadButtonStateHeld:
		c.devices[id].buttons[button] = gamepadButtonStateUp
	}
}

// SetAxis sets the axis on the given gamepad. This is called
// automatically by the system and should not be called by the end-developer
func (c *Gamepad) SetAxis(id, stick int, axis float32) {
	if matrix.IsNaN(axis) {
		return
	}
	c.devices[id].axis[stick] = axis
}

// Axis returns the axis value for the given gamepad and stick
func (c *Gamepad) Axis(id, stick int) float32 {
	return c.devices[id].axis[stick]
}

// IsButtonUp returns true if the button is up
func (c *Gamepad) IsButtonUp(id, button GamepadButton) bool {
	state := c.devices[id].buttons[button]
	return state == gamepadButtonStateUp || state == gamepadButtonStateTap
}

// IsButtonDown returns true if the button is down
func (c *Gamepad) IsButtonDown(id, button GamepadButton) bool {
	return c.devices[id].buttons[button] == gamepadButtonStateDown
}

// IsButtonHeld returns true if the button is held
func (c *Gamepad) IsButtonHeld(id, button GamepadButton) bool {
	return c.devices[id].buttons[button] == gamepadButtonStateHeld
}

// Reset will completely wipe the state of all gamepads
func (c *Gamepad) Reset() {
	for i := 0; i < GamepadMaxDevices; i++ {
		for j := GamepadButton(0); j < GamepadButtonMax; j++ {
			if c.devices[i].buttons[j] == gamepadButtonStateDown ||
				c.devices[i].buttons[j] == gamepadButtonStateHeld {
				c.devices[i].buttons[j] = gamepadButtonStateUp
			}
		}
		c.devices[i].axis[GamepadAxisLeftVertical] = 0.0
		c.devices[i].axis[GamepadAxisLeftHorizontal] = 0.0
		c.devices[i].axis[GamepadAxisRightVertical] = 0.0
		c.devices[i].axis[GamepadAxisRightHorizontal] = 0.0
		c.devices[i].axis[GamepadAxisLeftTrigger] = 0.0
		c.devices[i].axis[GamepadAxisRightTrigger] = 0.0
	}
}
