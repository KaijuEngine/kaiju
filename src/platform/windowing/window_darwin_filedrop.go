//go:build darwin && !ios && (editor || filedrop)

package windowing

func (w *Window) setFileDropEnabled(enabled bool) {
	onMain(func() {
		view := uintptr(w.handle)
		if enabled {
			send(view, "registerForDraggedTypes:", send(class("NSArray"), "arrayWithObject:", ns("public.file-url")))
		} else {
			send(view, "unregisterDraggedTypes")
		}
	})
}
func (w *Window) deliverDrop(e cocoaEvent) {
	w.fileDrop.addFileDropToQueue(FileDropEvent{X: int(e.x), Y: int(e.y), Paths: e.paths})
}
