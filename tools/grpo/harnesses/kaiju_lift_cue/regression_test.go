package gameplay

import (
	"go/ast"
	"go/parser"
	"go/token"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"reflect"
	"testing"
)

func marker(t *testing.T, name, id string) {
	t.Helper()
	f, e := parser.ParseFile(token.NewFileSet(), "task.go", nil, parser.ParseComments)
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range f.Decls {
		var doc *ast.CommentGroup
		switch x := d.(type) {
		case *ast.GenDecl:
			if len(x.Specs) == 1 {
				if z, ok := x.Specs[0].(*ast.TypeSpec); ok && z.Name.Name == name {
					doc = x.Doc
				}
			}
		case *ast.FuncDecl:
			if x.Name.Name == name && x.Recv != nil {
				doc = x.Doc
			}
		}
		if doc != nil {
			for _, c := range doc.List {
				if c.Text == "//kaiju:"+id {
					return
				}
			}
		}
	}
	t.Errorf("missing marker on %s", name)
}
func fields(t *testing.T, x any, want map[string]string) {
	t.Helper()
	typ := reflect.TypeOf(x)
	count := 0
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.IsExported() {
			count++
			if want[f.Name] == "" || f.Tag.Get("field") != want[f.Name] {
				t.Error(f.Name, f.Tag)
			}
		}
	}
	if count != len(want) {
		t.Error("exported fields", count)
	}
}
func TestRegression(t *testing.T) {
	marker(t, "Lift", "component lift-track")
	marker(t, "SetRunning", "cue set-running")
	fields(t, Lift{}, map[string]string{"Speed": "speed"})
	f, _ := reflect.TypeOf(Lift{}).FieldByName("Speed")
	if f.Tag.Get("animate") != "true" || f.Tag.Get("default") != "3" {
		t.Error(f)
	}
	c := engine.Context{Entity: engine.NewEntity(nil)}
	c.Entity.Transform.SetLocalPosition(matrix.Vec3{2, 5, 7})
	l := Lift{Speed: 2}
	l.Update(c, 1)
	l.SetRunning(c, true)
	l.Update(c, .5)
	l.Speed = 4
	l.Update(c, 2)
	l.SetRunning(c, false)
	l.Update(c, 2)
	if c.Entity.Transform.LocalPosition() != (matrix.Vec3{2, 14, 7}) {
		t.Fatal("motion")
	}
}
