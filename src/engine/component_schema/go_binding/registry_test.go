package go_binding

import (
	"strings"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/encoding/pod"
)

type valueComponent struct {
	Enabled bool
}

func (valueComponent) Init(*engine.Entity, *engine.Host) {}

type pointerComponent struct {
	private int
	Target  engine.EntityId
	Speed   uint64 `default:"18446744073709551615"`
}

func (*pointerComponent) Init(*engine.Entity, *engine.Host) {}

type badTags struct {
	Value int `clamp:"invalid"`
}

func (badTags) Init(*engine.Entity, *engine.Host) {}

func TestCompiledSchemas(t *testing.T) {
	if !build.Debug {
		if _, err := CompiledSchemas(); err == nil {
			t.Fatal("release build exported an empty debug registry")
		}
		return
	}
	prev := engine.DebugEntityDataRegistry
	engine.DebugEntityDataRegistry = map[string]engine.EntityData{}
	t.Cleanup(func() { engine.DebugEntityDataRegistry = prev })
	if err := engine.RegisterEntityData(valueComponent{}); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(valueComponent{})
	if err := engine.RegisterEntityData((*pointerComponent)(nil)); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(pointerComponent{})
	got, err := CompiledSchemas()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "go_binding.pointerComponent" || got[1].ID != "go_binding.valueComponent" {
		t.Fatalf("unexpected compiled schemas: %#v", got)
	}
	if fields := got[0].Fields; len(fields) != 2 || fields[0].Kind != component_schema.Entity ||
		fields[1].Kind != component_schema.Uint || string(fields[1].Default) != "18446744073709551615" {
		t.Fatalf("unexpected reflected properties: %#v", fields)
	}
	if err := engine.RegisterEntityData(badTags{}); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(badTags{})
	if got, err := CompiledSchemas(); got != nil || err == nil || !strings.Contains(err.Error(), "badTags.Value") {
		t.Fatalf("expected diagnostic and no partial result, got %v, %v", got, err)
	}
}
