//go:build !windows

package compression

import "os/exec"

func hideEncoderWindow(*exec.Cmd) {}
