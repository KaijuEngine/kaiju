//go:build debug && editor && !F64

package integration_testing

import (
	"testing"

	demo "kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/platform/hid"
)

func TestGI29Controls(t *testing.T) {
	p, paused := demo.Start(), true
	press := func(key hid.KeyboardKey) {
		k := hid.NewKeyboard()
		k.SetKeyDown(key)
		p, paused = controls29(&k, p, paused, .05)
	}
	for i, key := range [...]hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
		press(key)
		if p.Mode != i {
			t.Fatalf("mode %d", i)
		}
	}
	press(hid.KeyboardKeySpace)
	if paused || p.Phase == 0 {
		t.Fatal("motion did not start")
	}
	press(hid.KeyboardKeySpace)
	state := p
	press(hid.KeyboardKeyB)
	press(hid.KeyboardKeyUp)
	press(hid.KeyboardKeyLeft)
	if !paused || p.Phase != state.Phase || p.Bounces != 1 || p.Yaw >= 0 || p.Pitch <= 0 {
		t.Fatalf("paused controls %+v", p)
	}
	for _, key := range [...]hid.KeyboardKey{hid.KeyboardKeyG, hid.KeyboardKeyH, hid.KeyboardKeyM, hid.KeyboardKeyK, hid.KeyboardKeyT, hid.KeyboardKeyL, hid.KeyboardKeyJ, hid.KeyboardKeyO, hid.KeyboardKeyU, hid.KeyboardKeyY, hid.KeyboardKeyP} {
		press(key)
	}
	if p.Flags != demo.NoPrimary|demo.Paint {
		t.Fatalf("all toggles %d", p.Flags)
	}
	press(hid.KeyboardKeyR)
	if !paused || p != demo.Start() {
		t.Fatal("reset failed")
	}
}
