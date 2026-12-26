//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func dialog(text string, question bool) bool {
	const yes = "Restore previous version"
	const no = "Keep waiting"
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		script := `on run argv
   display dialog (item 1 of argv) buttons {"Keep waiting","Restore previous version"} default button 1 cancel button 1 with title "Kaiju editor recovery"
  end run`
		if !question {
			script = "on run argv\n display dialog (item 1 of argv) buttons {\"OK\"}\nend run"
		}
		cmd = exec.Command("/usr/bin/osascript", "-e", script, text)
	} else if _, err := exec.LookPath("zenity"); err == nil {
		if question {
			cmd = exec.Command("zenity", "--question", "--no-markup", "--default-cancel", "--ok-label="+yes, "--cancel-label="+no, "--text="+text)
		} else {
			cmd = exec.Command("zenity", "--error", "--no-markup", "--text="+text)
		}
	} else if _, err := exec.LookPath("kdialog"); err == nil {
		if question {
			cmd = exec.Command("kdialog", "--yesno", text, "--yes-label", yes, "--no-label", no)
		} else {
			cmd = exec.Command("kdialog", "--error", text)
		}
	} else {
		buttons := "OK:1"
		if question {
			buttons = no + ":1," + yes + ":0"
		}
		cmd = exec.Command("xmessage", "-center", "-buttons", buttons, text)
	}
	// Replace this prompt process so the supervisor can dismiss the actual
	// native dialog when the editor becomes ready.
	if question && cmd.Err == nil {
		_ = syscall.Exec(cmd.Path, cmd.Args, os.Environ())
		return false
	}
	_ = cmd.Run()
	return false
}
