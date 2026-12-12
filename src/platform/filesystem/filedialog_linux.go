//go:build linux && !android

package filesystem

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func dialogHelper(o DialogOptions) string {
	if o.Mode == DialogOpenFileOrFolder || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") {
		return ""
	}
	helpers := []string{"zenity", "kdialog"}
	if strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "KDE") || os.Getenv("KDE_FULL_SESSION") == "true" {
		helpers[0], helpers[1] = helpers[1], helpers[0]
	}
	for _, name := range helpers {
		if name == "kdialog" && o.Mode == DialogOpenFolder && o.MultiSelect {
			continue
		}
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func dialogAvailable(o DialogOptions) bool { return dialogHelper(o) != "" }

// Desktop helpers use glob filters on case-sensitive filesystems.
func extensionGlob(extension string) string {
	var pattern strings.Builder
	pattern.WriteByte('*')
	for _, c := range extension {
		if c >= 'a' && c <= 'z' {
			pattern.WriteByte('[')
			pattern.WriteRune(c)
			pattern.WriteRune(c - 'a' + 'A')
			pattern.WriteByte(']')
		} else {
			pattern.WriteRune(c)
		}
	}
	return pattern.String()
}

func dialogArgs(helper string, o DialogOptions) ([]string, string) {
	start := o.StartingPath
	if start != "" && !strings.HasSuffix(start, "/") {
		start += "/"
	}
	if o.Mode == DialogSaveFile {
		start += o.FileName
	}
	globs := make([]string, len(o.Extensions))
	for i, e := range o.Extensions {
		globs[i] = extensionGlob(e.Extension)
	}
	filter := strings.Join(globs, " ")
	if filepath.Base(helper) == "kdialog" {
		var args []string
		if o.Title != "" {
			args = append(args, "--title", o.Title)
		}
		if o.MultiSelect {
			args = append(args, "--multiple", "--separate-output")
		}
		mode := "--getopenfilename"
		switch o.Mode {
		case DialogOpenFolder:
			mode = "--getexistingdirectory"
		case DialogSaveFile:
			mode = "--getsavefilename"
		}
		args = append(args, mode, start)
		if filter != "" {
			args = append(args, filter)
		}
		return args, "\n"
	}
	const sep = "\x1f"
	args := []string{"--file-selection"}
	if o.Title != "" {
		args = append(args, "--title="+o.Title)
	}
	if start != "" {
		args = append(args, "--filename="+start)
	}
	if o.MultiSelect {
		args = append(args, "--multiple", "--separator="+sep)
	}
	switch o.Mode {
	case DialogOpenFolder:
		args = append(args, "--directory")
	case DialogSaveFile:
		args = append(args, "--save", "--confirm-overwrite")
	}
	if filter != "" {
		args = append(args, "--file-filter="+o.filterName()+" | "+filter)
	}
	return args, sep
}

func openDialog(o DialogOptions, _ uintptr) ([]string, error) {
	helper := dialogHelper(o)
	if helper == "" {
		return nil, errors.ErrUnsupported
	}
	args, sep := dialogArgs(helper, o)
	out, err := exec.Command(helper, args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			// Both helpers report Cancel with status 1. GTK and Qt may
			// also write theme and session warnings to stderr on success.
			if exit.ExitCode() == 1 && !strings.Contains(strings.ToLower(string(exit.Stderr)), "cannot open display") {
				return nil, nil
			}
			return nil, fmt.Errorf("%s: %w: %s", helper, err, exit.Stderr)
		}
		return nil, err
	}
	result := strings.TrimSuffix(string(out), "\n")
	if result == "" {
		return nil, errors.New("empty file dialog response")
	}
	if o.MultiSelect {
		return strings.Split(result, sep), nil
	}
	return []string{result}, nil
}
