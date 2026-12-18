//go:build !windows

package editor

func prepareTaskbar(string) bool      { return false }
func (*Editor) refreshTaskbar(string) {}
