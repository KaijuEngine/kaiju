/******************************************************************************/
/* file_browser_overlay.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package file_browser

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type FileBrowser struct {
	doc                *document.Document
	uiMan              ui.Manager
	entryListElm       *document.Element
	crumbs             *document.Element
	entries            []browserEntry
	byDate, descending bool
	filePath           *document.Element
	selected           []*document.Element
	typePrefix         string
	lastTyped          time.Time
	history            []string
	historyIdx         int
	config             Config
	inInputOverlay     bool
	editingPath        bool
	trailWidth         matrix.Float
}

type Config struct {
	Title        string
	StartingPath string
	ExtFilter    []string
	OnConfirm    func(paths []string)
	OnCancel     func()
	OnlyFiles    bool
	OnlyFolders  bool
	MultiSelect  bool
}

type FileBrowserData struct {
	SystemBrowser      bool
	Title              string
	QuickAccessFolders []QuickAccessFolder
	RecentFolders      []QuickAccessFolder
	CurrentPath        string
	Drives             []QuickAccessFolder
}

type QuickAccessFolder struct {
	Name string
	Path string
	Icon string
}

type browserEntry struct {
	name     string
	dir      bool
	symlink  bool
	modified time.Time
}

func placeLabel(m *localization.Messages, name string) string {
	switch name {
	case "Desktop":
		return m.Label("editor.dialog.desktop", name)
	case "Documents":
		return m.Label("editor.dialog.documents", name)
	case "Downloads":
		return m.Label("editor.dialog.downloads", name)
	case "Pictures":
		return m.Label("editor.dialog.pictures", name)
	case "Music":
		return m.Label("editor.dialog.music", name)
	case "Videos", "Movies":
		return m.Label("editor.dialog.videos", name)
	case "Home", "UserHome":
		return m.Label("editor.dialog.home", name)
	}
	return name
}

func placeIcon(name string) string {
	switch name {
	case "Desktop":
		return "\ue30a"
	case "Documents":
		return "\ue873"
	case "Downloads":
		return "\ue2c4"
	case "Pictures":
		return "\ue3f4"
	case "Music":
		return "\ue405"
	case "Videos", "Movies":
		return "\ue04b"
	case "Home", "UserHome":
		return "\ue88a"
	default:
		return "\ue2c8"
	}
}

// Show returns a nil overlay when the system picker handles the request.
// Both paths deliver the result through config's callbacks.
func Show(host *engine.Host, config Config) (*FileBrowser, error) {
	defer tracing.NewRegion("file_browser.Show").End()
	config = config.withRecentFolders()
	config.Title = config.localizedTitle(host.Messages)
	options := config.dialogOptions()
	if preferSystem(host.Game()) && filesystem.DialogAvailable(options) {
		// UI managers defer DisableUpdate until the next frame. Wait for it
		// before a synchronous dialog can return and re-enable the caller.
		host.RunAfterFrames(2, func() {
			if err := config.pick(options, host.Window.OpenDialog, nil); err != nil {
				slog.Warn("Opening Kaiju browser after system dialog failed", "error", err)
				if _, err := showKaiju(host, config); err != nil && config.OnCancel != nil {
					config.OnCancel()
				}
			}
		})
		return nil, nil
	}
	return showKaiju(host, config)
}

func showKaiju(host *engine.Host, config Config) (*FileBrowser, error) {
	startPath := config.StartingPath
	if startPath == "" {
		switch runtime.GOOS {
		case "windows":
			startPath = "C:\\"
		case "linux":
			if userHome, err := os.UserHomeDir(); err == nil && userHome != "" {
				startPath = userHome
			} else {
				startPath = "/home"
			}
		case "darwin":
			if userHome, err := os.UserHomeDir(); err == nil && userHome != "" {
				startPath = userHome
			} else {
				startPath = "/"
			}
		default:
			slog.Error("unknown platform")
			return nil, fmt.Errorf("unknown platform: %s", runtime.GOOS)
		}
	}
	config.Title = config.localizedTitle(host.Messages)
	fb := &FileBrowser{
		historyIdx: -1,
		config:     config,
	}
	fb.uiMan.Init(host)
	data := FileBrowserData{Title: config.Title, CurrentPath: startPath, SystemBrowser: config.hasSystemBrowser()}
	folders, err := recentFolders(nil)
	if err != nil {
		slog.Warn("Cannot load recent folders", "error", err)
	}
	for _, path := range folders {
		data.RecentFolders = append(data.RecentFolders, QuickAccessFolder{Name: folderName(path), Path: path})
	}
	knownDirs := filesystem.KnownDirectories()
	for _, name := range klib.MapKeysSorted(knownDirs) {
		path := knownDirs[name]
		place := QuickAccessFolder{Name: placeLabel(host.Messages, name), Path: path, Icon: placeIcon(name)}
		if filepath.Dir(path) == path {
			data.Drives = append(data.Drives, place)
		} else {
			data.QuickAccessFolders = append(data.QuickAccessFolders, place)
		}
	}
	fb.doc, err = markup.DocumentFromHTMLAsset(&fb.uiMan, "editor/ui/overlay/file_browser.go.html",
		data, map[string]func(*document.Element){
			"selectQuickAccess": fb.selectQuickAccess,
			"clearRecent":       fb.clearRecent,
			"showRecentPath":    fb.showRecentPath,
			"hideRecentPath":    func(*document.Element) { fb.element("recentPath").UI.Hide() },
			"upFolder":          fb.upFolder,
			"back":              fb.back,
			"forward":           fb.forward,
			"reload":            fb.reload,
			"newFolder":         fb.newFolder,
			"systemBrowser":     fb.systemBrowser,
			"showSystemHint":    func(*document.Element) { fb.doc.SetElementClasses(fb.element("systemHint"), "systemHint", "visible") },
			"hideSystemHint":    func(*document.Element) { fb.doc.SetElementClasses(fb.element("systemHint"), "systemHint") },
			"selectEntry":       fb.clickEntry,
			"openEntry":         fb.openEntry,
			"confirmSelection":  fb.confirmSelection,
			"cancel":            fb.cancel,
			"setPath":           fb.setPath,
			"editPath":          fb.editPath,
			"finishEditing":     fb.finishEditing,
			"sortName":          func(*document.Element) { fb.sortBy(false) },
			"sortDate":          func(*document.Element) { fb.sortBy(true) },
		})
	if err != nil {
		slog.Error("failed to load the file browser overlay", "error", err)
		return fb, err
	}
	fb.entryListElm = fb.element("entryList")
	fb.crumbs = fb.element("crumbs")
	fb.filePath = fb.element("filePath")
	if hint := fb.element("recentPath"); hint != nil {
		hint.UI.Hide()
	}
	fb.finishEditing(nil)
	fb.entryListElm.Children[0].UI.Hide()
	fb.crumbs.Children[0].UI.Hide()
	fb.openFolder(data.CurrentPath)
	updateId := host.Updater.AddUpdate(fb.update)
	keyCallbackId := host.Window.Keyboard.AddTextKeyCallback(fb.onKeyboardType, func(text string) {
		if !fb.inInputOverlay && !fb.editingPath && !fb.uiMan.Group.HasRequests() {
			for _, r := range text {
				fb.typeRune(r)
			}
		}
	})
	fb.doc.Elements[0].UI.Entity().OnDestroy.Add(func() {
		fb.uiMan.Host.Updater.RemoveUpdate(&updateId)
		fb.uiMan.Host.Window.Keyboard.RemoveKeyCallback(keyCallbackId)
	})
	return fb, nil
}

func (fb *FileBrowser) onKeyboardType(keyId int, keyState hid.KeyState) {
	defer tracing.NewRegion("FileBrowser.onKeyboardType").End()
	if keyState != hid.KeyStateDown && keyState != hid.KeyStatePressedAndReleased || fb.inInputOverlay || fb.editingPath {
		return
	}
	host := fb.uiMan.Host
	if host.Window.Keyboard.HasCtrlOrMeta() {
		if keyId == hid.KeyboardKeyL {
			fb.editPath(nil)
		}
		return
	}
	if fb.uiMan.Group.HasRequests() {
		return
	}
	if host.Window.Keyboard.NativeText() {
		return
	}
	r := host.Localization.KeyToRune(&host.Window.Keyboard, keyId)
	if r == 0 {
		return
	}
	fb.typeRune(r)
}
func (fb *FileBrowser) typeRune(r rune) {
	current := -1
	if len(fb.selected) > 0 {
		// Child zero is the hidden row template.
		current = max(0, fb.entryListElm.IndexOfChild(fb.selected[len(fb.selected)-1])) - 1
	}
	if idx := fb.typeAhead(r, current, time.Now()); idx >= 0 {
		fb.selectAndScroll(fb.entryListElm.Children[idx+1])
	}
}

func (fb *FileBrowser) typeAhead(r rune, current int, now time.Time) int {
	if now.Sub(fb.lastTyped) >= time.Second {
		fb.typePrefix = ""
	}
	fb.lastTyped = now
	letter := string(unicode.ToLower(r))
	// Start a new search after the selection, but keep a matching row
	// selected while the user refines the prefix.
	start := current + 1
	if fb.typePrefix != "" {
		start = max(current, 0)
	}
	fb.typePrefix += letter
	idx := fb.findPrefix(fb.typePrefix, start, true)
	if idx < 0 && fb.typePrefix != letter && strings.Trim(fb.typePrefix, letter) == "" {
		// Repeated letters cycle unless they actually begin a name.
		fb.typePrefix = letter
		idx = fb.findPrefix(letter, current+1, false)
	}
	return idx
}

func (fb *FileBrowser) findPrefix(prefix string, start int, preferExact bool) int {
	first := -1
	for offset := range fb.entries {
		idx := (start + offset) % len(fb.entries)
		name := strings.ToLower(fb.entries[idx].name)
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if !preferExact || name == prefix {
			return idx
		}
		if first < 0 {
			first = idx
		}
	}
	return first
}

func (fb *FileBrowser) update(float64) {
	defer tracing.NewRegion("FileBrowser.update").End()
	if fb.inInputOverlay || fb.editingPath {
		return
	}
	if width := fb.crumbs.UI.Layout().ContentSize().X(); width != fb.trailWidth && width > 0 && fb.currentFolder() != "" {
		fb.updateTrail()
		fb.doc.ApplyStyles()
	}
	if fb.uiMan.Group.HasRequests() || fb.uiMan.Group.IsFocusedOnInput() {
		return
	}
	kb := &fb.uiMan.Host.Window.Keyboard
	if kb.KeyDown(hid.KeyboardKeyUp) || kb.KeyDown(hid.KeyboardKeyDown) {
		fb.typePrefix = ""
		// We start at 1 because of the template being 0
		idx := 1
		if len(fb.entryListElm.Children) <= 1 {
			return
		}
		if len(fb.selected) > 0 {
			last := fb.selected[len(fb.selected)-1]
			if kb.KeyDown(hid.KeyboardKeyUp) {
				idx = max(1, fb.entryListElm.IndexOfChild(last)-1)
			} else if kb.KeyDown(hid.KeyboardKeyDown) {
				idx = min(len(fb.entryListElm.Children)-1,
					fb.entryListElm.IndexOfChild(last)+1)
			}
		}
		fb.selectAndScroll(fb.entryListElm.Children[idx])
	} else if kb.KeyDown(hid.KeyboardKeyEnter) || kb.KeyDown(hid.KeyboardKeyReturn) {
		if len(fb.selected) == 1 {
			fb.openEntry(fb.selected[0])
		} else {
			fb.confirmSelection(nil)
		}
	} else if kb.KeyDown(hid.KeyboardKeyLeft) || kb.KeyDown(hid.KeyboardKeyBackspace) {
		fb.back(nil)
	} else if kb.KeyDown(hid.KeyboardKeyRight) {
		fb.forward(nil)
	} else if kb.KeyDown(hid.KeyboardKeyEscape) {
		fb.cancel(nil)
	}
}

func (fb *FileBrowser) Close() {
	defer tracing.NewRegion("FileBrowser.Close").End()
	if len(fb.doc.Elements) == 0 {
		return
	}
	fb.doc.Destroy()
	// A nested system picker pauses this manager, so it may never paint
	// again to retire the browser's drawings. Shut it down after the
	// document's destroy callbacks have finished using the host.
	fb.uiMan.Host.RunNextFrame(fb.uiMan.Shutdown)
}

func (fb *FileBrowser) element(id string) *document.Element {
	elm, _ := fb.doc.GetElementById(id)
	return elm
}

func (fb *FileBrowser) currentFolder() string {
	if fb.historyIdx < 0 {
		return ""
	}
	return fb.history[fb.historyIdx]
}

func (c Config) readFolder(folder string) ([]browserEntry, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	items := make([]browserEntry, 0, len(entries))
	for _, e := range entries {
		item := browserEntry{name: e.Name(), dir: e.IsDir(), symlink: e.Type()&os.ModeSymlink != 0}
		if item.symlink {
			// Follow the target for classification only. Navigation and selection
			// keep the link's name and path, including for relative links.
			target, err := os.Stat(filepath.Join(folder, item.name))
			if err != nil {
				continue // Broken, inaccessible or cyclic link.
			}
			item.dir = target.IsDir()
			item.modified = target.ModTime()
		}
		if !item.dir && (c.OnlyFolders || !c.matchesFile(item.name)) {
			continue
		}
		if !item.symlink {
			if info, err := e.Info(); err == nil {
				item.modified = info.ModTime()
			}
		}
		items = append(items, item)
	}
	return items, nil
}

func (fb *FileBrowser) openFolder(folder string) bool {
	defer tracing.NewRegion("FileBrowser.openFolder").End()
	folder = filepath.Clean(folder)
	entries, err := fb.config.readFolder(folder)
	if err != nil {
		slog.Error("Failed to read directory", "folder", folder, "error", err)
		fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.cannotOpen", "Cannot open folder"))
		return false
	}
	if fb.currentFolder() != folder {
		fb.history = append(fb.history[:fb.historyIdx+1], folder)
		fb.historyIdx++
	}
	fb.clearSelection()
	fb.entries = entries
	fb.updateNavigation()
	fb.renderEntries()
	return true
}

func (fb *FileBrowser) showError(message string) {
	fb.element("summaryLabel").InnerLabel().SetText(message)
	fb.element("summaryValue").InnerLabel().SetText("")
	fb.doc.SetElementDisabled(fb.element("confirm"), true)
}

func folderName(path string) string {
	if filepath.Dir(path) == path {
		return path
	}
	return filepath.Base(path)
}

func folderTrail(folder string) []string {
	var trail []string
	for {
		trail = append(trail, folder)
		parent := filepath.Dir(folder)
		if parent == folder {
			break
		}
		folder = parent
	}
	slices.Reverse(trail)
	return trail
}

// The first child is the hidden template. Batch mutations so we lay out the
// directory once, even when replacing hundreds of rows.
func (fb *FileBrowser) resizeList(list *document.Element, count int) []*document.Element {
	for len(list.Children) > count+1 {
		fb.doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	if n := count + 1 - len(list.Children); n > 0 {
		fb.doc.DuplicateElementRepeatWithoutApplyStyles(list.Children[0], n)
	}
	return list.Children[1:]
}

func (fb *FileBrowser) updateTrail() {
	trail := folderTrail(fb.currentFolder())
	fb.trailWidth = fb.crumbs.UI.Layout().ContentSize().X()
	// Collapse whole ancestors, keeping the leaf and its nearest parents
	// legible. The ellipsis opens the editable, unabridged path.
	if fb.trailWidth > 0 && len(trail) > 1 {
		host := fb.uiMan.Host
		scale := host.UIScale()
		width := func(name string) matrix.Float {
			// .crumb has 4px leading padding and 16px for its separator.
			return matrix.Float(host.FontCache().MeasureString(rendering.FontRegular, name, 12*scale) + 20*scale)
		}
		available := fb.trailWidth
		for i := len(trail) - 1; i >= 0; i-- {
			cost := width(folderName(trail[i]))
			if cost > available {
				start := min(i+1, len(trail)-1)
				if available < width("…") && start < len(trail)-1 {
					start++
				}
				trail = append([]string{""}, trail[start:]...)
				break
			}
			available -= cost
		}
	}
	for i, crumb := range fb.resizeList(fb.crumbs, len(trail)) {
		crumb.SetAttribute("data-path", trail[i])
		name := folderName(trail[i])
		if trail[i] == "" {
			name = "…"
		}
		crumb.Children[0].InnerLabel().SetText(name)
		if i == len(trail)-1 {
			fb.doc.SetElementClassesWithoutApply(crumb, "crumb", "current")
		} else {
			fb.doc.SetElementClassesWithoutApply(crumb, "crumb")
		}
	}
}

func (fb *FileBrowser) updateNavigation() {
	folder := fb.currentFolder()
	fb.updateTrail()
	var active *document.Element
	places := slices.Clone(fb.doc.GetElementsByClass("place"))
	for _, place := range places {
		p := place.Attribute("data-path")
		if rel, err := filepath.Rel(p, folder); err == nil && filepath.IsLocal(rel) && (active == nil || len(p) > len(active.Attribute("data-path"))) {
			active = place
		}
		fb.doc.SetElementClassesWithoutApply(place, "place")
	}
	if active != nil {
		fb.doc.SetElementClassesWithoutApply(active, "place", "active")
	}
	for id, enabled := range map[string]bool{"up": filepath.Dir(folder) != folder, "back": fb.historyIdx > 0, "forward": fb.historyIdx+1 < len(fb.history)} {
		classes := []string{"nav", "icon", id}
		if !enabled {
			classes = append(classes, "unavailable")
		}
		fb.doc.SetElementClassesWithoutApply(fb.element(id), classes...)
	}
}

func (fb *FileBrowser) sortBy(date bool) {
	if fb.byDate == date {
		fb.descending = !fb.descending
	} else {
		fb.byDate = date
		fb.descending = date
	}
	fb.renderEntries()
	if len(fb.selected) > 0 {
		fb.entryListElm.UIPanel.ScrollToChild(fb.selected[0].UI)
	}
}

func (fb *FileBrowser) renderEntries() {
	fb.typePrefix = ""
	selected := make(map[string]bool, len(fb.selected))
	for _, row := range fb.selected {
		selected[row.Attribute("data-path")] = true
	}
	fb.clearSelection()
	slices.SortFunc(fb.entries, func(a, b browserEntry) int {
		if a.dir != b.dir {
			if a.dir {
				return -1
			}
			return 1
		}
		if fb.descending {
			a, b = b, a
		}
		if fb.byDate {
			if cmp := a.modified.Compare(b.modified); cmp != 0 {
				return cmp
			}
		}
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	arrow := "\ue5d8"
	if fb.descending {
		arrow = "\ue5db"
	}
	for id, visible := range map[string]bool{"nameOrder": !fb.byDate, "dateOrder": fb.byDate} {
		e := fb.element(id)
		e.UI.SetVisibility(visible)
		e.InnerLabel().SetText(arrow)
	}
	empty := fb.element("empty")
	empty.UI.SetVisibility(len(fb.entries) == 0)
	empty.InnerLabel().SetText(fb.uiMan.Host.Messages.Label("editor.dialog.noItems", "No matching items"))
	now := time.Now()
	for i, row := range fb.resizeList(fb.entryListElm, len(fb.entries)) {
		item := fb.entries[i]
		path := filepath.Join(fb.currentFolder(), item.name)
		row.SetAttribute("data-path", path)
		if item.symlink {
			row.SetAttribute("data-symlink", "true")
		} else {
			row.RemoveAttribute("data-symlink")
		}
		glyph := "\ue873"
		if item.dir {
			glyph = "\ue2c8"
			row.SetAttribute("data-dir", "true")
		} else {
			row.RemoveAttribute("data-dir")
		}
		row.Children[0].InnerLabel().SetText(glyph)
		row.Children[1].InnerLabel().SetText(item.name)
		stamp := "—"
		if !item.modified.IsZero() {
			today := item.modified.Year() == now.Year() && item.modified.YearDay() == now.YearDay()
			if m := fb.uiMan.Host.Messages; m != nil {
				stamp = item.modified.Format("2006-01-02")
				if today {
					stamp = m.Format("editor.dialog.today", localization.Args{"time": item.modified.Format("15:04")})
				}
			} else if today {
				stamp = item.modified.Format("Today, 3:04 PM")
			} else {
				stamp = item.modified.Format("Jan 2, 2006")
			}
		}
		row.Children[2].InnerLabel().SetText(stamp)
		if selected[path] {
			fb.doc.SetElementClassesWithoutApply(row, "entry", "selected")
			fb.selected = append(fb.selected, row)
		}
	}
	if len(fb.selected) == 0 {
		fb.entryListElm.UIPanel.SetScrollY(0)
	}
	fb.updateSummary()
}

func (fb *FileBrowser) selectQuickAccess(e *document.Element) {
	defer tracing.NewRegion("FileBrowser.selectQuickAccess").End()
	if path := e.Attribute("data-path"); path != "" {
		fb.openFolder(path)
	} else {
		fb.editPath(e)
	}
}

func (fb *FileBrowser) showRecentPath(e *document.Element) {
	hint := fb.element("recentPath")
	hint.InnerLabel().SetText(e.Attribute("data-path"))
	hint.UI.Show()
}

func (fb *FileBrowser) clearRecent(*document.Element) {
	if _, err := recentFolders(func([]string) []string { return []string{} }); err != nil {
		slog.Warn("Cannot clear recent folders", "error", err)
		return
	}
	fb.element("recentPath").UI.Hide()
	fb.doc.RemoveElementWithoutApplyStyles(fb.element("recentFolders"))
	fb.updateNavigation()
	fb.doc.ApplyStyles()
}

func (fb *FileBrowser) upFolder(*document.Element) {
	defer tracing.NewRegion("FileBrowser.upFolder").End()
	f := fb.currentFolder()
	fb.openFolder(filepath.Clean(filepath.Join(f, "../")))
}

func (fb *FileBrowser) back(*document.Element) {
	defer tracing.NewRegion("FileBrowser.back").End()
	if fb.historyIdx <= 0 {
		return
	}
	fb.historyIdx--
	if !fb.openFolder(fb.currentFolder()) {
		fb.historyIdx++
	}
}

func (fb *FileBrowser) forward(*document.Element) {
	defer tracing.NewRegion("FileBrowser.forward").End()
	if fb.historyIdx+1 >= len(fb.history) {
		return
	}
	fb.historyIdx++
	if !fb.openFolder(fb.currentFolder()) {
		fb.historyIdx--
	}
}

func (fb *FileBrowser) reload(*document.Element) {
	defer tracing.NewRegion("FileBrowser.reload").End()
	fb.execReload()
}

func (fb *FileBrowser) execReload() {
	defer tracing.NewRegion("FileBrowser.execReload").End()
	fb.openFolder(fb.currentFolder())
}

func (fb *FileBrowser) newFolder(*document.Element) {
	defer tracing.NewRegion("FileBrowser.newFolder").End()
	fb.typePrefix = ""
	fb.uiMan.DisableUpdate()
	resume := func() {
		fb.uiMan.EnableUpdate()
		fb.uiMan.Host.RunAfterFrames(2, func() { fb.inInputOverlay = false })
	}
	confirm := func(name string) {
		defer resume()
		if name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name {
			fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.invalidFolder", "Invalid folder name"))
			return
		}
		path := filepath.Join(fb.currentFolder(), name)
		err := os.Mkdir(path, os.ModePerm)
		if err != nil {
			slog.Error("failed to create the new folder", "path", path, "error", err)
			fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.cannotCreate", "Cannot create folder"))
			return
		}
		fb.execReload()
		for _, c := range fb.entryListElm.Children[1:] {
			if path == c.Attribute("data-path") {
				fb.selectAndScroll(c)
				break
			}
		}
	}
	fb.inInputOverlay = true
	input_prompt.Show(fb.uiMan.Host, input_prompt.Config{
		Title:       fb.uiMan.Host.Messages.Label("editor.newFolder", "New Folder"),
		Description: fb.uiMan.Host.Messages.Label("editor.dialog.newFolderHelp", "Input the name for the new folder"),
		Placeholder: fb.uiMan.Host.Messages.Label("editor.namePlaceholder", "Name..."),
		Value:       fb.uiMan.Host.Messages.Label("editor.newFolder", "New Folder"),
		ConfirmText: fb.uiMan.Host.Messages.Label("editor.create", "Create"),
		CancelText:  fb.uiMan.Host.Messages.Label("editor.cancel", "Cancel"),
		OnConfirm:   confirm,
		OnCancel:    resume,
	})
}

func (fb *FileBrowser) clearSelection() {
	defer tracing.NewRegion("FileBrowser.clearSelection").End()
	for i := range fb.selected {
		fb.doc.SetElementClassesWithoutApply(fb.selected[i], "entry")
	}
	fb.selected = klib.WipeSlice(fb.selected)
}

func (fb *FileBrowser) addSelection(e *document.Element) {
	fb.doc.SetElementClassesWithoutApply(e, "entry", "selected")
	fb.selected = append(fb.selected, e)
}

func (fb *FileBrowser) selectAndScroll(e *document.Element) {
	fb.clearSelection()
	fb.addSelection(e)
	fb.updateSummary()
	fb.entryListElm.UIPanel.ScrollToChild(e.UI)
}

func (fb *FileBrowser) clickEntry(e *document.Element) {
	defer tracing.NewRegion("FileBrowser.clickEntry").End()
	fb.typePrefix = ""
	kb := &fb.uiMan.Host.Window.Keyboard
	if fb.config.MultiSelect && kb.HasShift() && len(fb.selected) > 0 {
		from := fb.entryListElm.IndexOfChild(e)
		idx := fb.entryListElm.IndexOfChild(fb.selected[len(fb.selected)-1])
		if from == idx {
			return
		}
		if idx < from {
			from, idx = idx, from
		}
		fb.clearSelection()
		for i := from; i <= idx; i++ {
			fb.addSelection(fb.entryListElm.Children[i])
		}
	} else if kb.HasCtrlOrMeta() && slices.Contains(fb.selected, e) {
		idx := slices.Index(fb.selected, e)
		fb.selected = klib.RemoveUnordered(fb.selected, idx)
		fb.doc.SetElementClassesWithoutApply(e, "entry")
	} else {
		if !fb.config.MultiSelect || !kb.HasCtrlOrMeta() {
			fb.clearSelection()
		}
		fb.addSelection(e)
	}
	fb.updateSummary()
}

func (fb *FileBrowser) openEntry(e *document.Element) {
	defer tracing.NewRegion("FileBrowser.openEntry").End()
	path := e.Attribute("data-path")
	if s, err := os.Stat(path); err != nil {
		slog.Error("unknown path has been selected", "path", path, "error", err)
		fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.itemUnavailable", "Item unavailable"))
		return
	} else if s.IsDir() {
		fb.openFolder(path)
		return
	}
	if fb.config.OnlyFolders {
		return
	}
	fb.confirmSelection(e)
}

func (fb *FileBrowser) confirmSelection(*document.Element) {
	defer tracing.NewRegion("FileBrowser.confirmSelection").End()
	if fb.element("confirm").UI.IsDisabled() {
		return
	}
	paths := make([]string, 0, len(fb.selected))
	for _, row := range fb.selected {
		p := row.Attribute("data-path")
		if fb.config.OnlyFiles || row.HasAttribute("data-symlink") {
			s, err := os.Stat(p)
			if err != nil || s.IsDir() != row.HasAttribute("data-dir") {
				fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.itemChanged", "Item changed or unavailable"))
				return
			}
			if fb.config.OnlyFiles && s.IsDir() {
				continue
			}
		}
		paths = append(paths, p)
	}
	if fb.config.OnConfirm == nil {
		slog.Error("the OnConfirm call has not been set, nothing to do")
		return
	}
	if len(paths) == 0 && fb.config.OnlyFolders {
		folder := fb.currentFolder()
		if s, err := os.Stat(folder); err != nil || !s.IsDir() {
			fb.showError(fb.uiMan.Host.Messages.Label("editor.dialog.folderUnavailable", "Folder unavailable"))
			return
		}
		paths = append(paths, folder)
	}
	if len(paths) == 0 {
		return
	}
	fb.Close()
	fb.config.OnConfirm(paths)
}

func (fb *FileBrowser) cancel(*document.Element) {
	defer tracing.NewRegion("FileBrowser.cancel").End()
	fb.Close()
	if fb.config.OnCancel != nil {
		fb.config.OnCancel()
	}
}

func (fb *FileBrowser) updateSummary() {
	label, value, action := fb.uiMan.Host.Messages.Label("editor.selection", "Selection"), fb.uiMan.Host.Messages.Label("editor.none", "None"), fb.uiMan.Host.Messages.Label("editor.select", "Select")
	count := 0
	for _, elm := range fb.selected {
		if fb.config.OnlyFiles && elm.HasAttribute("data-dir") {
			continue
		}
		count++
		value = filepath.Base(elm.Attribute("data-path"))
	}
	if fb.config.OnlyFolders {
		action = fb.uiMan.Host.Messages.Label("editor.dialog.selectFolder", "Select folder")
		label = fb.uiMan.Host.Messages.Label("editor.dialog.selectedFolder", "Selected folder")
		if count == 0 {
			label = fb.uiMan.Host.Messages.Label("editor.dialog.currentFolder", "Current folder")
			value = folderName(fb.currentFolder())
		}
	} else if fb.config.OnlyFiles {
		label = fb.uiMan.Host.Messages.Label("editor.file", "File")
		action = fb.uiMan.Host.Messages.Label("editor.dialog.openFile", "Open file")
	}
	if count > 1 {
		label = fb.uiMan.Host.Messages.Label("editor.selection", "Selection")
		m := fb.uiMan.Host.Messages
		switch {
		case fb.config.OnlyFiles:
			action = fb.uiMan.Host.Messages.Label("editor.dialog.openFiles", "Open files")
			if m != nil {
				value = m.Plural("editor.dialog.files", count, nil)
			} else {
				value = fmt.Sprintf("%d files", count)
			}
		case fb.config.OnlyFolders:
			action = fb.uiMan.Host.Messages.Label("editor.dialog.selectFolders", "Select folders")
			if m != nil {
				value = m.Plural("editor.dialog.folders", count, nil)
			} else {
				value = fmt.Sprintf("%d folders", count)
			}
		default:
			if m != nil {
				value = m.Plural("editor.dialog.items", count, nil)
			} else {
				value = fmt.Sprintf("%d items", count)
			}
		}
	}
	fb.element("summaryLabel").InnerLabel().SetText(label)
	fb.element("summaryValue").InnerLabel().SetText(value)
	confirm := fb.element("confirm")
	confirm.InnerLabel().SetText(action)
	fb.doc.SetElementDisabled(confirm, count == 0 && !fb.config.OnlyFolders)
}

func (fb *FileBrowser) editPath(*document.Element) {
	fb.typePrefix = ""
	fb.editingPath = true
	fb.element("address").UI.Hide()
	fb.element("refresh").UI.Hide()
	fb.filePath.UI.Show()
	input := fb.filePath.UI.ToInput()
	input.SetTextWithoutEvent(fb.currentFolder())
	input.Focus()
	input.SelectAll()
}

func (fb *FileBrowser) finishEditing(*document.Element) {
	fb.editingPath = false
	fb.filePath.UI.Hide()
	fb.element("address").UI.Show()
	fb.element("refresh").UI.Show()
}

func (fb *FileBrowser) setPath(*document.Element) {
	input := fb.filePath.UI.ToInput()
	if input.IsFocused() && fb.editingPath {
		fb.openFolder(input.Text())
		input.RemoveFocus()
	}
}
