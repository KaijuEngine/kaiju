//go:build debug && editor && !F64

package integration_testing

import (
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/gi/surface"
	"testing"
)

func TestGI28Controls(t *testing.T) {
	start := pose28{bounces: 3}
	p, paused := start, true
	press := func(key hid.KeyboardKey) {
		k := hid.NewKeyboard()
		k.SetKeyDown(key)
		p, paused = controls28(&k, p, paused, .05)
	}
	for i, key := range []hid.KeyboardKey{hid.KeyboardKey1, hid.KeyboardKey2, hid.KeyboardKey3} {
		press(key)
		if p.mode != surface.Mode(i) {
			t.Fatalf("mode %d", i)
		}
	}
	press(hid.KeyboardKeySpace)
	if paused || p.phase == 0 {
		t.Fatal("animation did not start")
	}
	press(hid.KeyboardKeySpace)
	state := p
	press(hid.KeyboardKeyB)
	press(hid.KeyboardKeyF)
	press(hid.KeyboardKeyUp)
	press(hid.KeyboardKeyLeft)
	if !paused || p.phase != state.phase || p.bounces != 1 || !p.raw || p.yaw >= 0 || p.pitch <= 0 {
		t.Fatalf("paused controls %+v", p)
	}
	press(hid.KeyboardKeyQ)
	if p.phase >= state.phase {
		t.Fatal("lamp step ignored")
	}
	press(hid.KeyboardKeyR)
	if !paused || p != start {
		t.Fatal("reset failed")
	}
}
