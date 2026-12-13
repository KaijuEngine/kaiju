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

// Use a real module and a small equivalent engine API for isolated loader tests.
// Loading packages must never run init, even for explicit registrations.
func testModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GOWORK", "off")
	files["go.mod"] = "module kaijuengine.com\ngo 1.26.0\n"
	files["engine/api.go"] = `package engine
type Entity struct{}
type Host struct{}
type EntityData interface { Init(*Entity, *Host) }
func RegisterEntityData(value EntityData) error { return nil }
`
	for rel, content := range files {
		name := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestWalkSkipsInvalidLayoutAndContinues(t *testing.T) {
	dir := testModule(t, map[string]string{
		"Broken/spinner.go": `package Broken
import "kaijuengine.com/engine"
type Spinner struct { Speed int; Speed string }
func (Spinner) Init(*engine.Entity, *engine.Host) {}`,
		"Good/spinner.go": `package Good
import "kaijuengine.com/engine"
type Spinner struct { Speed int }
func (Spinner) Init(*engine.Entity, *engine.Host) {}`,
	})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	got, err := Walk(root, root, "game")
	if err == nil || !strings.Contains(err.Error(), "Speed redeclared") || len(got) != 1 || got[0].RegisterKey != "Good.Spinner" {
		t.Fatalf("discovered %v, error = %v", got, err)
	}
}

func TestDiscover(t *testing.T) {
	dir := testModule(t, map[string]string{
		"game/sub/types.go": `package renamed
type Nothing struct {
	Age int
	Name string
	Kids map[string]int
	private chan int
}
type SkipMe struct { Nothing }
type Alias = Nothing
type Mode uint64
const (
	First Mode = 1 << (iota + 62)
	Last
)
`,
		"game/sub/methods.go": `package renamed
import e "kaijuengine.com/engine"
func (*Nothing) Init(*e.Entity, *e.Host) {}
func init() {
	panic("do not run")
	e.RegisterEntityData(
		new(Alias),
	)
}
`,
		"game/spinner.go": `//go:build testbinding

package game
import (
	gameAPI "kaijuengine.com/engine"
	other "kaijuengine.com/game/sub"
)
const n = 2
type (
	Spinner struct {
		X, Y, Z int
		Values [n + 1]other.Mode
		Mode other.Mode
		Child other.Nothing
	}
	Ignored struct{}
)
// engine.RegisterEntityData(Spinner{})
func (Spinner) Init(*gameAPI.Entity, *gameAPI.Host) {}
func (Ignored) Init(*gameAPI.Host, *gameAPI.Entity) {}
`,
		"game/bad.go":      "//go:build !testbinding\n\npackage game\nthis must be ignored",
		"game/bad_test.go": "package game\nthis must be ignored",
	})
	gens, err := Discover(dir, []string{"./game/..."}, []string{"testbinding"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(gens) != 2 {
		t.Fatalf("expected two components, got %v", gens)
	}
	spinner, child := gens[0], gens[1]
	if child.RegisterKey != "sub.Nothing" || child.PkgPath != "kaijuengine.com/game/sub" || child.AutoRegister || !child.PointerReceiver {
		t.Fatalf("explicit registration: %+v", child)
	}
	if spinner.RegisterKey != "game.Spinner" || !spinner.AutoRegister || spinner.PointerReceiver {
		t.Fatalf("auto registration: %+v", spinner)
	}
	if len(spinner.Fields) != 6 || spinner.Fields[2].Name != "Z" || spinner.Fields[3].Type.Len() != 3 {
		t.Fatalf("incorrect layout: %+v", spinner.Fields)
	}
	if got := spinner.FieldGens[4].EnumValues["Last"]; got != uint64(1)<<63 {
		t.Fatalf("lost precision for uint64 enum: %v", got)
	}
	defer pod.UnregisterGenerated(child.Pkg, child.Name)
	rt := child.New()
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

func TestDiscoverIgnoresStaleRegistryAndOtherCommands(t *testing.T) {
	dir := testModule(t, map[string]string{
		"src/main.go": `package main
import (
	"kaijuengine.com/engine"
	"kaijuengine.com/src/components"
)
func init() { engine.RegisterEntityData(components.Move{}) }
func main() {}
type Local struct { Speed int }
func (Local) Init(*engine.Entity, *engine.Host) {}`,
		"src/entity_data_binding_init.go": `// Code generated by Kaiju Engine Editor; DO NOT EDIT.
package main
import _ "kaijuengine.com/src/removed"
func init() { _ = Removed{} }`,
		"src/cmd/tool/main.go": `package main
import "kaijuengine.com/engine"
type Tool struct{}
func (Tool) Init(*engine.Entity, *engine.Host) {}
func main() {}`,
		"src/components/move.go": `package components
import "kaijuengine.com/engine"
type Move struct { Speed int }
func (Move) Init(*engine.Entity, *engine.Host) {}`,
	})
	gens, err := Discover(dir, []string{"./src/..."}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(gens) != 2 || gens[0].RegisterKey != "components.Move" || gens[0].RegistrationPkgPath != "main" ||
		gens[0].AutoRegister || gens[1].RegisterKey != "main.Local" || !gens[1].AutoRegister {
		t.Fatalf("unexpected game components: %+v", gens)
	}
	if gens[0].Type == gens[1].Type {
		t.Fatal("distinct components with identical fields share a POD layout")
	}
}

func TestDiscoverDiagnosesDuplicateWireIDs(t *testing.T) {
	const component = `package controls
import "kaijuengine.com/engine"
type Move struct{}
func (Move) Init(*engine.Entity, *engine.Host) {}`
	dir := testModule(t, map[string]string{
		"first/controls/move.go":  component,
		"second/controls/move.go": component,
	})
	gens, err := Discover(dir, []string{"./..."}, nil, nil)
	if len(gens) != 0 {
		t.Fatalf("ambiguous ID returned in partial result: %v", gens)
	}
	if err == nil || !strings.Contains(err.Error(), "duplicate component ID") || !strings.Contains(err.Error(), "controls.Move") {
		t.Fatalf("expected duplicate ID diagnostic, got %v", err)
	}
}

func TestEmptyComponentsHaveDistinctPODIdentity(t *testing.T) {
	dir := testModule(t, map[string]string{"tags/tags.go": `package tags
import "kaijuengine.com/engine"
type EmptyA struct{}
type EmptyB struct{ private int }
func (EmptyA) Init(*engine.Entity, *engine.Host) {}
func (EmptyB) Init(*engine.Entity, *engine.Host) {}`})
	gens, err := Discover(dir, []string{"./tags"}, nil, nil)
	if err != nil || len(gens) != 2 {
		t.Fatalf("discovered %v: %v", gens, err)
	}
	values := make([]any, len(gens))
	for i, g := range gens {
		schema, err := g.ComponentSchema()
		if err != nil || len(schema.Fields) != 0 {
			t.Fatalf("unexpected schema: %v, %v", schema, err)
		}
		values[i] = g.New().Value.Interface()
		defer pod.UnregisterGenerated(g.Pkg, g.Name)
	}
	var buf bytes.Buffer
	if err := pod.NewEncoder(&buf).Encode(values); err != nil {
		t.Fatal(err)
	}
	var decoded []any
	if err := pod.NewDecoder(&buf).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	for i, g := range gens {
		if got := reflect.Indirect(reflect.ValueOf(decoded[i])).Type(); got != g.Type || got == gens[1-i].Type {
			t.Fatalf("component %s decoded as %v", g.RegisterKey, got)
		}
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
		if len(rigidBody.FieldGens[i].EnumValues) == 0 {
			t.Fatal("expected Shape field to have enum metadata")
		}
		if got := rigidBody.FieldGens[i].EnumValues["ShapeTerrain"]; got != int64(6) {
			t.Fatalf("expected ShapeTerrain enum value 6, got %v", got)
		}
		return
	}
	t.Fatal("expected Box3DBodyEntityData.Shape field")
}
