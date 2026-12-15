package materialstudio

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
)

func FuzzStudioAuthoringSource(f *testing.F) {
	seed, _ := FromPreset("toon-glass")
	if err := SetLighting(&seed, DefaultLighting("layer.toon", "diffuse")); err != nil {
		f.Fatal(err)
	}
	if err := SetMask(&seed, PaintMask{Layer: "layer.highlight", Strokes: []Stroke{{Points: []matrix.Vec2{{.4, .3}}, Radius: .1, Hardness: .7, Strength: 1, Spacing: .1}}}); err != nil {
		f.Fatal(err)
	}
	response, err := ResponsePreset(seed, "charge")
	if err != nil {
		f.Fatal(err)
	}
	if err := SetResponse(&seed, response); err != nil {
		f.Fatal(err)
	}
	type envelope struct{ Studio State }
	bytes, err := json.Marshal(envelope{seed})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(bytes)
	f.Add([]byte(`{"Studio":{"document":{"version":1,"outputs":{"color":"missing"}},"lighting":[null]}}`))
	f.Add([]byte(`{"Studio":{"responses":[{}],"masks":[{"layer":"unknown"}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128<<10 {
			return
		}
		state, err := ReadSource(data)
		if err != nil {
			return
		}
		next := state.Clone()
		if Revision(state) != Revision(next) {
			t.Fatal("cloning changed serialized source")
		}
		encoded, err := json.Marshal(envelope{next})
		if err != nil {
			t.Fatal(err)
		}
		round, err := ReadSource(encoded)
		if err != nil || Revision(state) != Revision(round) {
			t.Fatal("unstable source roundtrip", err)
		}
		for _, c := range next.Lighting {
			candidate := next.Clone()
			before := Revision(candidate)
			if err := SetLighting(&candidate, c); err != nil && before != Revision(candidate) {
				t.Fatal("failed lighting gesture changed source")
			}
		}
	})
}
