package project

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func TestStageArchiveRejectsUnresolvedBindings(t *testing.T) {
	type Spinner struct {
		Speed int
		Axis  matrix.Vec3
	}
	gen := codegen.GeneratedTypeFromValue("game.Spinner", Spinner{})
	p := Project{entityDataMap: map[string]*codegen.GeneratedType{gen.RegisterKey: &gen}}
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
			_, err = p.stageArchiveSerializer(nil, raw)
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
