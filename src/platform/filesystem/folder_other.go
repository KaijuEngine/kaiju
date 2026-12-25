//go:build !windows

package filesystem

import "path/filepath"

func openFolder(path string) error {
	return openFileBrowserCommand(filepath.ToSlash(path)).Run()
}
