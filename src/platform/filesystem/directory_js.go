package filesystem

import (
	"errors"
	"os/exec"
)

// The browser game reads its packaged content from memory. Host directories
// and desktop shell actions aren't available in a web page.
func knownPaths() map[string]string                       { return map[string]string{} }
func imageDirectory() (string, error)                     { return "", errors.ErrUnsupported }
func gameDirectory() (string, error)                      { return "", errors.ErrUnsupported }
func dialogAvailable(DialogOptions) bool                  { return false }
func openDialog(DialogOptions, uintptr) ([]string, error) { return nil, errors.ErrUnsupported }
func openFileBrowserCommand(string) *exec.Cmd             { return &exec.Cmd{Err: errors.ErrUnsupported} }
func openFileBrowserSelectCommand(path string) *exec.Cmd  { return openFileBrowserCommand(path) }
func openFileInTextEditor(path string) *exec.Cmd          { return openFileBrowserCommand(path) }
