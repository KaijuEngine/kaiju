//go:build !android

package windowing

// HapticFeedback returns false on platforms without a window haptic backend.
func (*Window) HapticFeedback() bool { return false }
