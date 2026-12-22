package motion

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPlaybackDirections(t *testing.T) {
	for _, test := range []struct {
		loop, ping                bool
		speed, start, delta, want float64
		playing                   bool
	}{
		{false, false, 1, 0, 4, 2, false}, {false, false, -1, 2, 3, 0, false},
		{false, true, 1, 0, 3, 1, true}, {false, true, 1, 0, 4, 0, false},
		{true, false, 1, 0, 6, 0, true}, {true, false, -1, 0, 5.5, .5, true},
		{true, true, 2, 0, 7.125, 1.75, true}, {true, true, -2, 0, 7.125, 1.75, true},
		{false, false, 0, 1, 5, 1, true},
	} {
		p := New(10, 10).Timing(2, test.loop, test.ping).Player()
		p.Speed = test.speed
		p.Seek(test.start)
		p.Advance(1)
		if p.Time() != test.start {
			t.Fatal("paused", p)
		}
		p.Play()
		p.Advance(test.delta)
		if p.Time() != test.want || p.Playing != test.playing {
			t.Fatalf("%+v got %+v, time %v", test, p, p.Time())
		}
		p.Pause()
		p.Seek(5)
		if p.Time() != 2 {
			t.Fatal("last frame unavailable", p)
		}
	}
}

func TestPlaybackLoopBoundary(t *testing.T) {
	p := New(1, 1).Timing(2, true, false).Player()
	p.Play()
	for range 120 {
		p.Advance(1.0 / 60)
	}
	if p.Time() != 0 {
		t.Fatal("missed loop boundary", p.Time())
	}
	p.Loop = false
	for range 120 {
		p.Advance(1.0 / 60)
	}
	if p.Playing || p.Time() != 2 {
		t.Fatal("missed end frame", p)
	}
}

func TestSeekMatchesPlayback(t *testing.T) {
	c := New(128, 72)
	route := new(Path).MoveTo(0, 50).CubicTo(0, 0, 90, 40, 90, 0)
	group := c.Group(func() {
		c.Path(route).Stroke("#13A", 3).RoundCaps().Reveal(0, 2, InOutCubic)
		c.Circle(0, 0, 5).ID("point").Fill("#FC0").Follow(route, 0, 2, InOutCubic, true)
	}).At(15, 12).ID("graph").FadeIn(0, 1)
	c.OnFrame(func(frame *Canvas, seconds float64) error {
		frame.Find("graph").Rotate(matrix.Float(seconds) * 2)
		frame.Circle(120, 10, 2+matrix.Float(seconds)).ID("clock")
		return nil
	})
	p := c.Player()
	if p.Duration != 2 {
		t.Fatal(p)
	}
	p.Play()
	var earlier []byte
	for i := range 33 {
		img, err := c.PreviewAt(t.Context(), 128, 72, p.Time())
		if err != nil {
			t.Fatal(err)
		}
		if i == 12 {
			earlier = bytes.Clone(img.Pix)
		}
		if i == 32 && bytes.Equal(earlier, img.Pix) {
			t.Fatal("unchanged motion")
		}
		p.Advance(1.0 / 16)
	}
	p.Seek(.75)
	a, err := c.AtTime(p.Time())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(earlier, sample(t, a, 128, 72).Pix) {
		t.Fatal("direct seek differs from playback")
	}
	if group.rotation != 0 || c.Find("clock") != nil || a.Find("clock") == nil {
		t.Fatal("callback leaked")
	}
	b, err := c.AtTime(.75)
	if err != nil || !reflect.DeepEqual(a.Snapshot(), b.Snapshot()) {
		t.Fatal("unstable snapshot", err)
	}
	a.Find("point").At(0, 0)
	if reflect.DeepEqual(a.Snapshot(), b.Snapshot()) {
		t.Fatal("frame handles aliased")
	}
	c.Reset()
	if c.Duration() != 0 || c.onFrame != nil || c.Find("point") != nil {
		t.Fatal("stale state")
	}
}

func TestFrameFailureIsAtomic(t *testing.T) {
	c := New(16, 16)
	s := c.Rect(0, 0, 2, 2).ID("a")
	c.OnFrame(func(f *Canvas, _ float64) error {
		f.Find("a").At(7, 7)
		return errors.New("abort")
	})
	if _, err := c.AtTime(1); err == nil || s.x != 0 {
		t.Fatal("callback failure", err)
	}
	c.OnFrame(nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.AtTimeContext(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := c.AtTime(-1); err == nil {
		t.Fatal("negative time")
	}
	c.Circle(1, 1, 1).ID("a")
	if _, err := c.AtTime(0); err == nil {
		t.Fatal("duplicate ID")
	}
}
