package jumplist

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
	"kaijuengine.com/editor/internal/userfiles"
)

type entry struct{ title, description, arguments string }

var newWindow = entry{"New window", "Open the Kaiju project picker", "-jumplist"}

func projectArgument(arguments string) string {
	args, err := windows.DecomposeCommandLine(arguments)
	if err != nil || len(args) != 2 || args[0] != "-jumplist" {
		return ""
	}
	path, ok := strings.CutPrefix(args[1], "-openproject=")
	if !ok || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

func projectEntries(paths []string) []entry {
	var items []entry
	seen := make(map[string]bool)
	names := make(map[string]int)
	for _, path := range paths {
		if path == "" {
			continue
		}
		path, err := filepath.Abs(path)
		if err != nil || seen[strings.ToUpper(path)] {
			continue
		}
		if info, err := os.Stat(filepath.Join(path, "database", "project.json")); err != nil || info.IsDir() {
			continue
		}
		seen[strings.ToUpper(path)] = true
		name := filepath.Base(path)
		names[strings.ToUpper(name)]++
		args := windows.ComposeCommandLine([]string{"-jumplist", "-openproject=" + path})
		items = append(items, entry{name, path, args})
	}
	for i, item := range items {
		if names[strings.ToUpper(item.title)] > 1 {
			items[i].title += " (" + filepath.Dir(item.description) + ")"
		}
	}
	return items
}

// Keep only hashes, separate from the picker's recent project history.
type exclusions map[string]bool

func (hidden exclusions) filter(projects []entry, removed []string, opened string) ([]entry, bool) {
	if opened != "" {
		delete(hidden, projectKey(opened))
	}
	for _, path := range removed {
		hidden[projectKey(path)] = true
	}
	var visible []entry
	for _, item := range projects {
		if !hidden[projectKey(item.description)] {
			visible = append(visible, item)
		}
	}
	// Windows rejects a destination removed in the current transaction.
	// If the user just reopened it, commit once before adding it back.
	return visible, opened != "" && hidden[projectKey(opened)]
}

func (hidden exclusions) save(path string) error {
	data, err := json.Marshal(hidden)
	if err != nil {
		return err
	}
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, data) {
		return nil
	}
	return replaceFile(path, data)
}

func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".jumplist-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// The editor sets its window icon at runtime. Shell links need a persistent
// icon file even after the editor exits. Wrap a scaled PNG in a one-image ICO.
func cacheIcon(path string, load func() ([]byte, error)) error {
	if info, err := os.Stat(path); err == nil && info.Size() > 22 {
		return nil
	}
	data, err := load()
	if err != nil {
		return err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	const size = 64
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	buf.Write([]byte{0, 0, 1, 0, 1, 0, size, size, 0, 0, 1, 0, 32, 0, 0, 0, 0, 0, 22, 0, 0, 0})
	if err := png.Encode(&buf, dst); err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(buf.Bytes()[14:], uint32(buf.Len()-22))
	return replaceFile(path, buf.Bytes())
}

// Update serializes publication across windows, reading history only after
// taking the lock so a slow startup refresh cannot undo a later project open.
func Update(dir, exe, cwd, opened string, history func(string) ([]string, error), loadIcon func() ([]byte, error)) error {
	unlock, err := userfiles.Lock(filepath.Join(dir, "jumplist.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	paths, err := history(dir)
	if err != nil {
		slog.Warn("failed to read Windows Jump List projects", "error", err)
	}
	projects := projectEntries(paths)
	statePath := filepath.Join(dir, "jumplist-hidden.json")
	hidden := make(exclusions)
	if data, err := os.ReadFile(statePath); err == nil {
		if err := json.Unmarshal(data, &hidden); err != nil {
			slog.Warn("failed to read Jump List exclusions", "error", err)
			projects = nil
		}
		if hidden == nil {
			hidden = make(exclusions)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	icon := filepath.Join(dir, "kaiju-editor.ico")
	if err := cacheIcon(icon, loadIcon); err != nil {
		slog.Warn("failed to cache Kaiju Jump List icon", "error", err)
		icon = exe
	}
	id := debugID(exe, cwd)
	target, err := debugTarget(dir, exe, id)
	if err != nil {
		return err
	}
	l := launcher{target, cwd, icon, id}
	return withCOM(func() error {
		list, err := l.destinationList()
		if err != nil {
			return err
		}
		defer list.call(release)
		retry, err := l.publish(list, projects, hidden, opened, statePath)
		if err == nil && retry {
			_, err = l.publish(list, projects, hidden, opened, statePath)
		}
		return err
	})
}
