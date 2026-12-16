package project_file_system

import (
	"reflect"
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestStarterInputActions(t *testing.T) {
	fs, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.createCodeProject("../../.."); err != nil {
		t.Fatal(err)
	}
	config, revision, err := ReadInputActions(&fs)
	if err != nil {
		t.Fatal(err)
	}
	if revision == "missing" || len(config) != 0 {
		t.Fatalf("expected an empty input file for embedding, got %v (revision %q)", config, revision)
	}
	m, err := hid.NewActionMap(config)
	if err != nil {
		t.Fatal(err)
	}
	k, p := hid.NewKeyboard(), hid.NewGamepad()
	m.Update(&k, &p, 1.0/60)
	if names := m.Names(); len(names) != 0 {
		t.Fatalf("unexpected starter actions: %v", names)
	}
}

func TestStarterInputActionsPreserveProjectBindings(t *testing.T) {
	fs, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.MkdirAll(ProjectCodeGameHostFolder, 0755); err != nil {
		t.Fatal(err)
	}
	const existing = `[{"name":"custom","bindings":[{"key":"Q"}]}]`
	if err := fs.WriteFile(InputActionsPath, []byte(existing), 0644); err != nil {
		t.Fatal(err)
	}
	if err := fs.createCodeProject("../../.."); err != nil {
		t.Fatal(err)
	}
	if data, err := fs.ReadFile(InputActionsPath); err != nil || string(data) != existing {
		t.Fatalf("project bindings changed: %q %v", data, err)
	}
}

func TestInputActionRevisions(t *testing.T) {
	fs, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	empty, initial, err := ReadInputActions(&fs)
	if err != nil || len(empty) != 0 || initial == "" || fs.Exists(InputActionsPath) {
		t.Fatalf("initial map: %v %q %v", empty, initial, err)
	}
	cfg := hid.ActionConfig{
		{Name: "jump", Bindings: []hid.Binding{{Key: "Space"}, {Button: "bottom"}}},
		{Name: "move", Bindings: []hid.Binding{{Axis: "left_x", Deadzone: .18, Scale: -1, Device: 1}}},
	}
	saved, err := SaveInputActions(&fs, cfg, initial)
	if err != nil {
		t.Fatal(err)
	}
	for _, stale := range []string{initial, ""} {
		if _, err := SaveInputActions(&fs, nil, stale); err == nil {
			t.Errorf("accepted stale revision %q", stale)
		}
	}
	if _, err := SaveInputActions(&fs, hid.ActionConfig{{Name: "invalid"}}, saved); err == nil {
		t.Error("accepted action without bindings")
	}
	actual, rev, err := ReadInputActions(&fs)
	if err != nil || saved != rev || !reflect.DeepEqual(actual, cfg) {
		t.Fatalf("saved map: %v %q %v", actual, rev, err)
	}
	cleared, err := SaveInputActions(&fs, nil, saved)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := fs.ReadFile(InputActionsPath); err != nil || string(data) != "[]\n" {
		t.Fatalf("cleared file: %q %v", data, err)
	}
	if err := fs.WriteFile(InputActionsPath, []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadInputActions(&fs); err == nil {
		t.Error("read invalid map as empty")
	}
	if _, err := SaveInputActions(&fs, cfg, cleared); err == nil {
		t.Error("overwrote malformed external edit")
	}
}
