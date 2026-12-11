//go:build windows

/******************************************************************************/
/* directory_windows.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package filesystem

// The Win32 file dialogs are implemented in filedialog_windows.go via direct
// comdlg32 syscalls (no cgo); everything here is pure Go as well.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"kaijuengine.com/build"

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

func gameDirectory() (string, error) {
	appdata, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(appdata, "../Local", build.CompanyDirName, build.Title.AsFilePathString()), nil
}

func openFileInTextEditor(path string) *exec.Cmd {
	return exec.Command("cmd.exe", "/C", "notepad", path)
}

func openFileBrowserCommand(path string) *exec.Cmd {
	return exec.Command("cmd.exe", "/C", "start", path)
}

func openFileBrowserSelectCommand(path string) *exec.Cmd {
	return exec.Command("explorer.exe", "/select,", path)
}
