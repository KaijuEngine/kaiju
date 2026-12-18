//go:build debug && editor

package stage_workspace

import "kaijuengine.com/engine/ui/markup/document"

// TilePaintElement exposes ordinary controls to the native integration harness.
func (w *StageWorkspace) TilePaintElement(id string) *document.Element {
	if e, ok := w.detailsDoc.GetElementById(id); ok {
		return e
	}
	return w.contentUI.element(id)
}
