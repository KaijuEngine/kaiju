package project

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/localization"
)

func TestStageDiagnosticsForDisplay(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = messages.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	player := hingeFixture("animator")
	player.Children[0].DataBinding[0].Fields["Target"] = "gone {slot} 100%"
	scene := stages.Stage{Entities: []stages.EntityDescription{
		player,
		{Id: "holder", DataBinding: []stages.EntityDataBinding{{RegistraionKey: referenceKey, Fields: map[string]any{"Role": "Door", "Target": "gone {target}"}}}},
		{Id: "link", DataBinding: []stages.EntityDataBinding{{RegistraionKey: referenceKey, Fields: map[string]any{"Role": "Player", "Target": "animator"}}}},
	}}
	snapshot := scene.ToMinimized()
	raw := StageAnimationIssues(snapshot, nil, nil)
	localized := StageAnimationIssuesForDisplay(snapshot, nil, nil, messages)
	if len(raw) != 1 || len(localized) != 1 || raw[0].Component != localized[0].Component || raw[0].ID != localized[0].ID ||
		!strings.Contains(raw[0].Message, "missing or ambiguous") || !strings.Contains(localized[0].Message, "ausente o ambiguo") || !strings.Contains(localized[0].Message, "gone {slot} 100%") {
		t.Fatalf("animation issues: raw %+v, displayed %+v", raw, localized)
	}
	refs := CheckStageReferences(snapshot)
	view := CheckStageReferencesForDisplay(snapshot, messages)
	if !reflect.DeepEqual(refs.Roles, view.Roles) || len(view.Roles["Player"]) != 1 || len(refs.Issues) != 1 || len(view.Issues) != 1 || view.Valid || view.Issues[0].Role != "Door" || view.Issues[0].ID != "holder" ||
		!strings.Contains(refs.Issues[0].Message, "is missing") || !strings.Contains(view.Issues[0].Message, "falta el destino") || !strings.Contains(view.Issues[0].Message, "gone {target}") {
		t.Fatalf("stage references: raw %+v, displayed %+v", refs, view)
	}
}
