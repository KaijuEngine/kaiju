package main

import (
	"go/ast"
	"go/parser"
	"reflect"
	"testing"
)

func TestLiteralArgs(t *testing.T) {
	for code, want := range map[string][]string{
		`m.FormatLabel("editor.report", "{reason}", localization.Args{"reason":err})`: {"reason"},
		`m.Format("editor.report", localization.Args{})`:                              {},
		`m.Format("editor.report", localization.Args{key:value})`:                     nil,
		`m.Format("editor.report", args)`:                                             nil,
		`m.Plural("editor.rows", n, localization.Args{"name":user})`:                  {"name"},
	} {
		expr, err := parser.ParseExpr(code)
		if err != nil {
			t.Fatal(err)
		}
		call := expr.(*ast.CallExpr)
		if got := literalArgs(call, call.Fun.(*ast.SelectorExpr).Sel.Name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %#v", code, got)
		}
	}
}
func TestEditorCatalogs(t *testing.T) {
	t.Chdir("../..")
	if err := run("check"); err != nil {
		t.Fatal(err)
	}
	first, err := extract()
	if err != nil {
		t.Fatal(err)
	}
	// References from records are as important as direct calls. Otherwise
	// pruning unused messages silently breaks lessons and inspector hints.
	records := map[string]bool{"editor.material.help.roughness": true, "editor.motion.dragSpreadToStaggerTheStartsRewind": true}
	for _, ref := range first {
		delete(records, ref.Key)
	}
	if len(records) != 0 {
		t.Fatalf("missing table references: %v", records)
	}
	second, err := extract()
	if err != nil || len(first) == 0 || !reflect.DeepEqual(first, second) {
		t.Fatal("unstable extraction", err)
	}
}
func TestUntranslatedTemplateText(t *testing.T) {
	for _, text := range []string{`<button>Forgotten</button>`, `<input placeholder="Missing"/>`, `<span data-help="Not translated"></span>`} {
		if err := checkTemplate(content+"editor/ui/global/menu_bar.go.html", text); err == nil {
			t.Fatal(text)
		}
	}
}

func TestWorkspaceTooltipAudit(t *testing.T) {
	path := content + "editor/ui/workspace/example.go.html"
	for _, attr := range []string{"title", "aria-label", "data-help"} {
		if err := checkTemplate(path, `<div `+attr+`="Read only"></div>`); err == nil {
			t.Fatal(attr)
		}
	}
	if err := checkTemplate(path, `<input title="{{t "editor.name" "Name"}}" placeholder="8px" />`); err != nil {
		t.Fatal(err)
	}
}
