//go:build !android && !editor && !filedrop

package windowing

// xDrop is empty when file drop support is compiled out. The real
// XDND state lives in window_linux_filedrop.go.
type xDrop struct{}

func (*waylandWindow) drop(*Window, *sdlEvent) {}

func (w *Window) setFileDropEnabled(bool) {}

func (w *Window) dropEvent(*xEvent) bool { return false }

func (w *Window) expireDrop() {}
