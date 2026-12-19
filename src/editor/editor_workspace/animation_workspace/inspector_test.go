package animation_workspace

import (
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
)

func keyTestWorkspace(t *testing.T) *Workspace {
	t.Helper()
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Test", Duration: 1, FPS: 24})
	if err != nil {
		t.Fatal(err)
	}
	return &Workspace{model: m, time: .5}
}

func TestKeyLocalPose(t *testing.T) {
	for _, tc := range []struct {
		label                  string
		f                      Field
		absolute               bool
		value, initial, stored float64
		interpolation          string
	}{
		{"position", Field{Channel: animation.Track{Property: "position", Axis: "x"}, Value: 12}, false, 15, 0, 3, "linear"},
		{"multi turn", Field{Channel: animation.Track{Property: "rotation", Axis: "z"}, Value: -30}, false, 690, 0, 720, "linear"},
		{"scale ratio", Field{Channel: animation.Track{Property: "scale", Axis: "y"}, Value: 2}, false, 5, 1, 2.5, "linear"},
		{"absolute", Field{Channel: animation.Track{Property: "rotation", Axis: "z"}, Value: 45}, true, 90, 45, 90, "linear"},
		{"Go", Field{Channel: animation.Track{Component: "test", Target: "other", Property: "Visible"}, Step: true}, false, 1, 0, 1, "step"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			w := keyTestWorkspace(t)
			w.absolute = tc.absolute
			ops, err := w.keyOps(tc.f, tc.value)
			if err != nil {
				t.Fatal(err)
			}
			if !w.edit(ops...) {
				t.Fatal("rejected")
			}
			tracks := w.model.Clip().Tracks
			if len(tracks) != 1 || len(tracks[0].Keys) != 2 {
				t.Fatalf("tracks: %#v", tracks)
			}
			keys := tracks[0].Keys
			if keys[0].Time != 0 || keys[0].Value != tc.initial || keys[1].Time != .5 || keys[1].Value != tc.stored || keys[0].Interpolation != tc.interpolation {
				t.Fatalf("keys: %#v", keys)
			}
			if v := w.sampledValue(tc.f); v != tc.value {
				t.Fatalf("sampled %v", v)
			}
			if !w.model.Undo() || len(w.model.Clip().Tracks) != 0 {
				t.Fatal("initial reference and key must undo together")
			}
		})
	}
}

func TestKeyPreservesExistingCurve(t *testing.T) {
	w := keyTestWorkspace(t)
	f := Field{Channel: animation.Track{Property: "position", Axis: "z"}, Value: 2}
	key := animation.Key{Time: .5, Value: 8, Interpolation: "cubic", In: -3, Out: 12}
	if err := w.model.Apply(animationdoc.Op{Op: "key", Track: -1, Channel: f.Channel, Key: key}); err != nil {
		t.Fatal(err)
	}
	w.absolute = true
	ops, err := w.keyOps(f, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !w.edit(ops...) {
		t.Fatal("rejected")
	}
	key.Value = 3
	got := w.model.Clip().Tracks[0]
	if got.Mode != "relative" || len(got.Keys) != 1 || got.Keys[0] != key {
		t.Fatalf("lost curve: %#v", got)
	}
	if err := w.model.Apply(animationdoc.Op{Op: "state", Track: 0, State: animationdoc.State{Muted: true}}); err != nil {
		t.Fatal(err)
	}
	if v := w.sampledValue(f); v != f.Value {
		t.Fatalf("muted sample %v", v)
	}
}

func TestStepAndZeroReference(t *testing.T) {
	w := keyTestWorkspace(t)
	w.seek(.501)
	w.step(-1)
	if w.time != .5 {
		t.Fatalf("back %v", w.time)
	}
	w.step(1)
	if w.time != 13.0/24 {
		t.Fatalf("next %v", w.time)
	}
	w.seek(0)
	w.step(-1)
	if w.time != 0 {
		t.Fatal(w.time)
	}
	f := Field{Channel: animation.Track{Property: "scale", Axis: "y"}}
	if _, err := w.keyOps(f, 1); err == nil {
		t.Fatal("relative scale divided by zero")
	}
	w.absolute = true
	if ops, err := w.keyOps(f, 1); err != nil || len(ops) != 1 {
		t.Fatalf("absolute scale: %v, %v", ops, err)
	}
}
