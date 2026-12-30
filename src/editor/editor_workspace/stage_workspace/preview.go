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
		Title: "Stage preview is running slowly",
		Description: "Stage has been rendering below 30 FPS. Faster preview lowers 3D resolution and skips shadows and some effects. Lighting and Play stay unchanged.\n\n" +
			"Choose a default for all projects, or select Not now to skip this session.\n\n" +
			"Change it anytime in Settings > Editor > Display > Stage preview.",
		CancelText:  "Not now",
		DiscardText: "Keep standard",
		ConfirmText: "Use faster preview",
		OnCancel:    w.ed.FocusInterface,
		OnDiscard:   func() { choose(editor_settings.StagePreviewStandard) },
		OnConfirm:   func() { choose(editor_settings.StagePreviewFaster) },
	}
}
