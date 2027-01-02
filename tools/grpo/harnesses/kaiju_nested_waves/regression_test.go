package gameplay

import (
	"go/ast"
	"go/parser"
	"go/token"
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
	marker(t, "Encounter", "component wave-plan")
	fields(t, Encounter{}, map[string]string{"Waves": "waves"})
	fields(t, Wave{}, map[string]string{"Copies": "copies", "Groups": "groups"})
	fields(t, Group{}, map[string]string{"Anchor": "anchor", "Units": "units"})
	f, _ := reflect.TypeOf(Wave{}).FieldByName("Copies")
	if f.Tag.Get("default") != "1" {
		t.Error(f)
	}
	v := Encounter{Waves: []Wave{{2, []Group{{"a", 3}, {"b", 4}, {"a", -2}, {"", 4}}}, {0, []Group{{"a", 8}}}}}
	if v.Count("a") != 6 || v.Count("b") != 8 || v.Count("") != 0 {
		t.Fatal(v)
	}
	v.Waves[1].Copies = 3
	if v.Count("a") != 30 {
		t.Fatal("edit ignored")
	}
}
