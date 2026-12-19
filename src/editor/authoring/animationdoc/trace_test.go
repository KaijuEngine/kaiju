package animationdoc

import (
	"math"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/animation"
)

func traceClip(t *testing.T) *Document {
	t.Helper()
	m, err := NewDraft(animation.Clip{Name: "Signals", Duration: 1, Markers: []animation.Marker{{Name: "Peak", Time: .75}}, Cues: []animation.Cue{
		{Component: "motor", Event: "finish", Time: 1, Reverse: true},
		{Component: "motor", Event: "start", Time: 0, Reverse: true},
		{Component: "motor", Event: "arrive", Target: "lid", Marker: "Peak", Reverse: true},
		{Component: "sound", Event: "play", Time: .25},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTracePlaybackModes(t *testing.T) {
	m := traceClip(t)
	r := m.Revision()
	base, err := m.Trace(nil, nil, "", false)
	if err != nil || base.From != 0 || base.To != 1 || base.Mode != "once" || base.Start || len(base.Events) != 3 {
		t.Fatal(base, err)
	}
	want := CueOccurrence{Index: 2, Elapsed: .75, Time: .75, Target: "lid", Component: "motor", Event: "arrive"}
	if base.Events[1] != want {
		t.Fatal(base.Events)
	}
	for _, tc := range []struct {
		from, to float64
		mode     string
		start    bool
		indexes  []int
		elapsed  []float64
	}{
		{0, 0, "once", true, []int{1}, []float64{0}},
		{0, .25, "once", true, []int{1, 3}, []float64{0, .25}},
		{1, 0, "once", false, []int{2, 1}, []float64{.75, 0}},
		{.75, 1.25, "loop", false, []int{0, 1, 3}, []float64{1, 1, 1.25}},
		{1.25, .75, "loop", false, []int{1, 0, 2}, []float64{1, 1, .75}},
		{.25, 2, "pingpong", false, []int{2, 0, 2, 1}, []float64{.75, 1, 1.25, 2}},
		{1.75, .5, "pingpong", false, []int{2, 0, 2}, []float64{1.25, 1, .75}},
	} {
		trace, err := m.Trace(&tc.from, &tc.to, tc.mode, tc.start)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int
		var elapsed []float64
		for _, e := range trace.Events {
			ids = append(ids, e.Index)
			elapsed = append(elapsed, e.Elapsed)
			if e.Time != m.Clip().Cues[e.Index].Time {
				t.Fatal(e)
			}
		}
		if !slices.Equal(ids, tc.indexes) || !slices.Equal(elapsed, tc.elapsed) {
			t.Fatalf("%+v got %v at %v", tc, ids, elapsed)
		}
	}
	if m.Revision() != r || m.CanUndo() {
		t.Fatal("trace changed document")
	}
}

func TestTraceInvalidIntervals(t *testing.T) {
	m := traceClip(t)
	for _, tc := range []struct {
		from, to float64
		mode     string
		start    bool
		message  string
	}{
		{.1, 1, "once", true, "start requires from=0"},
		{-1, 1, "loop", false, "finite nonnegative"},
		{0, math.Inf(1), "once", true, "finite nonnegative"},
		{0, math.NaN(), "once", false, "finite nonnegative"},
		{0, 1, "repeat", true, "mode must be"},
		{0, 1 << 50, "pingpong", true, "clock precision"},
		{0, 100000, "loop", true, "budget exceeded"},
	} {
		trace, err := m.Trace(&tc.from, &tc.to, tc.mode, tc.start)
		if err == nil || !strings.Contains(err.Error(), tc.message) || len(trace.Events) != 0 {
			t.Fatalf("expected %q and no partial results, got %v and %d events", tc.message, err, len(trace.Events))
		}
	}
}
