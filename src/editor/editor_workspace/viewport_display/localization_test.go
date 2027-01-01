package viewport_display

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/localization"
	"kaijuengine.com/rendering"
)

func TestLocalizedViewportValidation(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("es"); err != nil {
		t.Fatal(err)
	}
	d := rendering.DefaultViewportDisplay()
	d.Grid.Spacing = -1
	if err := d.Validate(); err == nil {
		t.Fatal("invalid spacing accepted")
	} else if text := displayDiagnostic(m, err.Error()); text == err.Error() || strings.Contains(text, "editor.") {
		t.Fatal(text)
	}
	if got := numberCaption(m, "markerSize"); got == "markerSize" || !strings.Contains(got, "96") {
		t.Fatalf("bad field caption: %q", got)
	}
}
