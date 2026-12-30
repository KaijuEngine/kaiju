package stage_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
)

type previewTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	settings       editor_settings.Settings
	saves, focuses int
}

func (e *previewTestEditor) Settings() *editor_settings.Settings { return &e.settings }
func (e *previewTestEditor) UpdateSettings()                     { e.saves++ }
func (e *previewTestEditor) FocusInterface()                     { e.focuses++ }

func TestSlowPreviewChoices(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		saves int
	}{
		{editor_settings.StagePreviewAsk, 0},
		{editor_settings.StagePreviewStandard, 1},
		{editor_settings.StagePreviewFaster, 1},
	} {
		ed := &previewTestEditor{}
		w := StageWorkspace{ed: ed}
		p := w.previewPrompt()
		if !strings.Contains(p.Description, "Settings > Editor > Display > Stage preview") {
			t.Fatal("missing path to the editor preference")
		}
		switch tc.mode {
		case editor_settings.StagePreviewAsk:
			p.OnCancel()
		case editor_settings.StagePreviewStandard:
			p.OnDiscard()
		case editor_settings.StagePreviewFaster:
			p.OnConfirm()
		}
		if ed.focuses != 1 || ed.saves != tc.saves || ed.settings.StagePreview != tc.mode {
			t.Errorf("choice %q: got %q, %d saves and %d focus calls", tc.mode, ed.settings.StagePreview, ed.saves, ed.focuses)
		}
	}
}
