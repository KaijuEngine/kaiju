// Copyright (c) 2026 Brent Farris. MIT License.
package materialstudio

import (
	"testing"

	"kaijuengine.com/materials"
)

func TestProfileBypassKeepsSoloAndSource(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	layers := s.ProfileLayers()
	if len(layers) < 2 {
		t.Fatal(layers)
	}
	a, b := layers[0], layers[1]
	a.Solo = true
	if err := SetLayer(&s.Doc, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BypassLayer(b.ID); err == nil {
		t.Fatal("silently bypassed an inactive layer")
	}
	before := Revision(s)
	control, err := s.BypassLayer(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if Revision(s) != before || len(s.ProfileLayers()) != 1 {
		t.Fatal("mutated the draft")
	}
	if len(control.ProfileLayers()) != 0 {
		t.Fatal("unmuted unrelated effects")
	}
	if _, err := materials.Compile(control.Doc); err != nil {
		t.Fatal(err)
	}
	b.Solo = true
	if err = SetLayer(&s.Doc, b); err != nil {
		t.Fatal(err)
	}
	control, err = s.BypassLayer(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	active := control.ProfileLayers()
	if len(active) != 1 || active[0].ID != b.ID {
		t.Fatal(active)
	}
}

func TestProfileChangeScopeAndSpread(t *testing.T) {
	full := GPUProfile{Supported: true, Device: "A", Frames: 60, MedianMS: 1, MADMS: .04, P95MS: 2}
	other := full
	other.MedianMS = .95
	if d := full.ChangeTo(other); d == nil || !d.WithinSpread || d.MedianMS >= 0 {
		t.Fatal(d)
	}
	other.MedianMS, other.P95MS = 1.5, 3
	if d := full.ChangeTo(other); d == nil || d.WithinSpread || d.MedianMS != .5 || d.P95MS != 1 {
		t.Fatal(d)
	}
	for _, edit := range []func(*GPUProfile){
		func(p *GPUProfile) { p.Device = "B" },
		func(p *GPUProfile) { p.Width++ },
		func(p *GPUProfile) { p.Time++ },
		func(p *GPUProfile) { p.Supported = false },
		func(p *GPUProfile) { p.Frames = 0 },
	} {
		next := full
		edit(&next)
		if full.ChangeTo(next) != nil {
			t.Fatal("incomparable samples")
		}
	}
}
