package main

import (
	"reflect"
	"testing"
)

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
		if err := checkPilot(content+"editor/ui/global/menu_bar.go.html", text); err == nil {
			t.Fatal(text)
		}
	}
}
