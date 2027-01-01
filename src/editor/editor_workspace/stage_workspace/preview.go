package stage_workspace

import (
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/platform/hid"
)

func (w *StageWorkspace) offerFasterPreview() {
	win := w.Host.Window
	m := &win.Mouse
	if !win.IsFocused() || w.IsBlurred || w.viewMenu.page != nil || w.live.state != "" || w.ed.IsInputFocused() ||
		m.Down(hid.MouseButtonLeft) || m.Down(hid.MouseButtonRight) || m.Down(hid.MouseButtonMiddle) || win.Navigation.DirectPending() {
		return
	}
	w.stageView.SetPreviewPromptShown(true)
	w.ed.BlurInterface()
	if _, err := confirm_prompt.Show(w.Host, w.previewPrompt()); err != nil {
		w.ed.FocusInterface()
		slog.Error("Showing Stage preview prompt", "error", err)
	}
}

func (w *StageWorkspace) previewPrompt() confirm_prompt.Config {
	choose := func(preference string) {
		w.ed.Settings().StagePreview = preference
		w.ed.UpdateSettings()
		w.ed.FocusInterface()
	}
	return confirm_prompt.Config{
		Title: w.messages().Label("editor.stage.slow", "Stage preview is running slowly"),
		Description: w.messages().Label("editor.stage.slowIntro", "Stage has been rendering below 30 FPS. Faster preview lowers 3D resolution and skips shadows and some effects. Lighting and Play stay unchanged.") + "\n\n" +
			w.messages().Label("editor.stage.slowChoice", "Choose a default for all projects, or select Not now to skip this session.") + "\n\n" +
			w.messages().Label("editor.stage.slowPath", "Change it anytime in Settings > Editor > Display > Stage preview."),
		CancelText:  w.messages().Label("editor.stage.later", "Not now"),
		DiscardText: w.messages().Label("editor.stage.standard", "Keep standard"),
		ConfirmText: w.messages().Label("editor.stage.faster", "Use faster preview"),
		OnCancel:    w.ed.FocusInterface,
		OnDiscard:   func() { choose(editor_settings.StagePreviewStandard) },
		OnConfirm:   func() { choose(editor_settings.StagePreviewFaster) },
	}
}
