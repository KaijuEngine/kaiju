package project

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

type migrationArchiveData struct {
	Speed int `field:"speed"`
}

func TestStageArchiveMigratesBindings(t *testing.T) {
	gen := codegen.GeneratedTypeFromValue("motion", migrationArchiveData{})
	gen.Metadata = `{"version":2,"migrations":[{"from":1,"rename":{"rpm":"speed"},"convert":{"speed":"int"}}]}`
	bindings := stageBindings{gen.RegisterKey: &gen}
	defer pod.Unregister(migrationArchiveData{})
	for _, tc := range []struct {
		version   int
		value     string
		wantError bool
	}{{0, "42", false}, {1, "invalid", true}, {3, "42", true}} {
		b := stages.EntityDataBinding{RegistraionKey: gen.RegisterKey, Version: tc.version, Fields: map[string]any{"rpm": tc.value}}
		s := stages.Stage{Entities: []stages.EntityDescription{{DataBinding: []stages.EntityDataBinding{b}}}}
		raw, err := json.Marshal(s.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		packed, err := bindings.stageArchiveSerializer(nil, raw)
		if tc.wantError {
			if err == nil || !bytes.Equal(raw, packed) {
				t.Fatalf("expected original data on failed migration, got %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var decoded stages.Stage
		if err := pod.NewDecoder(bytes.NewReader(packed)).Decode(&decoded); err != nil {
			t.Fatal(err)
		}
		if got := decoded.Entities[0].RawDataBinding; len(got) != 1 || got[0] != (migrationArchiveData{Speed: 42}) {
			t.Fatalf("decoded bindings: %v", got)
		}
	}
}

func TestStageArchiveRejectsUnresolvedBindings(t *testing.T) {
	type Spinner struct {
		Speed int
		Axis  matrix.Vec3
	}
	gen := codegen.GeneratedTypeFromValue("game.Spinner", Spinner{})
	bindings := stageBindings{gen.RegisterKey: &gen}
	for _, tc := range []struct {
		name, key, field string
		value            any
	}{
		{"missing component", "game.OldSpinner", "", nil},
		{"missing field", gen.RegisterKey, "OldSpeed", 7},
		{"changed type", gen.RegisterKey, "Speed", "fast"},
		{"fractional integer", gen.RegisterKey, "Speed", 1.5},
		{"changed vector", gen.RegisterKey, "Axis", []int{1, 2, 3, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := stages.EntityDataBinding{RegistraionKey: tc.key}
			if tc.field != "" {
				binding.Fields = map[string]any{tc.field: tc.value}
			}
			stage := stages.Stage{Id: "demo-stage", Entities: []stages.EntityDescription{{
				Children: []stages.EntityDescription{{
					Id: "child-id", Name: "Turntable", DataBinding: []stages.EntityDataBinding{binding},
				}},
			}}}
			raw, err := json.Marshal(stage.ToMinimized())
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(raw)
			_, err = bindings.stageArchiveSerializer(nil, raw)
			if err == nil || !bytes.Equal(original, raw) {
				t.Fatalf("expected an error with original data preserved, got %v", err)
			}
			for _, detail := range []string{stage.Id, "child-id", "Turntable", tc.key, tc.field} {
				if !strings.Contains(err.Error(), detail) {
					t.Errorf("missing %q in %v", detail, err)
				}
			}
		})
	}
}

func TestFailedSourceRefreshPreservesBindings(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var p Project
	p.fileSystem.Root = root
	gen := codegen.GeneratedTypeFromValue("game.Spinner", struct{ Speed int }{})
	p.entityData = []codegen.GeneratedType{gen}
	p.entityDataMap = map[string]*codegen.GeneratedType{gen.RegisterKey: &gen}
	p.ReadSourceCode() // Missing engine source directory.
	if _, ok := p.EntityDataBinding(gen.RegisterKey); !ok || len(p.EntityData()) != 1 {
		t.Fatal("failed scan replaced the previous binding registry")
	}
}
