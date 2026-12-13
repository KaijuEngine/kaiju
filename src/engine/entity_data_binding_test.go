package engine

import (
	"errors"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/encoding/pod"
)

type registeredData struct{}

func (registeredData) Init(*Entity, *Host) {}

func TestDuplicateEntityRegistration(t *testing.T) {
	old := registrationErrors
	t.Cleanup(func() { registrationErrors = old })
	v := registeredData{}
	if err := RegisterEntityData(v); err != nil {
		t.Fatal(err)
	}
	defer pod.Unregister(v)
	key := pod.QualifiedNameForLayout(v)
	defer delete(DebugEntityDataRegistry, key)
	if err := RegisterEntityData(&v); err == nil || !errors.Is(EntityDataRegistrationErrors(), err) {
		t.Fatalf("duplicate registration was not reported: %v", err)
	}
	if build.Debug && DebugEntityDataRegistry[key] != v {
		t.Fatal("duplicate registration overwrote the original component")
	}
}
