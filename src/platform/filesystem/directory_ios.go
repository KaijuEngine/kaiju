package filesystem

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

func knownPaths() map[string]string {
	home, _ := os.UserHomeDir()
	return map[string]string{"Home": home, "Documents": filepath.Join(home, "Documents")}
}

func gameDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support"), nil
}

func imageDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Documents"), nil
}

// iOS has no desktop shell. Return the error through the shared Cmd.Run path.
func openFileBrowserCommand(string) *exec.Cmd { return &exec.Cmd{Err: errors.ErrUnsupported} }

func openFileBrowserSelectCommand(path string) *exec.Cmd { return openFileBrowserCommand(path) }

func openFileInTextEditor(path string) *exec.Cmd { return openFileBrowserCommand(path) }

func dialogAvailable(DialogOptions) bool { return false }

func openDialog(DialogOptions, uintptr) ([]string, error) { return nil, errors.ErrUnsupported }
