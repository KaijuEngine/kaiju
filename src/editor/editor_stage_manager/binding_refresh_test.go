package editor_stage_manager

import (
	"reflect"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
)

func TestRefreshBindingsPreservesLiveStage(t *testing.T) {
	type Original struct {
		Speed int
		Goal  engine.EntityId
		Old   bool
	}
	type Expanded struct {
		Gravity int `default:"9"`
		Goal    engine.EntityId
		Rate    int `field:"Speed" default:"41"`
	}
	const key = "movement"
	old := codegen.GeneratedTypeFromValue(key, Original{})
	next := codegen.GeneratedTypeFromValue(key, Expanded{})
	defer pod.UnregisterGenerated(old.Pkg, old.Name)
	defer pod.UnregisterGenerated(next.Pkg, next.Name)
	m, p := undiscoveredStage(t)
	p.PublishInspector([]codegen.GeneratedType{old})
	desc := stages.EntityDescription{Id: "a", DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: key, Fields: map[string]any{"Speed": 1, "Goal": "b", "Old": true, "foreign": 3}},
		{RegistraionKey: key, Fields: map[string]any{"Speed": 2}},
	}}
	e, err := m.importEntityByDescription(m.host, p, nil, &desc)
	if err != nil {
		t.Fatal(err)
	}
	m.MarkContentSaved()
	first, second := e.DataBindings()[0], e.DataBindings()[1]
	if changes := m.RefreshBindings([]codegen.GeneratedType{next}); len(changes) != 2 ||
		changes[0].Entry != first || changes[1].Entry != second || changes[0].Resolved {
		t.Fatalf("incorrect refresh: %+v", changes)
	}
	if m.HasUnsavedContent() || e.DataBindings()[0] != first || first.FieldValueByName("Speed") != 1 ||
		first.FieldValueByName("Gravity") != 9 || first.FieldValueByName("Goal") != engine.EntityId("b") ||
		second.FieldValueByName("Speed") != 2 {
		t.Fatal("clean Stage dirtied or lost instance data")
	}
	want := map[string]any{"Goal": engine.EntityId("b"), "Gravity": 9, "Speed": 1, "Old": true, "foreign": 3}
	if got := m.Snapshot().Entities[0].DataBinding[0].Fields; !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot = %#v", got)
	}
	bound := first.BoundData
	if len(m.RefreshBindings([]codegen.GeneratedType{next})) != 0 || first.BoundData != bound {
		t.Fatal("unchanged discovery rebuilt the inspector")
	}
	first.SetFieldByName("Speed", 0)
	first.SetFieldByName("Gravity", 17)
	m.RefreshBindings([]codegen.GeneratedType{old})
	m.RefreshBindings([]codegen.GeneratedType{next})
	if !m.HasUnsavedContent() || first.FieldValueByName("Speed") != 0 || first.FieldValueByName("Gravity") != 17 {
		t.Fatal("refresh discarded edits or marked unsaved work clean")
	}
}

func TestRefreshBindingsMissingAndIncompatibleSchemas(t *testing.T) {
	type Good struct{ Count int }
	type Bad struct{ Count bool }
	good := codegen.GeneratedTypeFromValue("test", Good{})
	bad := codegen.GeneratedTypeFromValue("test", Bad{})
	defer pod.UnregisterGenerated(good.Pkg, good.Name)
	defer pod.UnregisterGenerated(bad.Pkg, bad.Name)
	m, p := undiscoveredStage(t)
	desc := stages.EntityDescription{Id: "a", DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: "test", Fields: map[string]any{"Count": 8}},
	}}
	e, err := m.importEntityByDescription(m.host, p, nil, &desc)
	if err != nil {
		t.Fatal(err)
	}
	b := e.DataBindings()[0]
	load := m.BeginBindingLoad()
	if err := load.Prepare(nil); err != nil {
		t.Fatal(err)
	}
	if len(m.RefreshBindings([]codegen.GeneratedType{good})) > 0 || b.BoundData != nil || !load.Step(nil) {
		t.Fatal("refresh interfered with in-flight stage publication")
	}
	if changes := m.RefreshBindings([]codegen.GeneratedType{good}); len(changes) != 1 || !changes[0].Resolved {
		t.Fatal("missing component did not recover")
	}
	prev := b.BoundData
	for _, catalog := range [][]codegen.GeneratedType{nil, {bad}} {
		if len(m.RefreshBindings(catalog)) != 0 || b.BoundData != prev || b.FieldValueByName("Count") != 8 {
			t.Fatal("missing or incompatible schema discarded live data")
		}
	}
}
