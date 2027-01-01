package motion_workspace

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
)

func TestLocalizedMotionDetails(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = messages.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	w := new(Workspace)
	w.Host = &engine.Host{Messages: messages}

	if got := w.detailLabel("commands", []any{"M", "L"}); got != "Editar trayectoria (2)" {
		t.Fatal(got)
	}
	if got := w.easingLabel("in", "Sine"); got != "Entrada · Seno" {
		t.Fatal(got)
	}
	changes := []fields{{"kind": "shape", "id": "Door {field}", "field": "width", "before": "left", "after": "center"}}
	text, _ := w.changeLines(changes)
	for _, part := range []string{"Forma", "Door {field}", `"left"`, `"center"`} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %q", part, text)
		}
	}
	if changes[0]["field"] != "width" {
		t.Fatal(changes)
	}
	_, err = mtNumber("-1")
	if err == nil || err.Error() != "enter non-negative seconds" || !strings.Contains(w.errorText(err), "segundos") {
		t.Fatal(err)
	}
}
