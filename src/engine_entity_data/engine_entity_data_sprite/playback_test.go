package engine_entity_data_sprite

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

func TestSpritePlaybackEventsAndAttachment(t *testing.T) {
	// Repeated references share one draw but retain distinct events and points.
	clip := v.FrameClip{ID: "blink", Name: "Blink", FPS: 10, Frames: []v.ClipFrame{
		{Region: "eye", Duration: 80, Event: "close"},
		{Region: "eye", Duration: 120, Event: "open", Attachments: []v.Attachment{{Name: "corner", Position: matrix.Vec2{12, 4}}}},
	}}
	d := v.SpriteDocument{Regions: []v.Region{{ID: "eye"}}, Clips: []v.FrameClip{clip}}
	seq, err := d.Sequence("blink")
	if err != nil {
		t.Fatal(err)
	}
	settings := SpriteRendererEntityData{Clip: "blink", ClipSpeed: 2}
	e := engine.NewEntity(nil)
	e.Transform.SetPosition(matrix.Vec3{2, 3, 0})
	part := sprite.Part{Pivot: matrix.Vec2{8, 8}, PixelsPerUnit: matrix.Vec2{-8, -8}}
	p := &Playback{entity: e, document: d, sequence: seq, settings: settings, active: settings.Clip, poses: map[string]spritePose{"eye": {parts: []sprite.Part{part}}}}
	e.AddNamedData(BindingKey(), p)
	if PlaybackFor(e) != p || RuntimeFor(e) != &p.settings {
		t.Fatal("missing runtime binding")
	}
	var got []string
	p.OnEvent.Add(func(f v.ClipFrame) {
		if p.Current().Event != f.Event {
			t.Fatal("crossed event delivered on wrong frame")
		}
		got = append(got, f.Event)
	})
	p.update(.039)
	if !slices.Equal(got, []string{"close"}) {
		t.Fatal(got)
	}
	if _, ok := p.Attachment("corner"); ok {
		t.Fatal("attachment on wrong frame")
	}
	p.update(.001)
	if a, ok := p.Attachment("corner"); !ok || a != (matrix.Vec3{1.5, 3.5, 0}) {
		t.Fatal(a, ok)
	}
	p.update(.1)
	if p.Playing() || !slices.Equal(got, []string{"close", "open"}) {
		t.Fatal(got, p.Time())
	}
	p.Play()
	p.update(.1)
	if !slices.Equal(got, []string{"close", "open", "close", "open"}) {
		t.Fatal(got)
	}
	if err := p.Seek(.01); err != nil {
		t.Fatal(err)
	}
	p.update(.05)
	if p.Playing() || p.Time() != .01 || len(got) != 4 {
		t.Fatal("seek did not pause silently")
	}
	p.Play()
	p.settings.ClipSpeed = 0
	p.update(.1)
	if p.Time() != .01 || p.Playing() {
		t.Fatal("speed zero did not freeze playback")
	}
	if err := p.Seek(-1); err == nil {
		t.Fatal("negative time accepted")
	}
}
