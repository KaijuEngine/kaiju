package sequence

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	cs "kaijuengine.com/engine/component_schema"
	"kaijuengine.com/matrix"
)

func testDoc(tracks ...Track) Document {
	return Document{Root: "main", Clips: []Clip{{ID: "main", Name: "Main", Duration: 1, Speed: 1, Mode: "once", Tracks: tracks}}}
}

func TestSequenceSampling(t *testing.T) {
	d := testDoc(
		Track{Property: "transform.position", Keys: []Key{{Value: matrix.Vec3{}, Interpolation: "bezier", Out: &matrix.Vec3{0, 4, 0}}, {Time: 1, Value: matrix.Vec3{8, 0, 0}, In: &matrix.Vec3{8, 4, 0}}}},
		Track{Property: "sprite.tint", Keys: []Key{{Value: matrix.ColorWhite()}, {Time: 1, Value: matrix.ColorRed()}}},
		Track{Property: "sprite.variation", Keys: []Key{{Value: "neutral"}, {Time: .75, Value: "happy"}}},
		Track{Target: "camera", Property: "camera.width", Keys: []Key{{Value: 8, Interpolation: "smooth"}, {Time: 1, Value: 16}}},
		Track{Property: "event", Keys: []Key{{Time: .5, Value: "jump"}}})
	p, err := d.Compile()
	if err != nil {
		t.Fatal(err)
	}
	mid := p.Sample(.5)
	if len(mid) != 4 || mid[2].Value != "neutral" || p.Sample(.75)[2].Value != "happy" || p.Sample(.25)[3].Value != 9.25 {
		t.Fatal(mid)
	}
	var position matrix.Vec3
	var tint matrix.Color
	if err := Assign(reflect.ValueOf(&position).Elem(), mid[0].Value); err != nil || position != (matrix.Vec3{4, 3, 0}) {
		t.Fatal(position, err)
	}
	if err := Assign(reflect.ValueOf(&tint).Elem(), mid[1].Value); err != nil || tint != (matrix.Color{1, .5, .5, 1}) {
		t.Fatal(tint, err)
	}
}

func TestSequenceReusableClips(t *testing.T) {
	d := testDoc()
	d.Clips[0].Children = []Child{{Clip: "outer", Target: "a", Speed: 2}, {Clip: "outer", Target: "b", Speed: 2, Start: .5}}
	d.Clips = append(d.Clips, Clip{ID: "outer", Name: "Outer", Duration: 1, Mode: "once", Speed: 1, Children: []Child{{Clip: "leaf", Speed: 1}}},
		Clip{ID: "leaf", Name: "Move", Duration: 2, Mode: "once", Speed: 2, Tracks: []Track{{Property: "sprite.opacity", Keys: []Key{{Value: 0}, {Time: 2, Value: 1}}}, {Property: "event", Keys: []Key{{Time: 1, Value: "mark"}}}}})
	p, err := d.Compile()
	if err != nil {
		t.Fatal(err)
	}
	if values := p.Sample(.75); values[0].Target != "a" || values[0].Value != 1. || values[1].Target != "b" || values[1].Value != .5 {
		t.Fatal(values)
	}
	cues, err := p.Events(0, 1)
	if err != nil || len(cues) != 2 || cues[0].Target != "a" || cues[1].Time != .75 {
		t.Fatal(cues, err)
	}
	d.Clips[0].Children[1].Start = .25
	d.Clips[0].Children[1].Target = "a"
	if err := d.Validate(); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("accepted simultaneous writes: %v", err)
	}
	d.Clips[2].Children = []Child{{Clip: "main", Speed: 1}}
	if err := d.Validate(); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("accepted cycle: %v", err)
	}
}

func TestSequenceEvents(t *testing.T) {
	d := testDoc(Track{Property: "event", Keys: []Key{{Value: "start"}, {Time: .25, Value: "quarter"}, {Time: 1, Value: "end"}}})
	for _, tc := range []struct {
		mode string
		want []string
		time float64
	}{
		{"once", []string{"quarter", "end"}, 1},
		{"loop", []string{"quarter", "end", "start", "quarter", "end", "start", "quarter"}, .75},
		{"pingpong", []string{"quarter", "end", "quarter", "start", "quarter"}, .25},
	} {
		d.Clips[0].Mode = tc.mode
		p, err := d.Compile()
		if err != nil {
			t.Fatal(err)
		}
		if initial := p.InitialEvents(); len(initial) != 1 || initial[0].Value != "start" {
			t.Fatal(initial)
		}
		var got []string
		for _, span := range [][2]float64{{0, .25}, {.25, 1}, {1, 2.5}} {
			cues, err := p.Events(span[0], span[1])
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cues {
				got = append(got, c.Value.(string))
			}
		}
		if !slices.Equal(got, tc.want) || p.PlaybackTime(1.75) != tc.time {
			t.Fatal(tc.mode, got, p.PlaybackTime(1.75))
		}
	}
}

func TestSequenceAccumulatedBoundary(t *testing.T) {
	// Typical accumulated game clocks can be a few ulps short of the turn.
	for _, mode := range []string{"once", "loop", "pingpong"} {
		d := testDoc(Track{Property: "audio.play", Keys: []Key{{Value: "intro"}, {Time: 1, Value: "end"}}},
			Track{Property: "sprite.region", Keys: []Key{{Value: "a"}, {Time: 1, Value: "b"}}})
		d.Clips[0].Mode = mode
		p, err := d.Compile()
		if err != nil {
			t.Fatal(err)
		}
		var t0 float64
		for range 10 {
			t0 += .1
		}
		cues, err := p.Events(.9, t0)
		expect, n := 1., 1
		if mode == "loop" {
			expect, n = 0, 2
		}
		if err != nil || len(cues) != n || p.PlaybackTime(t0) != expect || p.Sample(t0)[0].Value != "b" {
			t.Errorf("%s at %0.18f: %v, time %v, %v", mode, t0, cues, p.PlaybackTime(t0), err)
		}
		if repeated, err := p.Events(t0, 1.1); err != nil || len(repeated) != 0 {
			t.Errorf("%s fired twice: %v", mode, repeated)
		}
	}
}

func TestSequenceRejectInvalid(t *testing.T) {
	const example = `{"root":"a","clips":[{"id":"a","name":"A","duration":1,"speed":1,"mode":"once","tracks":[{"property":"transform.position","keys":[{"value":[0,0,0],"out":[1,2,3],"interpolation":"bezier"},{"value":[3,2,1],"in":[2,2,1],"time":1}]}]}]}`
	if _, err := Decode(example); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"[1,2]", "[1,null,2]", "[1,2,3,4]"} {
		if _, err := Decode(strings.Replace(example, "[1,2,3]", bad, 1)); err == nil {
			t.Fatal("accepted control point", bad)
		}
	}
	for _, track := range []Track{
		{Property: "sprite.region", Keys: []Key{{Value: "id", Interpolation: "linear"}}},
		{Property: "transform.position", Keys: []Key{{Value: matrix.Vec2{1, 1}}}},
		{Property: "transform.position", Keys: []Key{{Value: matrix.Vec3{}, Interpolation: "bezier"}}},
		{Property: "component.demo.speed", Keys: []Key{{Value: nil}}},
		{Property: "sprite.opacity", Keys: []Key{{Value: 1.1}}},
		{Property: "sprite.opacity", Keys: []Key{{Value: 0}, {Value: 1}}},
		{Property: "event", Keys: []Key{{Time: 2, Value: "too late"}}},
		{Property: "ui.line.reveal", Keys: []Key{{Value: 2}}},
		{Property: "ui.line.unknown", Keys: []Key{{Value: "secret"}}},
		{Property: "physics.mass", Keys: []Key{{Value: 3}}},
	} {
		if err := testDoc(track).Validate(); err == nil {
			t.Fatalf("accepted %+v", track)
		}
	}
	t1 := Track{Property: "component.example.Meter.amount", Keys: []Key{{Value: 3}, {Time: 1, Value: 4}}}
	f := cs.Field{Name: "amount", Kind: cs.Int}
	if err := ValidateField(t1, f); err == nil {
		t.Fatal("accepted implicit field")
	}
	f.Animatable = true
	if err := ValidateField(t1, f); err == nil {
		t.Fatal("accepted fractional integer interpolation")
	}
	t1.Keys[0].Interpolation = "step"
	if err := ValidateField(t1, f); err != nil {
		t.Fatal(err)
	}
	f.Max = []byte("3")
	if err := ValidateField(t1, f); err == nil {
		t.Fatal("ignored bounds")
	}
}
