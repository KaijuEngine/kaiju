package compression

import (
	"os/exec"
	"syscall"
)

func hideEncoderWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
