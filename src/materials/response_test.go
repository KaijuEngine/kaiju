package materials

import (
	"encoding/json"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestResponseCurveAndInvalidInputs(t *testing.T) {
	fixture := Response{ID: "heat", Type: "float", Default: 5, Range: &[2]matrix.Float{-10, 10}, Tracks: []ResponseTrack{{Parameter: "x", Keys: []ResponseKey{
		{Position: .25, Value: []matrix.Float{2}},
		{Position: .5, Mode: "smooth", Value: []matrix.Float{6}},
		{Position: .75, Mode: "linear", Value: []matrix.Float{2}},
		{Position: 1, Mode: "step", Value: []matrix.Float{10}},
	}}}}
	target := func(id string) Type {
		if id == "x" {
			return Float
		}
		return ""
	}
	if err := ValidateResponses([]Response{fixture}, target); err != nil {
		t.Fatal(err)
	}
	for input, want := range map[matrix.Float]matrix.Float{-100: 2, -3.75: 2.625, 0: 6, 2.5: 4, 8: 2, 10: 10, 50: 10} {
		x, err := fixture.Normalize(input)
		if err != nil {
			t.Fatal(err)
		}
		if got := fixture.Tracks[0].Sample(x)[0]; matrix.Abs(got-want) > .00001 {
			t.Fatalf("%g -> %g, want %g", input, got, want)
		}
	}
	for _, bad := range []func(*Response){
		func(r *Response) { r.Default = 11 },
		func(r *Response) { r.Type = "number" },
		func(r *Response) { r.Type = "bool" },
		func(r *Response) { r.Type = "int"; r.Default = .7 },
		func(r *Response) { r.Range[0] = 10 },
		func(r *Response) { r.Tracks[0].Keys[0].Value[0] = matrix.Float(math.Inf(-1)) },
		func(r *Response) { r.Tracks[0].Keys[0].Value = nil },
		func(r *Response) { r.Tracks[0].Keys[1].Position = .2 },
		func(r *Response) { r.Tracks[0].Parameter = "missing" },
		func(r *Response) { r.Tracks = append(r.Tracks, r.Tracks[0]) },
	} {
		clone := fixture.Clone()
		bad(&clone)
		if err := ValidateResponses([]Response{clone}, target); err == nil {
			t.Fatalf("accepted %+v", clone)
		}
	}
	if err := ValidateResponses([]Response{fixture, fixture}, target); err == nil {
		t.Fatal("duplicate input ID")
	}
}

func FuzzResponseDefinitions(f *testing.F) {
	f.Add([]byte(`{"id":"charge","type":"float","range":[0,100],"tracks":[{"parameter":"tint","keys":[{"position":0,"value":[0,1,0]},{"position":1,"mode":"smooth","value":[0,0,1]}]}]}`))
	f.Add([]byte(`{"id":"flag","type":"bool","tracks":[{"parameter":"active","keys":[{"position":0,"value":[1]},{"position":1,"mode":"step","value":[0]}]}]}`))
	f.Add([]byte(`{"id":"bad","tracks":[{"parameter":"tint","keys":[null]}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 64<<10 {
			return
		}
		var r Response
		if json.Unmarshal(b, &r) != nil {
			return
		}
		targets := func(id string) Type {
			switch id {
			case "tint":
				return Color
			case "active":
				return Bool
			case "state":
				return Int
			case "value":
				return Float
			}
			return ""
		}
		if ValidateResponses([]Response{r}, targets) != nil {
			return
		}
		x, err := r.Normalize(r.Default)
		if err != nil || !(x >= 0 && x <= 1) {
			t.Fatal("invalid normalized default")
		}
		for i, track := range r.Tracks {
			got := track.Sample(x)
			if got != r.Clone().Tracks[i].Sample(x) {
				t.Fatal("unstable sample")
			}
			for _, k := range track.Keys {
				v := track.Sample(k.Position)
				for j := range k.Value {
					if v[j] != k.Value[j] {
						t.Fatal("key did not interpolate exactly")
					}
				}
			}
		}
	})
}
