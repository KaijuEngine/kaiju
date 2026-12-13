//go:build debug

package stages

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

type debugSchemaData struct {
	Speed matrix.Float `default:"3" clamp:"1,0,5"`
	Axis  matrix.Vec3  `default:"0,1,0"`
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
