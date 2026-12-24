//go:build !windows && !js

package crashreport

import (
	"os/exec"
	"runtime"
	"strings"
)

func hideConsole(*exec.Cmd) {}

func openDraft(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Run()
	}
	return exec.Command("xdg-open", url).Run()
}

// Pass all report content as data, never as shell or AppleScript source.
func ask(title, text, accept string, comment bool) (string, bool) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := `on run argv
   set heading to item 1 of argv
   set prompt to item 2 of argv
   set actionName to item 3 of argv
   if item 4 of argv is "entry" then
    return text returned of (display dialog prompt with title heading default answer "" buttons {"Cancel", actionName} default button actionName cancel button "Cancel")
   end if
   return button returned of (display dialog prompt with title heading buttons {"Cancel", actionName} default button "Cancel" cancel button "Cancel")
  end run`
		kind := "confirmation"
		if comment {
			kind = "entry"
		}
		cmd = exec.Command("osascript", "-e", script, title, text, accept, kind)
	case "linux":
		if _, err := exec.LookPath("zenity"); err == nil {
			mode := "--question"
			if strings.Contains(text, "\n") {
				cmd = exec.Command("zenity", "--text-info", "--title="+title, "--ok-label="+accept, "--width=620", "--height=520")
				cmd.Stdin = strings.NewReader(text)
				break
			}
			if comment {
				mode = "--entry"
			}
			args := []string{mode, "--title=" + title, "--text=" + text, "--ok-label=" + accept, "--width=550"}
			if !comment {
				args = append(args, "--default-cancel", "--no-markup")
			}
			cmd = exec.Command("zenity", args...)
		} else {
			if comment {
				cmd = exec.Command("kdialog", "--title", title, "--inputbox", text, "", "--ok-label", accept)
			} else {
				cmd = exec.Command("kdialog", "--title", title, "--yesno", text, "--yes-label", accept, "--no-label", "Cancel")
			}
		}
	default:
		return "", false
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func show(c Config, r Report) {
	title := r.Application + " — Crash report"
	comment, ok := ask(title, r.Error+". What were you doing? (optional)", "Review report", true)
	if !ok {
		return
	}
	r.Comment = clean(comment, 512)
	if c.Restart {
		defer func() {
			if _, ok := ask(title, "Restart the application?", "Restart", false); ok {
				restart()
			}
		}()
	}
	for {
		d, err := prepare(c, r)
		if err != nil {
			comment, ok = ask(title, err.Error(), "Review report", true)
			if !ok {
				return
			}
			r.Comment = clean(comment, 512)
			continue
		}
		if _, ok := ask(title, d.notice+"\n\n"+d.preview, d.label, false); !ok {
			return
		}
		if deliver(c, d) == nil {
			return
		}
		if _, ok := ask(title, "Delivery failed.", "Try again", false); !ok {
			break
		}
	}
	if _, ok := ask(title, "Keep a local copy in your home folder?", "Save report", false); ok {
		saveReport(r)
	}
}
