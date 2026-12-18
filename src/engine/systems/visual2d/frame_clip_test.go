package visual2d

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func animatedSheet(t *testing.T) SpriteDocument {
	t.Helper()
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	d.Clips = []FrameClip{{ID: "walk", Name: "Walk", FPS: 10, Loop: true, PingPong: true, Repeat: 2, Frames: []ClipFrame{
		{Region: "idle", Hold: 1, Event: "left", Attachments: []Attachment{{Name: "hat", Position: matrix.Vec2{24, 5}}}},
		{Region: "idle", Hold: 2, Event: "middle"},
		{Region: "idle", Hold: 3, Duration: 50, Event: "right"},
	}}}
	return d
}

func TestFrameSequenceExactBoundaries(t *testing.T) {
	d := animatedSheet(t)
	s, err := d.Sequence("walk")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		seconds float64
		idx     int
		done    bool
	}{
		{0, 0, false}, {.09999, 0, false}, {.1, 1, false}, {.3, 2, false}, {.35, 1, false}, {.55, 0, false}, {.85, 2, false}, {1.1, 0, true}, {15, 0, true},
	} {
		if index, done := s.Sample(x.seconds); index != x.idx || done != x.done {
			t.Errorf("sample %v returned %d %v", x, index, done)
		}
	}
	// A split update at an exact boundary must never fire the same event twice.
	var got []string
	emit := func(_ int, f ClipFrame) { got = append(got, f.Event) }
	if err := s.Events(-1, .3, emit); err != nil {
		t.Fatal(err)
	}
	if err := s.Events(.3, 100, emit); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"left", "middle", "right", "middle", "left", "middle", "right", "middle"}) {
		t.Fatal(got)
	}
	d.Clips[0].Loop, d.Clips[0].PingPong = false, false
	once, err := d.Sequence("walk")
	if err != nil {
		t.Fatal(err)
	}
	if index, done := once.Sample(.35); index != 2 || !done {
		t.Fatal(index, done)
	}
	d.Clips[0].Loop, d.Clips[0].Repeat = true, 0
	loop, err := d.Sequence("walk")
	if err != nil {
		t.Fatal(err)
	}
	if index, done := loop.Sample(350.1); index != 1 || done {
		t.Fatal(index, done)
	}
}

func TestFrameClipRoundTripAndValidation(t *testing.T) {
	d := animatedSheet(t)
	size := matrix.Vec2i{128, 64}
	raw, err := d.RuntimeBytes(size)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := DecodeSprite(raw, d.ContentID)
	if err != nil || !reflect.DeepEqual(disk.Clips, d.Clips) {
		t.Fatal(err, disk.Clips)
	}
	if _, err = d.Sequence("Walk"); err == nil {
		t.Fatal("accepted name as ID")
	}
	for _, modify := range []func(*FrameClip){
		func(c *FrameClip) { c.FPS = 0 },
		func(c *FrameClip) { c.Repeat = -1 },
		func(c *FrameClip) { c.Frames = nil },
		func(c *FrameClip) { c.Frames[0].Hold = 0 },
		func(c *FrameClip) { c.Frames[0].Duration = -1 },
		func(c *FrameClip) { c.Frames[0].Region = "unknown" },
		func(c *FrameClip) { c.Frames[0].Attachments[0].Name = " " },
		func(c *FrameClip) {
			c.Frames[0].Attachments = append(c.Frames[0].Attachments, c.Frames[0].Attachments[0])
		},
	} {
		copy := d.Clone()
		modify(&copy.Clips[0])
		if err := copy.Validate(size); err == nil {
			t.Errorf("accepted %+v", copy.Clips)
		}
		if !reflect.DeepEqual(d.Clips, disk.Clips) {
			t.Fatal("mutating clone affected original")
		}
	}
	other := d.Clips[0].Clone()
	other.Name = "Jump"
	d.Clips = append(d.Clips, other)
	if d.Validate(size) == nil {
		t.Fatal("accepted duplicate ID")
	}
	d.Clips[1].ID = "jump"
	d.Clips[1].Name = "wAlK"
	if d.Validate(size) == nil {
		t.Fatal("accepted ambiguous label")
	}
}
