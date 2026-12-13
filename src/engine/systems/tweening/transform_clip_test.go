package tweening

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func testTransformClip() TransformClip {
	return TransformClip{Name: "Orbit", Mode: "once", Speed: 1, Keyframes: []TransformKey{
		{Time: 0, Position: &matrix.Vec3{}, Rotation: &matrix.Vec3{}, Scale: &matrix.Vec3{1, 1, 1}, Interpolation: "linear"},
		{Time: 1, Rotation: &matrix.Vec3{0, 360, 0}, Interpolation: "step"},
		{Time: 2, Position: &matrix.Vec3{8, 0, 0}, Rotation: &matrix.Vec3{0, 720, 0}, Interpolation: "smooth"},
		{Time: 4, Position: &matrix.Vec3{16, 0, 0}, Interpolation: "linear"},
	}}
}
func TestTransformSampler(t *testing.T) {
	clip := testTransformClip()
	sample, err := clip.Compile()
	if err != nil {
		t.Fatal(err)
	}
	// Compiled channels must not alias editable source keyframes.
	clip.Keyframes[0].Position[0] = 99
	for _, check := range []struct {
		time   float64
		x, yaw matrix.Float
	}{
		{-1, 0, 0}, {.5, 2, 180}, {1, 4, 360}, {1.5, 6, 360}, {2, 8, 720}, {2.5, 9.25, 720}, {100, 16, 720},
	} {
		pose := sample.Sample(check.time)
		if pose.Position[0] != check.x || pose.Rotation[1] != check.yaw || pose.Scale != matrix.Vec3One() {
			t.Fatalf("%v: %+v", check, pose)
		}
	}
	if n := testing.AllocsPerRun(100, func() { sample.Sample(1.5) }); n != 0 {
		t.Fatalf("allocations per sample: %v", n)
	}
}
func TestTransformPlayback(t *testing.T) {
	clip := testTransformClip()
	for _, test := range []struct {
		mode       string
		time, want float64
	}{
		{"once", 6, 4}, {"loop", 4, 0}, {"loop", 5, 1}, {"pingpong", 4, 4}, {"pingpong", 5, 3}, {"pingpong", 10, 2},
	} {
		clip.Mode = test.mode
		if got := clip.PlaybackTime(test.time); got != test.want {
			t.Fatal(test, got)
		}
	}
	clip.Keyframes = clip.Keyframes[:1]
	if clip.PlaybackTime(4) != 0 {
		t.Fatal("single key must hold its pose")
	}
}
func TestInvalidTransformClips(t *testing.T) {
	for _, change := range []func(*TransformClip){
		func(c *TransformClip) { c.Name = " " },
		func(c *TransformClip) { c.Speed = math.NaN() },
		func(c *TransformClip) { c.Mode = "forever" },
		func(c *TransformClip) { c.Keyframes[0].Position = nil },
		func(c *TransformClip) { c.Keyframes[1].Time = 0 },
		func(c *TransformClip) { c.Keyframes[1].Time = math.Inf(1) },
		func(c *TransformClip) { c.Keyframes[1].Interpolation = "unknown" },
		func(c *TransformClip) { c.Keyframes[2].Position[1] = matrix.Float(math.NaN()) },
	} {
		c := testTransformClip()
		change(&c)
		if _, err := c.Compile(); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}
