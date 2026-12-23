//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() {
	tests["file-browser"] = testFileBrowser
	tests["file-browser-symlinks"] = testFileBrowserSymlinks
}

func testFileBrowserSymlinks(host *engine.Host) {
	cleanup := isolateEditorSettings()
	root, err := os.MkdirTemp("", "kaiju-browser-links-*")
	if err != nil {
		panic(err)
	}
	textures := filepath.Join(root, "Textures")
	alias := filepath.Join(root, "Art")
	if err := os.Mkdir(textures, 0700); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(textures, "sprite.png"), nil, 0600); err != nil {
		panic(err)
	}
	if err := os.Symlink("Textures", alias); err != nil {
		panic(err)
	}
	if err := os.Symlink(filepath.Join("Art", "sprite.png"), filepath.Join(root, "Character.png")); err != nil {
		panic(err)
	}
	var selected []string
	var doc *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	_, err = file_browser.Show(host, file_browser.Config{
		OnlyFiles: true, StartingPath: root, ExtFilter: []string{"png"},
		OnConfirm: func(paths []string) { selected = paths },
	})
	markup.InspectDocument = previous
	if err != nil {
		panic(err)
	}
	list, _ := doc.GetElementById("entryList")
	kb := &host.Window.Keyboard
	host.RunAfterFrames(10, func() {
		takeScreenshotToFile(host, "integration_test_file_browser_symlinks.png")
		rows := list.Children[1:]
		if len(rows) != 3 || rows[0].Attribute("data-path") != alias || !rows[0].HasAttribute("data-dir") ||
			rows[0].Generated[1] == nil || rows[1].Generated[1] != nil || rows[2].Generated[1] == nil {
			panic("expected shortcut badges on Art and Character.png only")
		}
		kb.SetKeyDownUp(hid.KeyboardKeyA)
	})
	host.RunAfterFrames(13, func() { kb.SetKeyDown(hid.KeyboardKeyEnter) })
	host.RunAfterFrames(15, func() { kb.SetKeyUp(hid.KeyboardKeyEnter) })
	host.RunAfterFrames(23, func() {
		rows := list.Children[1:]
		if len(rows) != 1 || rows[0].Generated[1] != nil || rows[0].HasAttribute("data-symlink") {
			panic("ordinary file inherited a shortcut badge")
		}
		kb.SetKeyDownUp(hid.KeyboardKeyS)
	})
	host.RunAfterFrames(27, func() { kb.SetKeyDown(hid.KeyboardKeyEnter) })
	host.RunAfterFrames(30, func() {
		if !slices.Equal(selected, []string{filepath.Join(alias, "sprite.png")}) {
			panic(fmt.Errorf("expected selection through folder link, got %v", selected))
		}
		os.RemoveAll(root)
		cleanup()
		os.Exit(0)
	})
}

func testFileBrowser(host *engine.Host) {
	cleanup := isolateEditorSettings()
	start := filepath.Join("src", "editor", "editor_overlay", "file_browser")
	var selected []string
	var doc *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	_, err := file_browser.Show(host, file_browser.Config{
		OnlyFolders:  true,
		StartingPath: start,
		OnConfirm:    func(paths []string) { selected = paths },
	})
	if err != nil {
		panic(err)
	}

	win := host.Window
	scale := host.UIScale()
	hasSystem := filesystem.DialogAvailable(filesystem.DialogOptions{Mode: filesystem.DialogOpenFolder})
	element := func(name string) *document.Element {
		if el, ok := doc.GetElementById(name); ok {
			return el
		}
		return doc.GetElementsByClass(name)[0]
	}
	row := func(index int) *document.Element {
		// The hidden template precedes the live rows.
		return element("entryList").Children[index+1]
	}
	bounds := func(el *document.Element) image.Rectangle {
		model := el.UI.PaintModel()
		size := el.UI.Layout().PixelSize()
		center := image.Pt(win.Width()/2+int(model[12]), win.Height()/2-int(model[13]))
		half := image.Pt(int(size.X()/2), int(size.Y()/2))
		return image.Rectangle{Min: center.Sub(half), Max: center.Add(half)}
	}
	highlighted := func(img *image.RGBA, index int) bool {
		region := bounds(row(index))
		center := region.Min.Add(region.Max).Div(2)
		p := img.RGBAAt(center.X, center.Y)
		want := editor_theme.Selected.AsColor8()
		return p.R == want[0] && p.G == want[1] && p.B == want[2]
	}
	click := func(frame int, name string, index int) {
		host.RunAfterFrames(frame, func() {
			target := element(name)
			if name == "entryList" {
				target = row(index)
			}
			moveToPaintedCenter(host, target.UI)
		})
		host.RunAfterFrames(frame+3, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+5, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	click(10, "up", 0)
	click(21, "entryList", 0)
	click(34, "confirm", 0)
	host.RunAfterFrames(36, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_file_browser.png"); err != nil {
			panic(err)
		}
		if hasSystem && !stageTrayHasInk(img, bounds(element("systemBrowser").Children[1])) {
			panic("missing system browser caption in header")
		}
		for _, key := range []string{"back", "forward", "up", "refresh", "newFolder"} {
			icon := element(key)
			if key == "newFolder" {
				icon = icon.Children[0]
			}
			region := bounds(icon)
			center := region.Min.Add(region.Max).Div(2)
			x, y, r := center.X, center.Y, int(10*scale)
			// The center band must intersect the icon, including for square icon fonts.
			if !stageTrayHasInk(img, image.Rect(x-r, y-int(2*scale), x+r, y+int(2*scale))) {
				panic(fmt.Errorf("missing file browser toolbar icon %s at %d,%d", key, x, y))
			}
		}
		// A single click must leave the folder highlighted, even when the
		// first click arrives within the double-click interval after launch.
		if !highlighted(img, 0) {
			panic("first folder was not highlighted after a single click")
		}
		if !stageTrayHasInk(img, bounds(row(0).Children[1])) {
			panic("selected folder name missing")
		}
	})
	var recent string
	host.RunAfterFrames(45, func() {
		if len(selected) != 1 || filepath.Dir(selected[0]) != filepath.Dir(start) || selected[0] == start {
			panic(fmt.Errorf("expected a sibling folder after navigating up and selecting the first row, got %v", selected))
		}
		recent, err = filepath.Abs(selected[0])
		if err != nil {
			panic(err)
		}
		selected = nil
		start, err = filepath.Abs(filepath.Join("src", "editor", "editor_embedded_content", "editor_content", "editor", "ui", "overlay"))
		if err != nil {
			panic(err)
		}
		_, err = file_browser.Show(host, file_browser.Config{
			OnlyFiles: true, MultiSelect: true, StartingPath: start, ExtFilter: []string{".html"},
			OnConfirm: func(paths []string) { selected = paths },
		})
		if err != nil {
			panic(err)
		}
	})
	click(56, "entryList", 0)
	host.RunAfterFrames(65, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift) })
	click(67, "entryList", 1)
	host.RunAfterFrames(75, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift) })
	click(78, "byDate", 0)
	var beforeSort [2]string
	host.RunAfterFrames(80, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if !element("summaryValue").InnerLabel().IsSelectable() {
			panic("file selection summary should be copyable")
		}
		list := element("recentFolders")
		if len(list.Children) != 2 || list.Children[1].Attribute("data-path") != recent ||
			!stageTrayHasInk(img, bounds(list.Children[1].Children[1])) {
			panic("missing recent folder after folder selection")
		}
		for i := range beforeSort {
			if !highlighted(img, i) {
				panic("shift selection should highlight both files")
			}
			// The set of editor templates changes as overlays are added.
			beforeSort[i] = row(i).Attribute("data-path")
		}
		if err := writeScreenshotImage(img, "integration_test_file_picker.png"); err != nil {
			panic(err)
		}
	})
	click(92, "confirm", 0)
	host.RunAfterFrames(105, func() {
		if len(selected) != 2 || !slices.Contains(selected, beforeSort[0]) || !slices.Contains(selected, beforeSort[1]) {
			panic(fmt.Errorf("sorting changed the selected files: %v", selected))
		}
		selected = nil
		_, err = file_browser.Show(host, file_browser.Config{
			OnlyFolders: true, MultiSelect: true, StartingPath: start,
			OnConfirm: func(paths []string) { selected = paths },
		})
		if err != nil {
			panic(err)
		}
	})
	// Exercise a complete shortcut in one frame and enter a relative path.
	editPath := func() {
		modifier := hid.KeyboardKeyLeftCtrl
		if runtime.GOOS == "darwin" {
			modifier = hid.KeyboardKeyLeftMeta
		}
		win.Keyboard.SetKeyDown(modifier)
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyL)
		win.Keyboard.SetKeyUp(modifier)
	}
	host.RunAfterFrames(107, editPath)
	host.RunAfterFrames(111, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(113, func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape) })
	host.RunAfterFrames(116, editPath)
	host.RunAfterFrames(121, func() {
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyS, hid.KeyboardKeyR, hid.KeyboardKeyC} {
			win.Keyboard.SetKeyDownUp(key)
		}
	})
	host.RunAfterFrames(124, func() { win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter) })
	host.RunAfterFrames(128, func() {
		if got := element("summaryValue").InnerLabel().Text(); got != "src" {
			panic(fmt.Errorf("expected src after path entry, got %q", got))
		}
		// Refine "engine" to "engine_". Shift must type the underscore
		// without extending the selection across both folders.
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyE, hid.KeyboardKeyN, hid.KeyboardKeyG, hid.KeyboardKeyI, hid.KeyboardKeyN, hid.KeyboardKeyE} {
			win.Keyboard.SetKeyDownUp(key)
		}
		if got := element("summaryValue").InnerLabel().Text(); got != "engine" {
			panic(fmt.Errorf("expected engine to be selected, got %q", got))
		}
		win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyMinus)
		win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
		if got := element("summaryValue").InnerLabel().Text(); got != "engine_entity_data" {
			panic(fmt.Errorf("expected only engine_entity_data to be selected, got %q", got))
		}
	})
	host.RunAfterFrames(132, func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyEnter) })
	host.RunAfterFrames(133, func() {
		win.Keyboard.SetKeyUp(hid.KeyboardKeyEnter)
		if got := element("summaryLabel").InnerLabel().Text(); got != "Current folder" {
			panic(fmt.Errorf("expected Enter to open the selected folder, got %q", got))
		}
	})
	click(135, "confirm", 0)
	host.RunAfterFrames(147, func() {
		if !slices.Equal(selected, []string{filepath.Join("src", "engine_entity_data")}) {
			panic(fmt.Errorf("expected Enter to open the typed folder, got %v", selected))
		}
		if !hasSystem {
			cleanup()
			os.Exit(0)
		}
		win.SetSize(int(640*scale), int(620*scale))
		_, err = file_browser.Show(host, file_browser.Config{OnlyFolders: true, StartingPath: start, OnConfirm: func([]string) {}})
		markup.InspectDocument = previous
		if err != nil {
			panic(err)
		}
	})
	checkCompact := func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_file_browser_narrow.png"); err != nil {
			panic(err)
		}
		system := element("systemBrowser")
		if !stageTrayHasInk(img, bounds(system.Children[0])) {
			panic("missing compact system browser icon")
		}
		if system.Children[1].UI.IsActive() {
			panic("unexpected compact browser caption")
		}
		moveToPaintedCenter(host, system.UI)
		host.RunAfterFrames(8, func() {
			hover, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err := writeScreenshotImage(hover, "integration_test_file_browser_hint.png"); err != nil {
				panic(err)
			}
			if !stageTrayHasInk(hover, bounds(element("systemHint"))) {
				panic("missing compact browser tooltip")
			}
			list := element("recentFolders")
			if len(list.Children) != 4 || list.Children[2].Attribute("data-path") != start {
				panic("file selection should add its parent folder once")
			}
			moveToPaintedCenter(host, list.Children[1].UI)
			host.RunAfterFrames(8, func() {
				img, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				if err := writeScreenshotImage(img, "integration_test_file_browser_recent.png"); err != nil {
					panic(err)
				}
				hint := element("recentPath")
				if hint.InnerLabel().Text() != list.Children[1].Attribute("data-path") || !stageTrayHasInk(img, bounds(hint)) {
					panic("missing recent folder path on hover")
				}
				win.Mouse.SetDown(hid.MouseButtonLeft)
				host.RunAfterFrames(2, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
				host.RunAfterFrames(6, func() {
					if element("summaryValue").InnerLabel().Text() != "engine_entity_data" {
						panic("recent folder did not open")
					}
				})
				click(8, "clearRecent", 0)
				host.RunAfterFrames(18, func() {
					if _, ok := doc.GetElementById("recentFolders"); ok {
						panic("recent folders still visible after clearing")
					}
					cleanup()
					os.Exit(0)
				})
			})
		})
	}
	host.RunAfterFrames(168, func() {
		host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
			host.RunAfterFrames(5, checkCompact)
		})
	})
}
