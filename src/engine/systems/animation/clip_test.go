package animation

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func testClip() Clip {
	return Clip{Name: "Open", Duration: 3, Tracks: []Track{
		{Target: "Self", Property: "rotation", Axis: "x", Keys: []Key{{Value: 0}, {Time: 2, Value: 720}}},
		{Target: "Lid", Component: "chest", Property: "glow", Axis: "r", Keys: []Key{{Time: 1, Value: 0.4}}},
	}, Markers: []Marker{{Name: "Release", Time: 1.2}}, Cues: []Cue{
		{Time: 1.2, Component: "chest", Event: "release", Args: []json.RawMessage{json.RawMessage("0.25"), json.RawMessage("true")}},
	}}
}

func mustCompile(t *testing.T, clip Clip) *Plan {
	t.Helper()
	p, err := Compile(clip)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCompileClipImmutable(t *testing.T) {
	clip := testClip()
	p := mustCompile(t, clip)
	if !reflect.DeepEqual(clip, testClip()) {
		t.Fatal("source mutated")
	}
	want := p.Clip()
	if want.Version != 1 || want.FPS != 60 || want.Tracks[0].Target != "" || want.Tracks[0].Mode != "relative" || want.Tracks[1].Mode != "absolute" || want.Tracks[0].Keys[0].Interpolation != "linear" {
		t.Fatalf("missing defaults: %+v", want)
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Clip{clip, p.Clip()} {
		c.Tracks[0].Axis = "y"
		c.Tracks[0].Keys[0].Value = 300
		c.Markers[0].Name = "Edited"
		c.Cues[0].Event = "Edited"
		c.Cues[0].Args[0][0] = '1'
		c.Cues[0].Args[1] = nil
	}
	if got := p.Clip(); !reflect.DeepEqual(again.Clip(), got) || p.Sample(0, 1) != 360 {
		t.Fatalf("compiled clip aliased editable source or failed to round-trip: %+v", got)
	}
}

func TestDecodeStrict(t *testing.T) {
	const base = `{"name":"Door","duration":2,`
	const channel = `"tracks":[{"property":"rotation","axis":"x","keys":[`
	for _, fields := range []string{
		`"fps":30,"fps":60`, `"FPS":60`, `"version":2`, `"fps":null`, `"tracks":null`,
		channel + `{"time":0,"value":null}]}]`,
		channel + `{"time":0}]}]`,
		channel + `{"value":0}]}]`,
		channel + `{"time":0,"value":0,"tangent":3}]}]`,
		channel + `{"time":0,"value":1e500}]}]`,
		`"cues":[{"component":"c","event":"jump"}]`,
		`"markers":[{"name":"impact"}]`,
		`"markers":[{"name":"impact","time":5}]`,
		`"markers":[{"name":"impact","time":0,"time":0}]`,
		`"markers":[{"name":"impact","time":null}]`,
		`"cues":[{"time":0,"component":"c","event":"jump","args":[null]}]`,
	} {
		if _, err := Decode([]byte(base + fields + "}")); err == nil {
			t.Errorf("accepted %s", fields)
		}
	}
	p, err := Decode([]byte(base + channel + `{"time":0,"value":0}]}]}`))
	if err != nil || p.Sample(0, 1) != 0 {
		t.Fatal("valid zero key", err)
	}
}

func TestClipValidation(t *testing.T) {
	for name, change := range map[string]func(*Clip){
		"name":             func(c *Clip) { c.Name = " " },
		"duration":         func(c *Clip) { c.Duration = 0 },
		"fps":              func(c *Clip) { c.FPS = math.NaN() },
		"target":           func(c *Clip) { c.Tracks[0].Target = " " },
		"axis":             func(c *Clip) { c.Tracks[0].Axis = "xy" },
		"property":         func(c *Clip) { c.Tracks[0].Property = "move" },
		"component axis":   func(c *Clip) { c.Tracks[1].Axis = "t" },
		"component mode":   func(c *Clip) { c.Tracks[1].Mode = "relative" },
		"keys":             func(c *Clip) { c.Tracks[0].Keys = nil },
		"duplicate times":  func(c *Clip) { c.Tracks[0].Keys[1].Time = 0 },
		"duplicate tracks": func(c *Clip) { c.Tracks[1] = c.Tracks[0]; c.Tracks[1].Target = "" },
		"key outside":      func(c *Clip) { c.Tracks[0].Keys[1].Time = 4 },
		"interpolation":    func(c *Clip) { c.Tracks[0].Keys[1].Interpolation = "spline" },
		"tangent":          func(c *Clip) { c.Tracks[0].Keys[0].In = math.Inf(-1) },
		"nonfinite":        func(c *Clip) { c.Tracks[0].Keys[0].Value = math.NaN() },
		"marker":           func(c *Clip) { c.Markers = append(c.Markers, c.Markers[0]) },
		"args":             func(c *Clip) { c.Cues[0].Args[0] = json.RawMessage("[1,") },
		"cue":              func(c *Clip) { c.Cues[0].Component = "" },
	} {
		t.Run(name, func(t *testing.T) {
			c := testClip()
			change(&c)
			if _, err := Compile(c); err == nil {
				t.Error("accepted invalid clip")
			}
		})
	}
}

func TestCurveSampling(t *testing.T) {
	for _, tc := range []struct {
		interpolation          string
		quarter, threeQuarters float64
	}{
		{"step", 0, 0}, {"linear", 2, 6}, {"auto", 2, 6}, {"smooth", 1.25, 6.75},
		{"in", 0.5, 4.5}, {"out", 3.5, 7.5}, {"inout", 1, 7},
		// Tangents 4,4 over two seconds with delta 8 form a straight line.
		{"cubic", 2, 6},
	} {
		t.Run(tc.interpolation, func(t *testing.T) {
			c := testClip()
			c.Tracks[0].Keys = []Key{{Time: 0.5, Interpolation: tc.interpolation, Out: 4}, {Time: 2.5, Value: 8, In: 4}}
			p := mustCompile(t, c)
			for seconds, want := range map[float64]float64{-1: 0, 0.5: 0, 1: tc.quarter, 2: tc.threeQuarters, 2.5: 8, 3: 8, 4: 8} {
				if got := p.Sample(0, seconds); got != want {
					t.Errorf("at %v got %v, want %v", seconds, got, want)
				}
				if got := p.Sample(1, seconds); got != 0.4 {
					t.Errorf("single-key track changed at %v", seconds)
				}
			}
		})
	}
}

func TestCurveRange(t *testing.T) {
	c := testClip()
	c.Tracks[1].Keys[0].Value = 1e50
	c.Tracks[0].Keys = []Key{{Interpolation: "cubic", Out: 12}, {Time: 2, In: -12}}
	p := mustCompile(t, c)
	if p.Sample(1, 0) != 1e50 {
		t.Fatal("lost component precision")
	}
	if low, high := p.Range(0); low != 0 || high != 6 {
		t.Fatal(low, high)
	}
	// x*(x-0.5)*(x-1) has two interior extrema even though the keys agree.
	c.Tracks[0].Keys = []Key{{Interpolation: "cubic", Out: 0.5}, {Time: 1, In: 0.5}}
	p = mustCompile(t, c)
	v := math.Sqrt(3) / 36
	if low, high := p.Range(0); math.Abs(low+v) > 1e-14 || math.Abs(high-v) > 1e-14 {
		t.Fatal(low, high)
	}
}

func TestAutomaticTangents(t *testing.T) {
	c := testClip()
	keys := []Key{{Time: 0, Value: 7}, {Time: 0.1, Value: 6}, {Time: 1.9, Value: 5}, {Time: 2, Value: 8}, {Time: 2.3, Value: 8}, {Time: 2.99, Value: 9}}
	for i := range keys {
		keys[i].Interpolation = "auto"
	}
	c.Tracks[0].Keys = keys
	p := mustCompile(t, c)
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		prev := a.Value
		for j := 1; j <= 1000; j++ {
			v := p.Sample(0, a.Time+(b.Time-a.Time)*float64(j)/1000)
			if v < min(prev, b.Value)-1e-12 || v > max(prev, b.Value)+1e-12 {
				t.Fatalf("non-monotonic segment %d, %g → %g → %g", i, prev, v, b.Value)
			}
			prev = v
		}
	}
}
