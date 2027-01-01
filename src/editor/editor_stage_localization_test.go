package editor

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestStageActionLanguageChange(t *testing.T) {
	ed := &Editor{host: &engine.Host{}}
	ed.initializeActions()
	r := ed.actions.Registry()
	before, ok := r.Definition(ActionStageSpawnCube)
	if !ok {
		t.Fatal("missing cube action")
	}
	m, err := loadEditorMessages(os.DirFS(".."), "", "fr-CA")
	if err != nil {
		t.Fatal(err)
	}
	ed.host.Messages = m
	ed.translateActions()
	localized, _ := r.Definition(before.ID)
	if localized.Label != "Créer un cube" || localized.Description == before.Description ||
		!reflect.DeepEqual(localized.DefaultParams, before.DefaultParams) ||
		!reflect.DeepEqual(localized.DefaultBindings, before.DefaultBindings) {
		t.Fatalf("localized primitive action: %+v", localized)
	}
	if err := m.SetLocale("en"); err != nil {
		t.Fatal(err)
	}
	ed.translateActions()
	restored, _ := r.Definition(before.ID)
	if restored.Label != before.Label || restored.Description != before.Description {
		t.Fatalf("English presentation was not restored: %+v", restored)
	}
}

func TestLocalizedBuildDialog(t *testing.T) {
	m, err := loadEditorMessages(os.DirFS(".."), "", "fr")
	if err != nil {
		t.Fatal(err)
	}
	template, err := os.ReadFile("editor_embedded_content/editor_content/editor/ui/overlay/build.go.html")
	if err != nil {
		t.Fatal(err)
	}
	targets := []struct{ ID, Label, Unavailable string }{{ID: "ios-simulator", Label: m.Text("editor.dialog.simulator")}}
	markup, err := document.TransformHTMLWithMessages(string(template), targets, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`id="build"`, `data-label="Compiler"`, `onclick="submitBuild"`, `value="ios-simulator"`, "Simulateur iOS"} {
		if !strings.Contains(markup, want) {
			t.Errorf("localized dialog missing %q", want)
		}
	}
}
