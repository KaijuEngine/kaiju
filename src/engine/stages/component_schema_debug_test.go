//go:build debug

package stages

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

type debugSchemaData struct {
	Speed matrix.Float `default:"3" clamp:"1,0,5"`
	Axis  matrix.Vec3  `default:"0,1,0"`
}

type migratingDebugData struct {
	Speed int `field:"speed" formerly:"OldSpeed, Velocity"`
}

func (d migratingDebugData) Init(e *engine.Entity, host *engine.Host) {
	e.AddNamedData("migrated", d)
}

func TestDebugStageMigratesBindings(t *testing.T) {
	data := migratingDebugData{}
	key := pod.QualifiedNameForLayout(data)
	if err := engine.RegisterEntityData(data); err != nil {
		t.Fatal(err)
	}
	go_binding.RegisterMetadata(key, `{"version":2,"migrations":[{"from":1,"rename":{"rpm":"speed"},"convert":{"speed":"int"}}]}`)
	t.Cleanup(func() {
		delete(engine.DebugEntityDataRegistry, key)
		pod.Unregister(data)
	})
	stage := Stage{Entities: []EntityDescription{
		{DataBinding: []EntityDataBinding{
			{RegistraionKey: key, Fields: map[string]any{"rpm": "12"}},
			{RegistraionKey: key, Version: 2, Fields: map[string]any{"Velocity": 3}},
			{RegistraionKey: key, Version: 3, Fields: map[string]any{"speed": 1}},
			{RegistraionKey: key, Fields: map[string]any{"rpm": "fast"}},
		}},
	}}
	result := stage.Load(engine.NewHost("migration-test", nil, nil))
	if got := result.Entities[0].NamedData("migrated"); len(got) != 2 || got[0] != (migratingDebugData{12}) || got[1] != (migratingDebugData{3}) {
		t.Fatalf("unexpected migrated data: %v", got)
	}
}

func (d debugSchemaData) Init(e *engine.Entity, host *engine.Host) {
	e.AddNamedData("schema-test", d)
}

func TestDebugStageUsesComponentDefaultsForMissingFields(t *testing.T) {
	data := debugSchemaData{}
	key := pod.QualifiedNameForLayout(data)
	if err := engine.RegisterEntityData(data); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		delete(engine.DebugEntityDataRegistry, key)
		pod.Unregister(data)
	})
	stage := Stage{Entities: []EntityDescription{
		{DataBinding: []EntityDataBinding{{RegistraionKey: key, Fields: map[string]any{"Speed": float64(0)}}}},
		{DataBinding: []EntityDataBinding{{RegistraionKey: key}}},
	}}
	result := stage.Load(engine.NewHost("test", nil, nil))
	for i, speed := range []matrix.Float{0, 3} {
		got := result.Entities[i].NamedData("schema-test")
		want := debugSchemaData{Speed: speed, Axis: matrix.Vec3Up()}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("entity %d: got %v, want %v", i, got, want)
		}
	}
}
