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
	marker(t, "Patrol", "component patrol-route")
	fields(t, Patrol{}, map[string]string{"Stops": "stops"})
	fields(t, Stop{}, map[string]string{"Target": "target", "Wait": "wait"})
	f, _ := reflect.TypeOf(Stop{}).FieldByName("Wait")
	if f.Tag.Get("default") != "2" {
		t.Error(f)
	}
	p := Patrol{Stops: []Stop{{Target: engine.EntityId("b"), Wait: matrix.Float(3.5)}, {Target: "c", Wait: -1}, {Wait: 9}, {Target: "d"}}}
	if p.Total() != 3.5 {
		t.Fatal(p.Total())
	}
}
