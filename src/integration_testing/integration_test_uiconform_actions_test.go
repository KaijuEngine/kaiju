//go:build !js

package integration_testing

import (
	"kaijuengine.com/integration_testing/nescase"
	"kaijuengine.com/platform/hid"
	"testing"
)

func TestNESPointerUsesNormalHIDState(t *testing.T) {
	m := hid.NewMouse()
	nesMouseTransition(&m, nescase.Action{Op: "down"}, 40, 50, 900, 700)
	if !m.Pressed(hid.MouseButtonLeft) || m.SX != 40 || m.SY != 50 {
		t.Fatal("pointer was not fed through engine HID", m)
	}
	m.EndUpdate()
	nesMouseTransition(&m, nescase.Action{Op: "up"}, 40, 50, 900, 700)
	if !m.Released(hid.MouseButtonLeft) {
		t.Fatal("up not dispatched")
	}
}
