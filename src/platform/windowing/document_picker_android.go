package windowing

func newDocumentPicker(w *Window) *DocumentPicker {
	return &DocumentPicker{start: w.androidDocumentStart, poll: w.androidDocumentPoll}
}
