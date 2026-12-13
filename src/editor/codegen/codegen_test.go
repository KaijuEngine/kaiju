/******************************************************************************/
/* codegen_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package codegen

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine/encoding/pod"
)

func TestWalk(t *testing.T) {
	srcRoot, err := os.OpenRoot("test_structure")
	if err != nil {
		t.Error(err)
	}
	gens, err := walkInternal(srcRoot, srcRoot, "test_structure", ".txt")
	if err != nil {
		t.Error(err)
	}
	if len(gens) != 2 {
		t.Error("Expected 2 generated types, got ", len(gens))
	}
	if gens[0].Name != "Nothing" {
		t.Error("Expected first type to be Nothing, got ", gens[0].Name)
	}
	if gens[1].Name != "SomeThing" {
		t.Error("Expected second type to be Something, got ", gens[1].Name)
	}
	if gens[0].Pkg != "sub_test_data" {
		t.Error("Expected first type to be in test_data, got ", gens[0].Pkg)
	}
	if gens[1].Pkg != "test_data" {
		t.Error("Expected second type to be in test_data, got ", gens[1].Pkg)
	}
	if gens[0].PkgPath != "test_structure/test_data/sub_test_data" {
		t.Error("Expected first type to be in test_data, got ", gens[0].Pkg)
	}
	if gens[1].PkgPath != "test_structure/test_data" {
		t.Error("Expected second type to be in test_data, got ", gens[1].Pkg)
	}
	rt := gens[0].New()
	rt.Value.Elem().FieldByName("Age").SetInt(10)
	thing := []any{rt.Value.Interface()}
	s := bytes.NewBuffer([]byte{})
	enc := pod.NewEncoder(s)
	if err := enc.Encode(thing); err != nil {
		t.Error(err)
	}
	dec := pod.NewDecoder(s)
	out := []any{}
	if err := dec.Decode(&out); err != nil {
		t.Error(err)
	}
	r := reflect.ValueOf(out[0])
	if r.Kind() == reflect.Pointer {
		r = r.Elem()
	}
	a := r.FieldByName("Age").Int()
	if a != 10 {
		t.Error("Expected 10, got ", a)
	}
}

func TestWalkBox3DPhysicsBindings(t *testing.T) {
	srcPath, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	readPath, err := filepath.Abs("../../engine_entity_data")
	if err != nil {
		t.Fatal(err)
	}
	srcRoot, err := os.OpenRoot(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	defer srcRoot.Close()
	readRoot, err := os.OpenRoot(readPath)
	if err != nil {
		t.Fatal(err)
	}
	defer readRoot.Close()
	gens, err := Walk(srcRoot, readRoot, "kaijuengine.com")
	if err != nil {
		t.Fatal(err)
	}
	var rigidBody GeneratedType
	joints := make(map[string]bool)
	for i := range gens {
		if strings.HasPrefix(gens[i].Name, "Box3D") && strings.HasSuffix(gens[i].Name, "Joint") && gens[i].RegisterKey != "" {
			joints[gens[i].Name] = true
		}
		if gens[i].Name == "Box3DBodyEntityData" {
			rigidBody = gens[i]
		}
	}
	if len(joints) != 13 {
		t.Fatalf("expected all 13 Box3D joint bindings in the editor, got %v", joints)
	}
	if !rigidBody.IsValid() {
		t.Fatal("expected generated Box3DBodyEntityData")
	}
	for i := range rigidBody.Fields {
		if rigidBody.Fields[i].Name != "Shape" {
			continue
		}
		// These values are serialized in stages and templates.
		shapes := []string{"ShapeBox", "ShapeSphere", "ShapeCapsule", "ShapeCylinder", "ShapeCone", "ShapeMesh"}
		values := rigidBody.FieldGens[i].EnumValues
		if len(values) != len(shapes) {
			t.Fatalf("unexpected collider choices: %v", values)
		}
		for value, name := range shapes {
			if got := values[name]; got != int64(value) {
				t.Errorf("expected %s enum value %d, got %v", name, value, got)
			}
		}
		return
	}
	t.Fatal("expected Box3DBodyEntityData.Shape field")
}
