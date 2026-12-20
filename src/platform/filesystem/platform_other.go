//go:build !android

package filesystem

// InitializePlatform is a no-op on platforms with system-provided paths.
func InitializePlatform(state any) {}
