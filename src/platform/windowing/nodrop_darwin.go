//go:build !ios && !editor && !filedrop

package windowing

func (w *Window) deliverDrop(cocoaEvent) {}
