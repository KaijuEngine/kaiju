package animation

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
)

func TestAnchoredSchedule(t *testing.T) {
	const data = `{
		"name":"Test","duration":1,"fps":1,
		"markers":[{"time":0.64,"name":"Top","protected":true}],
		"tracks":[{"property":"position","axis":"x","keys":[
			{"time":0.1,"value":0,"interpolation":"cubic","out":40},
			{"time":0.2,"value":0,"in":-40}]}],
		"cues":[
			{"component":"motor","event":"left","marker":"Top","offset":-0.04},
			{"component":"motor","event":"second","crossing":{"property":"position","axis":"x","value":0.75,"direction":"falling"}},
			{"component":"motor","event":"first","crossing":{"property":"position","axis":"x","value":0.75},"reverse":true}]
	}`
	p, err := Decode([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	c := p.Clip()
	for i, want := range []float64{.6, .175, .125} {
		if math.Abs(c.Cues[i].Time-want) > 1e-12 {
			t.Fatalf("cue %d at %g, expected %g", i, c.Cues[i].Time, want)
		}
	}
	var events []int
	if err := p.VisitCrossings(0, 2, "pingpong", func(i int, _ float64) { events = append(events, i) }); err != nil || !slices.Equal(events, []int{2, 1, 0, 2}) {
		t.Fatal(events, err)
	}
	c.Cues[2].Crossing.Value = 10
	if p.Clip().Cues[2].Crossing.Value != .75 {
		t.Fatal("mutable crossing aliases plan")
	}
	if _, err := Compile(c); err == nil {
		t.Fatal("unreachable crossing accepted")
	}
	source, _ := json.Marshal(p.Clip())
	reopened, err := Decode(source)
	if err != nil || !reopened.Clip().Markers[0].Protected || reopened.Clip().Cues[2].Time != p.Clip().Cues[2].Time {
		t.Fatal("round trip", err)
	}
}

func TestCrossingKinds(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want float64
	}{
		{"step", 1}, {"inout", .25}, {"linear", .125}, {"in", math.Sqrt(.125)}, {"out", 1 - math.Sqrt(.875)},
	} {
		c := Clip{Name: "Test", Duration: 1,
			Tracks: []Track{{Target: "Object", Component: "motor", Property: "level", Keys: []Key{{Interpolation: tc.kind}, {Time: 1, Value: 8}}}},
			Cues:   []Cue{{Component: "sound", Event: "begin", Crossing: &Crossing{Target: "Object", Component: "motor", Property: "level", Value: 1, Direction: "rising"}}}}
		p, err := Compile(c)
		if err != nil || math.Abs(p.Clip().Cues[0].Time-tc.want) > 1e-12 {
			t.Fatalf("wrong crossing %s, %v", tc.kind, err)
		}
	}
}

func TestRejectInvalidAnchors(t *testing.T) {
	for _, field := range []string{
		`"offset":1`, `"marker":"unknown"`, `"marker":"Hit","offset":2`,
		`"crossing":{"property":"position","axis":"x"}`,
		`"crossing":{"property":"position","axis":"x","value":0.5,"direction":"up"}`,
		`"crossing":{"property":"position","axis":"y","value":0.5}`,
		`"crossing":{"property":"position","axis":"x","value":0.5},"marker":"Hit"`,
	} {
		if _, err := Decode([]byte(`{"name":"Test","duration":1,
		"tracks":[{"property":"position","axis":"x","keys":[{"time":0,"value":-1},{"time":1,"value":1}]}],
		"markers":[{"name":"Hit","time":0.5}],"cues":[{"component":"test","event":"hit","time":0,` + field + `}]}`)); err == nil {
			t.Fatal("accepted", field)
		}
	}
}
