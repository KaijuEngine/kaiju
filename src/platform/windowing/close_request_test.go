package windowing

import "testing"

func TestRequestClose(t *testing.T) {
	var w Window
	requested := false
	w.OnCloseRequest = func() { requested = true }
	w.RequestClose()
	if !requested || w.IsClosed() {
		t.Fatal("request shut down before a decision")
	}
	w.OnCloseRequest = nil
	w.RequestClose()
	if !w.IsClosed() {
		t.Fatal("unhandled close request did not exit")
	}
}
