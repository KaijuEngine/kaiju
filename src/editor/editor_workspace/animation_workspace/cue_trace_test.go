package animation_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
)

func TestReviewTraceControls(t *testing.T) {
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Signals", Duration: 2, Cues: []animation.Cue{
		{Component: "motor", Event: "arrive", Time: .5, Reverse: true},
		{Component: "audio", Event: "play", Target: "Lid", Time: 1},
		{Component: "motor", Event: "start"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	trace, err := readCueTrace(m, "", "", "once", true, true)
	if err != nil || trace.From != 2 || trace.To != 0 || trace.Start || len(trace.Events) != 1 {
		t.Fatal(trace, err)
	}
	body := new(Workspace).traceDetails(trace, 0)
	for _, s := range []string{"reverse", "#0", "self", "motor", "arrive"} {
		if !strings.Contains(body, s) {
			t.Fatalf("missing %q in %q", s, body)
		}
	}
	trace, err = readCueTrace(m, "0", "4", "pingpong", true, false)
	if err != nil || len(trace.Events) != 4 || trace.Events[3].Elapsed != 3.5 || trace.Events[3].Time != .5 {
		t.Fatal(trace, err)
	}
	body = new(Workspace).traceDetails(trace, 0)
	for _, s := range []string{"ping-pong", "including start", "Lid", "play", "3.5", "0.5", "Events 1–4 of 4"} {
		if !strings.Contains(body, s) {
			t.Fatalf("missing %q in %q", s, body)
		}
	}
	for _, tc := range []struct {
		from, to string
		start    bool
		message  string
	}{
		{"bad", "1", false, "From"},
		{"", "NaN", false, "To"},
		{"1", "2", true, "start requires from=0"},
		{"-1", "", false, "nonnegative"},
	} {
		if _, err := readCueTrace(m, tc.from, tc.to, "loop", tc.start, false); err == nil || !strings.Contains(err.Error(), tc.message) {
			t.Fatalf("%+v got %v", tc, err)
		}
	}
}

func TestReviewTracePages(t *testing.T) {
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Signals", Duration: 1, Cues: []animation.Cue{{Component: "motor", Event: "tick", Time: .5}}})
	if err != nil {
		t.Fatal(err)
	}
	trace, err := readCueTrace(m, "0", "33", "loop", false, false)
	if err != nil {
		t.Fatal(err)
	}
	first, last := new(Workspace).traceDetails(trace, 0), new(Workspace).traceDetails(trace, 1)
	if strings.Count(first, "tick") != 32 || strings.Contains(first, "32.5") || !strings.Contains(last, "32.5") || strings.Count(last, "tick") != 1 {
		t.Fatal(first, last)
	}
	trace, err = readCueTrace(m, "", "0", "once", false, false)
	if err != nil || !strings.Contains(new(Workspace).traceDetails(trace, 0), "No cues") {
		t.Fatal(trace, err)
	}
}
