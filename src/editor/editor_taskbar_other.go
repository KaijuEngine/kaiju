//go:build !windows

package editor

func activateTaskbarProject(string) bool { return false }
func (*Editor) refreshTaskbar(string)    {}
