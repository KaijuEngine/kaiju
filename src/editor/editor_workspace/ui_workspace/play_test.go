package ui_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestPlaybackResumeReleasesInputsDroppedDuringPause(t *testing.T) {
	var p playback
	m, k := hid.NewMouse(), hid.NewKeyboard()
	m.SetDown(hid.MouseButtonLeft)
	k.SetKeyDown(hid.KeyboardKeyLeftShift)
	k.SetKeyDown(hid.KeyboardKeyLeftCtrl)
	k.SetKeyDown(hid.KeyboardKeyF5)
	press := p.sample(&m, &k, 42, 62, true, false)
	if !press.Down || len(press.Keys) != 2 || slices.Contains(press.Keys, hid.KeyboardKeyF5) {
		t.Fatalf("press: %+v", press)
	}
	m.EndUpdate()
	k.EndUpdate()
	p.pausing = true
	m.SetUp(hid.MouseButtonLeft)
	k.SetKeyUp(hid.KeyboardKeyLeftShift)
	k.SetKeyDown(hid.KeyboardKeyR)
	pause := p.sample(&m, &k, 42, 62, true, false)
	if pause.Up || len(pause.Keys)+len(pause.Releases) != 0 {
		t.Fatalf("pause dispatched edges: %+v", pause)
	}
	m.EndUpdate()
	k.EndUpdate()
	p.pausing = false
	p.resume(&m, &k)
	if len(p.queue) != 1 {
		t.Fatal(p.queue)
	}
	release := p.queue[0]
	if !release.Up || release.X >= 0 || release.Y >= 0 || !slices.Equal(release.Releases, []int{hid.KeyboardKeyLeftShift}) {
		t.Fatalf("release: %+v", release)
	}
	if p.pressed || !p.held[hid.KeyboardKeyLeftCtrl] || p.held[hid.KeyboardKeyR] {
		t.Fatal("resume corrupted held state")
	}
	p.resume(&m, &k)
	if len(p.queue) != 1 {
		t.Fatal("duplicate release")
	}
}

func TestPlaybackResumeKeepsHeldControlsAndSeparatesFreshPress(t *testing.T) {
	var p playback
	m, k := hid.NewMouse(), hid.NewKeyboard()
	m.SetDown(hid.MouseButtonLeft)
	k.SetKeyDown(hid.KeyboardKeyLeftShift)
	p.sample(&m, &k, 42, 62, true, false)
	m.EndUpdate()
	k.EndUpdate()
	p.resume(&m, &k)
	if len(p.queue) != 0 || !p.pressed || !p.held[hid.KeyboardKeyLeftShift] {
		t.Fatal("held controls were released")
	}
	m.SetUp(hid.MouseButtonLeft)
	k.SetKeyUp(hid.KeyboardKeyLeftShift)
	m.EndUpdate()
	k.EndUpdate()
	m.SetDown(hid.MouseButtonLeft)
	k.SetKeyDown(hid.KeyboardKeyLeftShift)
	p.resume(&m, &k)
	if len(p.queue) != 1 || !p.queue[0].Up || len(p.queue[0].Releases) != 1 {
		t.Fatalf("missing release before new press: %+v", p.queue)
	}
	fresh := p.sample(&m, &k, 42, 62, true, false)
	if !fresh.Down || !slices.Equal(fresh.Keys, []int{hid.KeyboardKeyLeftShift}) {
		t.Fatalf("lost fresh press: %+v", fresh)
	}
}

func TestPlaybackForwardsCompletedTaps(t *testing.T) {
	var p playback
	m, k := hid.NewMouse(), hid.NewKeyboard()
	m.SetDown(hid.MouseButtonLeft)
	m.SetUp(hid.MouseButtonLeft)
	k.SetKeyDown(hid.KeyboardKeyA)
	k.SetKeyUp(hid.KeyboardKeyA)
	in := p.sample(&m, &k, 42, 62, true, false)
	if !in.Down || !in.Up || !slices.Equal(in.Keys, []int{hid.KeyboardKeyA}) || !slices.Equal(in.Releases, in.Keys) || p.pressed || p.held[hid.KeyboardKeyA] {
		t.Fatalf("playback lost a tap or kept it held: %+v", in)
	}
}
