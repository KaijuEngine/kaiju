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
	marker(t, "Spring", "component return-home")
	fields(t, Spring{}, map[string]string{"Rate": "rate"})
	f, _ := reflect.TypeOf(Spring{}).FieldByName("Rate")
	if f.Tag.Get("default") != "4" {
		t.Error(f)
	}
	c := engine.Context{Entity: engine.NewEntity(nil)}
	tr := &c.Entity.Transform
	tr.SetLocalPosition(matrix.Vec3{4, 6})
	s := Spring{Rate: 2}
	s.Start(c)
	tr.SetLocalPosition(matrix.Vec3{8, 2})
	s.Update(c, .25)
	if tr.LocalPosition() != (matrix.Vec3{6, 4}) {
		t.Error(tr.LocalPosition())
	}
	s.Rate = 10
	s.Update(c, 1)
	if tr.LocalPosition() != (matrix.Vec3{4, 6}) {
		t.Error(tr.LocalPosition())
	}
	tr.SetLocalPosition(matrix.Vec3{9})
	s.Start(c)
	tr.SetLocalPosition(matrix.Vec3{})
	s.Update(c, 1)
	if tr.LocalPosition()[0] != 9 {
		t.Error("restart")
	}
}
