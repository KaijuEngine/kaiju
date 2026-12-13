package project_file_system

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
)

func TestRegistryOmitsUnusedPhases(t *testing.T) {
	data := codegen.GeneratedType{
		Name: "Health", Pkg: "main", RegisterKey: "main.Health", MainPackage: true, AutoRegister: true,
		Lifecycle: codegen.ComponentLifecycle{Persistent: true},
	}
	explicit := codegen.GeneratedType{
		Name: "Camera", Pkg: "game", RegisterKey: "game.Camera", PkgPath: "example.com/game",
		RegistrationPkgPath: "example.com/registrations",
		Lifecycle:           codegen.ComponentLifecycle{Persistent: true, Start: true},
	}
	bindings := []codegen.GeneratedType{data, explicit}
	before, err := bindingRegistrySource(bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"RegisterComponent[Health]", "AlreadyRegistered: true", ".Camera).Start", `_ "example.com/registrations"`} {
		if !strings.Contains(string(before), want) {
			t.Errorf("registry missing %q:\n%s", want, before)
		}
	}
	for _, unwanted := range []string{"kaijuMatrix", "ComponentBatch", "RegisterEntityData", "Destroy:", "ID:"} {
		if strings.Contains(string(before), unwanted) {
			t.Errorf("registry contains %q:\n%s", unwanted, before)
		}
	}
	slices.Reverse(bindings)
	after, err := bindingRegistrySource(bindings)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("unstable registry: %s, %v", after, err)
	}
}
