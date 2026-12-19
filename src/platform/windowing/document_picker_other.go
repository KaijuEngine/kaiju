//go:build !android

package windowing

func newDocumentPicker(*Window) *DocumentPicker { return nil }
