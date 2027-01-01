package menu_bar

import (
	"os"
	"testing"

	"kaijuengine.com/localization"
)

func TestHistoryCaption(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("es"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		redo     bool
		op, want string
	}{
		{false, "Create Entity", m.Text("editor.undo") + " Crear entidad"},
		{true, "Reset Transform", m.Text("editor.redo") + " Restablecer transformación"},
		{true, "", m.Text("editor.redo")},
		{false, "Custom {step}", m.Text("editor.undo") + " Custom {step}"},
	} {
		if got := historyCaption(m, c.redo, c.op); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
