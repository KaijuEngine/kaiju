package dialogue_workspace

import (
	"kaijuengine.com/editor/authoring/dialoguestudio"
	"testing"

	"kaijuengine.com/engine/systems/dialogue"
)

func TestGroupAndLocalizationPreserveHistoryAndLinks(t *testing.T) {
	d := dialogue.Document{Version: dialogue.Version, Start: "a", Nodes: []dialogue.Node{{ID: "a", Text: "Hi", Next: "b"}, {ID: "b", Text: "Bye"}}}
	setGroup(&d, "a", "First")
	setGroup(&d, "b", "First")
	if len(d.Groups) != 1 {
		t.Fatal("duplicate group")
	}
	original := d.Groups[0].ID
	putTranslation(&d, "es", "a", "Hola")
	before := d.Clone()
	setGroup(&d, "b", "Second")
	putTranslation(&d, "es", "a", "Buenos días")
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(d.Groups) != 2 || groupOf(d, "b") != "Second" || groupOf(before, "b") != "First" || d.Groups[0].ID != original {
		t.Fatalf("bad membership %#v", d.Groups)
	}
	if d.Nodes[0].Next != "b" || before.Locales["es"]["a"] != "Hola" {
		t.Fatal("membership or language edit corrupted the graph")
	}
	setGroup(&d, "a", "")
	if len(d.Groups) != 1 || d.Groups[0].Label != "Second" {
		t.Fatal("unused group retained")
	}
}

func TestDialogueNewPathBoundary(t *testing.T) {
	for _, name := range []string{"Main.dialogue", "src/gameplay/dialogue/../Main.dialogue", "src/gameplay/dialogue/.dialogue", "src/gameplay/dialogue/Main.go"} {
		if err := dialoguestudio.CheckPath(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
