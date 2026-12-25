//go:build windows

/******************************************************************************/
/* directory_windows.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package filesystem

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func knownPaths() map[string]string {
	folders := map[string]*windows.KNOWNFOLDERID{
		"Desktop":   windows.FOLDERID_Desktop,
		"Documents": windows.FOLDERID_Documents,
		"Downloads": windows.FOLDERID_Downloads,
		"Music":     windows.FOLDERID_Music,
		"Pictures":  windows.FOLDERID_Pictures,
		"Videos":    windows.FOLDERID_Videos,
	}
	paths := make(map[string]string, len(folders))
	for _, r := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		str := fmt.Sprintf("%c:\\", r)
		s, err := os.Stat(str)
		if err != nil || !s.IsDir() {
			continue
		}
		// TODO:  Get the drive name
		paths[str] = str
	}
	for name, id := range folders {
		path, err := windows.KnownFolderPath(id, 0)
		if err != nil {
			fmt.Printf("%s: %v\n", name, err)
			continue
		}
		paths[name] = path
	}
	return paths
}

func imageDirectory() (string, error) {
	userFolder, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(userFolder, "Pictures"), nil
}

func openFileInTextEditor(path string) *exec.Cmd {
	return exec.Command("cmd.exe", "/C", "notepad", path)
}

func openFolder(path string) error {
	// Pass the directory as a single native path, even when the project
	// name contains spaces or shell metacharacters.
	dir, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", dir)
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, name, nil, nil, windows.SW_SHOWNORMAL)
}

func openFileBrowserSelectCommand(path string) *exec.Cmd {
	return exec.Command("explorer.exe", "/select,", path)
}
