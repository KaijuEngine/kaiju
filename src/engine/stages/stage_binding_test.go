package stages

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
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

func TestPointerReceiverStageBinding(t *testing.T) {
	value := debugSpinner{Speed: 7, Axis: matrix.Vec3Up()}
	key := pod.QualifiedNameForLayout(value)
	if err := engine.RegisterEntityData(&debugSpinner{}); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(value)
	defer delete(engine.DebugEntityDataRegistry, key)
	desc := EntityDescription{}
	if build.Debug {
		desc.DataBinding = []EntityDataBinding{{RegistraionKey: key, Fields: map[string]any{
			"Speed": value.Speed, "Axis": value.Axis,
		}}}
	} else {
		desc.RawDataBinding = []any{value}
	}
	stage := Stage{Entities: []EntityDescription{desc, desc}}
	if !build.Debug {
		var buf bytes.Buffer
		if err := pod.NewEncoder(&buf).Encode(stage); err != nil {
			t.Fatal(err)
		}
		var err error
		if stage, err = ArchiveDeserializer(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	var previous *debugSpinner
	for _, entity := range stage.Load(engine.NewHost("test", nil, nil)).Entities {
		got := entity.NamedData("spinner")
		if len(got) != 1 || *got[0].(*debugSpinner) != value || got[0] == previous {
			t.Fatalf("expected a fresh, initialized spinner on each entity, got %v", got)
		}
		previous = got[0].(*debugSpinner)
	}
}

func TestArchivedBindingsInDebugStage(t *testing.T) {
	if !build.Debug {
		t.Skip("requires debug build reading a packed Stage")
	}
	value := debugSpinner{Speed: 31, Axis: matrix.Vec3Up()}
	key := pod.QualifiedNameForLayout(value)
	if err := engine.RegisterEntityData(&debugSpinner{}); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(value)
	defer delete(engine.DebugEntityDataRegistry, key)
	src := Stage{Entities: []EntityDescription{{RawDataBinding: []any{value}}}}
	var buf bytes.Buffer
	if err := pod.NewEncoder(&buf).Encode(src); err != nil {
		t.Fatal(err)
	}
	stage, err := ArchiveDeserializer(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got := stage.Load(engine.NewHost("test", nil, nil)).Entities[0].NamedData("spinner")
	if len(got) != 1 || *got[0].(*debugSpinner) != value {
		t.Fatalf("packed component did not initialize in debug: %v", got)
	}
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
