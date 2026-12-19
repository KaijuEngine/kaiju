package authoring

import (
	"context"
	"math"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

func TestAnimationAnalysisWorld(t *testing.T) {
	d := open(t, fixture(t), "")
	base := call(t, d, "stage.create", args{"kind": "cube", "name": "Base", "rotation": matrix.Vec3{0, 0, 90}, "scale": matrix.Vec3{2, 2, 2}}).(args)
	call(t, d, "stage.create", args{"kind": "cube", "name": "Handle", "parent": base["id"], "position": matrix.Vec3{0, 2, 0}})
	call(t, d, "stage.create", args{"kind": "cube", "name": "Stop", "position": matrix.Vec3{0, 6, 0}})
	links, err := d.AnimationAnalysisLinks("Base", map[string]string{"handle": "Handle", "stop": "Stop"})
	if err != nil {
		t.Fatal(err)
	}
	clip := animation.Clip{Name: "Lift", Duration: 1, Tracks: []animation.Track{
		{Property: "position", Axis: "y", Keys: []animation.Key{{}, {Time: 1, Value: 1}}},
		{Target: "handle", Property: "position", Axis: "x", Keys: []animation.Key{{}, {Time: 1, Value: 1}}},
	}, Checks: []animation.Check{
		{Name: "clear floor", Kind: "clearance", Target: "handle", Point: matrix.Vec3{.5, 0, 0}, Value: 3, Tolerance: .001},
		{Name: "clear stop", Kind: "clearance", Target: "handle", Point: matrix.Vec3{.5, 0, 0}, Obstacle: "stop", Value: .1},
		{Name: "speed limit", Kind: "speed", Target: "handle", Value: 3, Tolerance: .001},
		{Name: "handle at half", Kind: "point", Target: "handle", Time: .5, Value: 3.5, Tolerance: .001},
	}}
	m, err := animationdoc.NewDraft(clip)
	if err != nil {
		t.Fatal(err)
	}
	opts := AnimationAnalysisOptions{Samples: 5, Target: "handle", Point: matrix.Vec3{.5, 0, 0}}
	r, err := d.AnalyzeAnimation(t.Context(), m, links, opts)
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed || len(r.Path) != 5 || math.Abs(r.Distance-3) > .001 || math.Abs(r.PeakSpeed-3) > .001 || !r.Checks[0].Passed || r.Checks[1].Actual >= 0 || !r.Checks[2].Passed || !r.Checks[3].Passed {
		t.Fatal(r.Details(), r.Path)
	}
	for _, pt := range r.Path {
		view, err := d.AnimationAt(t.Context(), "Base", m, pt.Time, false, links)
		if err != nil {
			t.Fatal(err)
		}
		e, _ := view.find("Handle")
		if want := e.transform().WorldMatrix().TransformPoint(opts.Point); pointDistance(pt.Position, want) > .001 {
			t.Fatalf("got %v, render posed %v", pt.Position, want)
		}
	}
	slower := m.Clone()
	if err := slower.Apply(animationdoc.Op{Op: "key", Track: 1, Key: animation.Key{Time: 1, Value: 0}}); err != nil {
		t.Fatal(err)
	}
	comparison, err := d.CompareAnimations(t.Context(), m, slower, links, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(comparison.Regressions) != 1 || len(comparison.Improvements) != 1 || math.Abs(comparison.MaxSeparation-2) > .001 || comparison.Phase != 1 {
		t.Fatal(comparison.Details())
	}
}

func TestAnimationAnalysisWithoutStage(t *testing.T) {
	d := new(Document)
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Signals", Duration: 1, Markers: []animation.Marker{{Name: "Apex", Time: .5}}, Cues: []animation.Cue{
		{Component: "Test", Event: "End", Time: .8}, {Component: "Test", Event: "Begin", Marker: "Apex"},
	}, Tracks: []animation.Track{{Property: "position", Axis: "x", Keys: []animation.Key{{Interpolation: "cubic", Out: 4}, {Time: 1, In: -4}}}}, Checks: []animation.Check{
		{Name: "loop", Kind: "loop"},
		{Name: "tangents", Kind: "velocity", Tolerance: 7.9},
		{Name: "overshoot", Kind: "max", Property: "position", Axis: "x", Value: .999, Tolerance: .001},
		{Name: "apex", Kind: "value", Marker: "Apex", Property: "position", Axis: "x", Value: 1},
		{Name: "cue", Kind: "cue", Component: "Test", Event: "Begin", Time: .51, Tolerance: .011},
		{Name: "order", Kind: "order", Component: "Test", Event: "End", After: "Begin"},
		{Name: "missing cue", Kind: "cue", Component: "Test", Event: "Unknown"},
		{Name: "missing target", Kind: "speed"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := d.AnalyzeAnimation(t.Context(), m, nil, AnimationAnalysisOptions{Samples: 2})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, true, true, true, true, false, false} {
		if r.Checks[i].Passed != want {
			t.Fatalf("check %d: %s", i, r.Details())
		}
	}
	if r.Passed || r.Tracks[0].VelocityGap != 8 || r.Cues[0].Time != .5 || m.Clip().Cues[0].Event != "End" || !strings.Contains(r.Details(), "missing event Unknown") {
		t.Fatal(r.Details())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.AnalyzeAnimation(ctx, m, nil, AnimationAnalysisOptions{}); err == nil {
		t.Fatal("ignored cancellation")
	}
	if _, err := d.AnalyzeAnimation(t.Context(), m, nil, AnimationAnalysisOptions{Samples: 99999999}); err == nil {
		t.Fatal("ignored sample cap")
	}
}
