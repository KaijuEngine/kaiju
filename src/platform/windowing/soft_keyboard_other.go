//go:build !ios

package windowing

func (*Window) ShowSoftKeyboard(TextInputTarget, string, bool, bool) {}
func (*Window) HideSoftKeyboard(TextInputTarget)                     {}
