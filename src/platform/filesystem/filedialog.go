package filesystem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

type DialogMode uint8

const (
	DialogOpenFile DialogMode = iota
	DialogOpenFolder
	DialogOpenFileOrFolder
	DialogSaveFile
)

// DialogOptions describes a native picker. Extensions are alternatives, e.g.
// .jpg and .png. They never restrict folder navigation or folder selection.
type DialogOptions struct {
	Mode                          DialogMode
	Title, StartingPath, FileName string
	Extensions                    []DialogExtension
	MultiSelect                   bool
}

// DialogAvailable reports whether the platform can present the requested mode.
func DialogAvailable(o DialogOptions) bool {
	return o.Mode <= DialogSaveFile && !(o.Mode == DialogSaveFile && o.MultiSelect) && dialogAvailable(o)
}

func (o *DialogOptions) prepare() error {
	if strings.ContainsRune(o.Title+o.StartingPath+o.FileName, 0) {
		return errors.New("dialog argument contains NUL")
	}
	if o.StartingPath != "" {
		path, err := filepath.Abs(o.StartingPath)
		if err != nil {
			return err
		}
		o.StartingPath = path
	}
	if o.Mode == DialogOpenFolder {
		o.Extensions = nil
		return nil
	}
	exts := make([]DialogExtension, 0, len(o.Extensions))
	seen := make(map[string]bool)
	for _, e := range o.Extensions {
		ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e.Extension), "."))
		if ext == "" || strings.ContainsAny(ext, "\x00/\\;*?[]| \r\n\t") || strings.ContainsRune(e.Name, 0) {
			return fmt.Errorf("invalid dialog extension %q", e.Extension)
		}
		if !seen[ext] {
			seen[ext] = true
			e.Extension = "." + ext
			exts = append(exts, e)
		}
	}
	o.Extensions = exts
	return nil
}

func (o DialogOptions) filterName() string {
	if len(o.Extensions) == 1 && o.Extensions[0].Name != "" {
		return o.Extensions[0].Name
	}
	return "Supported Files"
}

func (o DialogOptions) validate(paths []string) error {
	if !o.MultiSelect && len(paths) > 1 {
		return errors.New("unexpected multiple selections")
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("invalid dialog path %q", path)
		}
		info, err := os.Stat(path)
		if err != nil && !(o.Mode == DialogSaveFile && errors.Is(err, os.ErrNotExist)) {
			return err
		}
		if info != nil && info.IsDir() {
			if o.Mode != DialogOpenFolder && o.Mode != DialogOpenFileOrFolder {
				return fmt.Errorf("expected a file: %s", path)
			}
			continue
		}
		if o.Mode == DialogOpenFolder {
			return fmt.Errorf("expected a directory: %s", path)
		}
		if len(o.Extensions) > 0 {
			name := strings.ToLower(filepath.Base(path))
			matched := false
			for _, e := range o.Extensions {
				if strings.HasSuffix(name, e.Extension) {
					matched = true
					break
				}
			}
			if !matched {
				return fmt.Errorf("unsupported file type: %s", path)
			}
		}
	}
	return nil
}

// OpenDialogWindow blocks until the user accepts or cancels. Cancellation returns
// no paths and no error. A failure never returns a partial selection.
func OpenDialogWindow(o DialogOptions, owner unsafe.Pointer) ([]string, error) {
	if !DialogAvailable(o) {
		return nil, errors.ErrUnsupported
	}
	if err := o.prepare(); err != nil {
		return nil, err
	}
	paths, err := openDialog(o, uintptr(owner))
	if err != nil {
		return nil, err
	}
	if err = o.validate(paths); err != nil {
		return nil, err
	}
	return paths, nil
}

func singleDialog(o DialogOptions, ok func(string), cancel func(), owner unsafe.Pointer) error {
	paths, err := OpenDialogWindow(o, owner)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		if cancel != nil {
			cancel()
		}
	} else if ok != nil {
		ok(paths[0])
	}
	return nil
}
