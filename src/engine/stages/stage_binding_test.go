package stages

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func TestMissingBindingPreservesLargeNumbers(t *testing.T) {
	const data = `{"RegistraionKey":"game.Missing","Fields":{"Items":[1,{"Id":18446744073709551615,"Value":0.1234567890123456789}]}}`
	var binding EntityDataBinding
	if err := json.Unmarshal([]byte(data), &binding); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(binding)
	if err != nil || string(encoded) != data {
		t.Fatalf("re-encoded binding = %s, error = %v", encoded, err)
	}
}

type debugSpinner struct {
	Speed uint8
	Axis  matrix.Vec3
}

func (s *debugSpinner) Init(e *engine.Entity, _ *engine.Host) {
	e.AddNamedData("spinner", s)
}

func TestDebugStageSkipsOnlyUnusableBindings(t *testing.T) {
	if !build.Debug {
		t.Skip("requires the debug stage loader")
	}
	const key = "test.Spinner"
	engine.DebugEntityDataRegistry[key] = &debugSpinner{}
	t.Cleanup(func() { delete(engine.DebugEntityDataRegistry, key) })
	stage := Stage{Entities: []EntityDescription{{DataBinding: []EntityDataBinding{
		{RegistraionKey: "missing"},
		{RegistraionKey: key, Fields: map[string]any{"Speed": 256.0}},
		{RegistraionKey: key, Fields: map[string]any{"Axis": []any{1.0, nil, 0.0}}},
		{RegistraionKey: key, Fields: map[string]any{"Speed": 3.0, "Axis": []any{0.0, 1.0, 0.0}}},
	}}}}
	got := stage.Load(engine.NewHost("test", nil, nil)).Entities[0].NamedData("spinner")
	if len(got) != 1 || *got[0].(*debugSpinner) != (debugSpinner{Speed: 3, Axis: matrix.Vec3Up()}) {
		t.Fatalf("expected only the valid spinner to initialize, got %v", got)
	}
}
