package stage_workspace

import (
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
)

func (w *StageWorkspace) compositionMenu(actions []editor_stage_view.ToolAction) {
	controls := w.stageView.InteractiveControls()
	options := make([]context_menu.ContextMenuOption, 0, len(actions))
	for _, a := range actions {
		options = append(options, context_menu.ContextMenuOption{Label: a.Label, Call: func() {
			if controls == w.stageView.InteractiveControls() && !w.stageView.ToolStrokeActive() {
				a.Run()
			}
		}})
	}
	w.ed.BlurInterface()
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
}
