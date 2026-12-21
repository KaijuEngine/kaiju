//go:build !android && !ios

package windowing

func newDocumentPicker(*Window) *DocumentPicker { return nil }
