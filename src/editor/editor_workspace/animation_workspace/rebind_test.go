package animation_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/systems/animation"
)

func rebindWorkspace(t *testing.T) *Workspace {
	t.Helper()
	w := keyTestWorkspace(t)
	ch := animation.Track{Property: "position", Axis: "x"}
	crossing := &animation.Crossing{Property: "position", Axis: "x", Value: 0.5, Direction: "rising"}
	err := w.model.Apply(
		animationdoc.Op{Op: "key", Track: -1, Channel: ch, Key: animation.Key{Interpolation: "cubic", Out: 8}},
		animationdoc.Op{Op: "key", Track: 0, Key: animation.Key{Time: 1, Value: 1, In: -4}},
		animationdoc.Op{Op: "cue", Index: -1, Cue: animation.Cue{Target: "receiver", Component: "Gate", Event: "Pass", Crossing: crossing}},
		animationdoc.Op{Op: "state", Track: 0, State: animationdoc.State{Solo: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRebindPreservesCurveCrossingAndUndo(t *testing.T) {
	w := rebindWorkspace(t)
	before := w.model.Clip()
	rev := w.model.Revision()
	dst := animation.Track{Target: "lid", Property: "rotation", Axis: "z", Mode: "absolute"}
	ops, err := w.rebindOps(0, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !w.edit(ops...) {
		t.Fatal("edit rejected")
	}
	after := w.model.Clip()
	tr := after.Tracks[0]
	if !matchesChannel(tr, dst) || tr.Mode != dst.Mode || !w.model.State(0).Solo || !slices.Equal(before.Tracks[0].Keys, tr.Keys) {
		t.Fatalf("rebound track: %+v", tr)
	}
	q := after.Cues[0]
	x := q.Crossing
	if q.Target != "receiver" || q.Time != before.Cues[0].Time || x.Target != "lid" || x.Property != "rotation" || x.Axis != "z" || x.Value != 0.5 || x.Direction != "rising" {
		t.Fatalf("rebound crossing: %+v (%+v)", q, x)
	}
	if !w.model.Undo() || w.model.Revision() != rev || w.model.Clip().Cues[0].Crossing.Target != "" {
		t.Fatal("one undo must restore the source and its cue")
	}
}

func TestRebindRejectsCollisionOrProtection(t *testing.T) {
	dst := animation.Track{Property: "scale", Axis: "y", Mode: "relative"}
	for _, op := range []animationdoc.Op{
		{Op: "key", Track: -1, Channel: dst, Key: animation.Key{Value: 1}},
		{Op: "state", Track: 0, State: animationdoc.State{Locked: true}},
		{Op: "protect", Kind: "track", Track: 0, Protected: true},
		{Op: "protect", Kind: "key", Track: 0, Index: 1, Protected: true},
	} {
		w := rebindWorkspace(t)
		if err := w.model.Apply(op); err != nil {
			t.Fatal(err)
		}
		before := w.model.Revision()
		ops, err := w.rebindOps(0, dst, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.model.Apply(ops...); err == nil || w.model.Revision() != before {
			t.Fatalf("invalid rebind changed document or was accepted after %+v", op)
		}
	}
}

func TestRebindRejectsAliasesOfOneEntity(t *testing.T) {
	w := rebindWorkspace(t)
	w.links = map[string]string{"": "owner", "arm": "owner"}
	dst := animation.Track{Property: "scale", Axis: "x", Mode: "relative"}
	if err := w.model.Apply(animationdoc.Op{Op: "key", Track: -1, Channel: dst, Key: animation.Key{Value: 1}}); err != nil {
		t.Fatal(err)
	}
	dst.Target = "arm"
	if _, err := w.rebindOps(0, dst, nil); err == nil {
		t.Fatal("rebound two tracks to the same physical axis")
	}
	w.links["arm"] = "other"
	if _, err := w.rebindOps(0, dst, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRebindComponentValidation(t *testing.T) {
	w := rebindWorkspace(t)
	schema := func(id string) (component_schema.Component, error) {
		return component_schema.Component{ID: id, Fields: []component_schema.Field{
			{Name: "Active", Kind: component_schema.Bool, Animate: true},
			{Name: "Opacity", Kind: component_schema.Float, Animate: true, Max: []byte("1")},
			{Name: "Center", Kind: component_schema.Vec3, Animate: true},
		}}, nil
	}
	dst := animation.Track{Target: "lamp", Component: "Light", Mode: "absolute"}
	for _, p := range []string{"Active", "Opacity", "Center"} {
		dst.Property = p
		if _, err := w.rebindOps(0, dst, schema); err == nil {
			t.Errorf("accepted incompatible field %s", p)
		}
	}
	dst.Axis = "y"
	ops, err := w.rebindOps(0, dst, schema)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.model.Apply(ops...); err != nil {
		t.Fatal(err)
	}
	if got := w.model.Clip().Tracks[0]; !matchesChannel(got, dst) || got.Mode != "absolute" {
		t.Fatal(got)
	}
}

func TestStageFirstSaveKeepsExistingPlayer(t *testing.T) {
	w := Workspace{owner: "owner", entities: []Target{{ID: "other"}, {ID: "owner"}}, links: map[string]string{"": "owner", "lamp": "other"}}
	w.syncStage("first")
	if w.owner != "owner" || w.links["lamp"] != "other" {
		t.Fatal("lost binding on first save")
	}
	w.syncStage("second")
	if w.owner != "" || w.links != nil {
		t.Fatal("retained links from different Stage")
	}
	w = Workspace{owner: "absent", entities: []Target{{ID: "other"}}}
	w.syncStage("first")
	if w.owner != "" {
		t.Fatal("retained missing player")
	}
}
