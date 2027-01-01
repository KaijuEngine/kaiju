package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestEditorLanguageOverride(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "pt-BR.json")
	ed := &Editor{host: &engine.Host{}}
	ed.initializeActions()
	r := ed.actions.Registry()
	before, ok := r.Definition(ActionEditorSaveStage)
	if !ok {
		t.Fatal("missing save command")
	}
	load := func(want string) {
		t.Helper()
		m, err := loadEditorMessages(os.DirFS(".."), dir, "pt-PT")
		if err != nil {
			t.Fatal(err)
		}
		ed.host.Messages = m
		ed.translateActions()
		after, _ := r.Definition(ActionEditorSaveStage)
		if after.Label != want || !reflect.DeepEqual(before.DefaultBindings, after.DefaultBindings) {
			t.Fatal(after)
		}
		hits := r.Entries(editor_action.Context{CurrentWorkspace: "stage"}, want)
		if len(hits) == 0 || hits[0].ID != before.ID {
			t.Fatalf("search %q: %v", want, hits)
		}
		markup, err := document.TransformHTMLWithMessages(`{{define "entry"}}<button title="{{t "editor.saveStage.label"}}" onclick="clickSaveStage">{{t "editor.saveStage.label"}}</button>{{end}}{{template "entry"}}`, nil, m)
		if err != nil || strings.Count(markup, want) != 2 || !strings.Contains(markup, `onclick="clickSaveStage"`) {
			t.Fatal(markup, err)
		}
	}
	load("Salvar cena")
	write := func(body string) {
		if err := os.WriteFile(file, []byte(`{"version":1,"locale":"pt-BR","messages":{`+body+`}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`"editor.saveStage.label":"Gravar cena"`)
	load("Gravar cena")
	write(`"editor.saveStage.label":"Gravar cena","editor.save":"{wrong}"`)
	load("Salvar cena")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	load("Salvar cena")
}
