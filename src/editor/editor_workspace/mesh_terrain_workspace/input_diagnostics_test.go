package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
)

func TestTerrainInputDiagnostics(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("fr"); err != nil {
		t.Fatal(err)
	}
	var w Workspace
	w.Host = &engine.Host{Messages: m}
	for _, e := range []error{
		errors.New("Return to the full stack before moving an operation."),
		localization.Errorf("output %d needs a unique channel name", 2),
		errors.New("no previous tool target in this terrain revision"),
		fmt.Errorf("input edit 2: %w", errors.New("vertex index out of range")), errors.New("enter a weight in [0,1]"), errors.New("raster dimensions 0 x 31 must contain 1 to 16777216 samples")} {
		got := w.inputDiagnostic(e)
		if got == e.Error() || strings.Contains(got, "editor.terrain.") {
			t.Fatal(got)
		}
	}
}
