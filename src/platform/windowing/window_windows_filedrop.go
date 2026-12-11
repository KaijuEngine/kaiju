//go:build windows && (editor || filedrop)

package windowing

func (w *Window) setFileDropEnabled(enabled bool) {
	w.native().SetFileDropEnabled(enabled, func(x, y int, paths []string) {
		w.fileDrop.addFileDropToQueue(FileDropEvent{X: x, Y: y, Paths: paths})
	})
}
