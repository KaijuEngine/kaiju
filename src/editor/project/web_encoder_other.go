//go:build !windows

package project

import "os/exec"

func hideEncoderWindow(*exec.Cmd) {}
