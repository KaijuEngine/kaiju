//go:build darwin && !ios

package filesystem

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const osascript = "/usr/bin/osascript"

func dialogAvailable(DialogOptions) bool {
	_, err := exec.LookPath(osascript)
	return err == nil
}

// Run AppKit in osascript's process. All user data goes through a JSON
// argument, including paths with quotes, newlines or shell metacharacters.
const appKitDialog = `
ObjC.import('AppKit')
function run(argv) {
 const o = JSON.parse(argv[0])
 const app = $.NSApplication.sharedApplication
 app.setActivationPolicy($.NSApplicationActivationPolicyAccessory)
 const panel = o.Save ? $.NSSavePanel.savePanel : $.NSOpenPanel.openPanel
 if (!o.Save) {
  panel.canChooseFiles = o.Files
  panel.canChooseDirectories = o.Folders
  panel.allowsMultipleSelection = o.MultiSelect
 }
 panel.canCreateDirectories = true
 if (o.Title) panel.message = o.Title
 if (o.StartingPath) panel.directoryURL = $.NSURL.fileURLWithPath(o.StartingPath)
 if (o.FileName) panel.nameFieldStringValue = o.FileName
 if (o.Types.length) {
  panel.allowedFileTypes = $(o.Types)
  panel.allowsOtherFileTypes = false
 }
 app.activateIgnoringOtherApps(true)
 if (panel.runModal !== $.NSModalResponseOK) return 'null'
 if (o.Save) return JSON.stringify([ObjC.unwrap(panel.URL.path)])
 const paths = []
 const urls = panel.URLs
 for (let i = 0; i < urls.count; ++i) paths.push(ObjC.unwrap(urls.objectAtIndex(i).path))
 return JSON.stringify(paths)
}
`

func openDialog(o DialogOptions, _ uintptr) ([]string, error) {
	types := make([]string, len(o.Extensions))
	for i, e := range o.Extensions {
		types[i] = strings.TrimPrefix(e.Extension, ".")
	}
	arg, err := json.Marshal(struct {
		DialogOptions
		Save, Files, Folders bool
		Types                []string
	}{o, o.Mode == DialogSaveFile, o.Mode != DialogOpenFolder, o.Mode == DialogOpenFolder || o.Mode == DialogOpenFileOrFolder, types})
	if err != nil {
		return nil, err
	}
	out, err := exec.Command(osascript, "-l", "JavaScript", "-e", appKitDialog, string(arg)).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("osascript: %w: %s", err, exit.Stderr)
		}
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(out, &paths); err != nil {
		return nil, err
	}
	return paths, nil
}
