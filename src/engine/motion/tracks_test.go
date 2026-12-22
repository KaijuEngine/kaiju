package motion

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestHoldAndSampleChannel(t *testing.T) {
	c := New(120, 80)
	defer c.Close()
	s := c.Rect(0, 0, 10, 10).ID("box").Animate(
		Track{Start: .5, Property: "position", Keyframes: []Keyframe{{Value: matrix.Vec2{20, 40}}}},
		Track{Property: "fill", From: "#FF0000", To: "#0000FF", Duration: 1},
		Track{Property: "rotation", From: 0, To: 80, Ease: InCubic, Duration: 1},
	)
	if err := c.ValidateAnimation(); err != nil {
		t.Fatal(err)
	}
	for _, at := range []float64{0, .5, 1} {
		pose, err := c.AtTime(at)
		if err != nil {
			t.Fatal(err)
		}
		box := pose.Find("box")
		p, ok := s.SampleChannel("position", "", at)
		if !ok || box.x != 20 || box.y != 40 || p.([]any)[0] != 20. || p.([]any)[1] != 40. {
			t.Fatal(at, p)
		}
		v, _ := s.SampleChannel("fill", "", at)
		r, _ := s.SampleChannel("rotation", "", at)
		if v != box.fill.a.Hex() || r != float64(box.rotation) || float32(box.rotation) != 80*EaseAt(InCubic, float32(at)) {
			t.Fatal(at, v, r)
		}
		pose.Close()
	}
	if _, ok := s.SampleChannel("rotation", "word", 0); ok {
		t.Fatal("sampled the wrong channel")
	}
	if err := (Track{Property: "x", Keyframes: []Keyframe{}}).Validate(); err == nil {
		t.Fatal("empty keys")
	}
}

func TestTrackSequenceStagger(t *testing.T) {
	c := New(160, 90)
	a := c.Rect(0, 0, 8, 8).ID("a")
	b := c.Circle(5, 5, 2).ID("b")
	keys := []Keyframe{{Time: 0, Value: 10, Ease: InCubic}, {Time: 1, Value: 50}, {Time: 2, Value: 80}}
	a.Sequence(Track{Property: "x", Start: .5, Keyframes: keys},
		Track{Property: "x", Start: .5, From: 100, To: 110, Duration: 1})
	keys[0].Value = 999
	// A later call targets an earlier time. Adjacent tracks hold across gaps.
	a.Animate(Track{Property: "x", Start: 2.75, From: 90, To: 92, Duration: .25},
		Track{Property: "fill", From: "#FF000000", To: "#0000FFFF", Duration: 2})
	Stagger([]*Shape{a, b}, .5, Track{Property: "opacity", From: 0, To: 1, Duration: 1})
	if c.Duration() != 4 {
		t.Fatal(c.Duration())
	}
	for _, tc := range []struct {
		time        float64
		x, opa, opb matrix.Float
	}{
		{3.5, 105, 1, 1}, {3, 100, 1, 1}, {1, 15, 1, .5}, {2.625, 80, 1, 1},
		{.25, 10, .25, 0}, {1.5, 50, 1, 1}, {2, 65, 1, 1}, {2.875, 91, 1, 1}, {4, 110, 1, 1},
	} {
		f, err := c.AtTime(tc.time)
		if err != nil {
			t.Fatal(err)
		}
		s := f.Find("a")
		if s.x != tc.x || s.opacity != tc.opa || f.Find("b").opacity != tc.opb {
			t.Fatalf("t=%v got x=%v opacities %v, %v", tc.time, s.x, s.opacity, f.Find("b").opacity)
		}
		if tc.time == 1 && s.fill.a != (matrix.Color{.5, 0, .5, .5}) {
			t.Fatal(s.fill)
		}
	}
}

func TestTrackProperties(t *testing.T) {
	c := New(100, 100)
	a := c.Rect(10, 15, 5, 5).ID("r").Scale(1, 2).Opacity(.5).
		MoveFrom(-10, -4, 0, 2, LinearEase).ScaleFrom(0, 0, 2, LinearEase).FadeIn(0, 2)
	a.Animate(Track{Property: "pivot", From: []any{0, 0}, To: matrix.Vec2{10, 8}, Duration: 2},
		Track{Property: "stroke", From: "#000", To: "#fff", Duration: 2})
	for _, property := range []string{"width", "height", "radius", "strokeWidth", "blur", "rotation"} {
		a.Animate(Track{Property: property, From: 0, To: 10, Duration: 2})
	}
	c.Text("", 12).ID("text").Count(0, 101, 0, 2, LinearEase).Animate(
		Track{Property: "size", From: 10, To: 40, Duration: 2},
		Track{Property: "tracking", From: 0, To: 6, Duration: 2})
	c.Circle(0, 0, 10).ID("c").Animate(Track{Property: "radius", From: 0, To: 4, Duration: 2})
	f, err := c.AtTime(1)
	if err != nil {
		t.Fatal(err)
	}
	r := f.Find("r")
	if r.w != 5 || r.h != 5 || r.radius != 5 || r.width != 5 || r.blur != 5 || r.rotation != 5 ||
		r.opacity != .25 || r.scale != (matrix.Vec2{.5, 1}) || r.pivot != (matrix.Vec2{5, 4}) ||
		r.x != 5 || r.y != 13 || r.stroke.a != (matrix.Color{.5, .5, .5, 1}) {
		t.Fatalf("rect %+v", r)
	}
	txt := f.Find("text").text
	if txt.value != "51" || txt.size != 25 || txt.tracking != 3 {
		t.Fatal(txt)
	}
	if circle := f.Find("c"); circle.w != 4 || circle.h != 4 {
		t.Fatal(circle)
	}
}

func TestTrackPathFollowAndTrim(t *testing.T) {
	c := New(100, 100)
	p := new(Path).MoveTo(10, 10).LineTo(10, 50)
	c.Path(p).ID("line").Reveal(0, 2, LinearEase).Animate(
		Track{Property: "trimStart", From: 0, To: .5, Duration: 2})
	c.Circle(0, 0, 10).ID("dot").Follow(p, 0, 2, LinearEase, true)
	f, err := c.AtTime(1)
	if err != nil {
		t.Fatal(err)
	}
	q := f.Find("line").path
	dot := f.Find("dot")
	if q.Length() != 10 || q.PointAt(0) != (matrix.Vec2{10, 20}) ||
		q.PointAt(1) != (matrix.Vec2{dot.x, dot.y}) || !matrix.Approx(dot.rotation, 90) ||
		p.Length() != 40 {
		t.Fatalf("unexpected trim %v, marker %+v", q, dot)
	}
}

func TestTrackGlyphWordLayout(t *testing.T) {
	c := New(100, 100)
	c.SetAssets(testTextAssets(t))
	label := c.Text("AA é\nA", 20).ID("title").Align("left")
	label.Words(.5).FadeIn(0, 1)
	label.Letters(.25).MoveFrom(0, 10, 0, 1, LinearEase)
	if c.Duration() != 2 {
		t.Fatal(c.Duration())
	}
	f, err := c.AtTime(.75)
	if err != nil {
		t.Fatal(err)
	}
	glyphs, err := f.media.layout(nil, f.Find("title"))
	if err != nil || len(glyphs) != 4 {
		t.Fatalf("layout: %v, %d", err, len(glyphs))
	}
	for i, opacity := range []matrix.Float{.75, .75, .25, 0} {
		q := glyphs[i]
		baseline := matrix.Float(-22.5)
		if i == 3 {
			baseline += 25
		}
		if q.opacity != opacity || q.pos[0][1] != baseline+matrix.Float(i+1)*2.5 {
			t.Fatalf("glyph %d opacity %v at %v", i, q.opacity, q.pos)
		}
	}
	if label.text.each != nil {
		t.Fatal("sample changed source")
	}
}

func TestTrackValidation(t *testing.T) {
	for i, tr := range []Track{
		{Property: "missing", From: 0, To: 1, Duration: 1},
		{Property: "x", From: math.Inf(1), To: 1, Duration: 1},
		{Property: "x", From: 0, To: 1, Duration: 0},
		{Property: "x", From: 0, To: 1, Duration: 1, Start: math.NaN()},
		{Property: "x", From: 0, To: 1, Duration: 1, Ease: "oops"},
		{Property: "x", From: 0, To: 1, Duration: 1, Stagger: .1},
		{Property: "scale", From: 1, To: 1, Duration: 1},
		{Property: "follow", From: 0, To: 1, Duration: 1},
		{Property: "opacity", From: 0, To: 2, Duration: 1},
		{Property: "fill", From: "#zzz", To: "#fff", Duration: 1},
		{Property: "x", Keyframes: []Keyframe{{Value: 1}, {Value: 2}}},
		{Property: "x", Keyframes: []Keyframe{{Value: 1}, {Time: 1, Value: 2}}, Duration: 1},
	} {
		if tr.Validate() == nil {
			t.Errorf("bad track %d accepted", i)
		}
	}
	for _, s := range []*Shape{New(1, 1).Text("x", 12).Reveal(0, 1, OutExpo),
		New(1, 1).Save().Count(1, 10, 0, 1, OutBack),
		New(1, 1).Rect(0, 0, 1, 1).Animate(Track{Property: "opacity", Unit: "word", From: 0, To: 1, Duration: 1})} {
		if s.ValidateTracks() == nil {
			t.Error("wrong target accepted")
		}
	}
}

func TestTrackReverseTextUnits(t *testing.T) {
	for _, unit := range []string{"word", "glyph"} {
		c := New(320, 180)
		text := "A BC"
		c.Text(text, 20).ID("t").Animate(
			Track{Property: "opacity", Unit: unit, Stagger: .5, From: 0, To: 1, Duration: .5, Reverse: true},
			Track{Property: "opacity", Unit: unit, Stagger: .5, From: 1, To: 0, Duration: .5, Start: 2},
		)
		for _, at := range []float64{.25, 2.25, .25} {
			f, err := c.AtTime(at)
			if err != nil {
				t.Fatal(err)
			}
			want := []float32{0, 0, .5}
			if unit == "word" {
				want[1] = .5
			}
			if at > 2 {
				want = []float32{.5, 1, 1}
			}
			for i := range want {
				g := Glyph{Index: i, Word: min(i, 1)}
				f.Find("t").text.each(&g)
				if float32(g.Opacity) != want[i] {
					t.Fatalf("%s at %v glyph %d got %v, expected %v", unit, at, i, g.Opacity, want[i])
				}
			}
		}
	}
	if err := (Track{Property: "opacity", From: 0, To: 1, Duration: 1, Reverse: true}).Validate(); err == nil {
		t.Fatal("non-text reverse allowed")
	}
}
