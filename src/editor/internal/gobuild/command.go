// Package gobuild configures desktop Go commands launched by the editor.
package gobuild

import (
	"os"
	"os/exec"
)

// Command keeps an explicit CGO_ENABLED=1 for games or plugins that need it.
// An installed compiler or a machine-wide Go default should not opt users in.
func Command(args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	if os.Getenv("CGO_ENABLED") != "1" {
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	}
	return cmd
}
