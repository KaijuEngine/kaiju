//go:build editor

package integration_testing

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"runtime"
	"strings"
	"time"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["settings-inputs"] = testSettingsInputs
	tests["settings-tooltips"] = testSettingsTooltips
}

func testSettingsTooltips(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	w := new(settings_workspace.SettingsWorkspace)
	if err := w.Initialize(ed); err != nil {
		panic(err)
	}
	w.Open()
	host.Updater.AddUpdate(func(float64) { w.Update(.05) })
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok || !e.UI.IsActive() {
			panic("missing Settings element " + id)
		}
		return e
	}
	if err := os.MkdirAll(".cache/settings", 0755); err != nil {
		panic(err)
	}
	check := func(path string) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, path); err != nil {
			panic(err)
		}
		win := host.Window
		if _, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20))); width == 0 {
			panic("missing Settings tooltip in " + path)
		}
	}
	host.RunAfterFrames(10, func() { get("navEditor").UI.ExecuteEvent(ui.EventTypeClick) })
	host.RunAfterFrames(16, func() { moveToPaintedCenter(host, get("RefreshRate").UI) })
	doc := w.Doc
	host.RunAfterFrames(30, func() {
		check(".cache/settings/tooltip.png")
		row := get("RefreshRate")
		for row != nil && !row.HasClass("settingRow") {
			row = row.Parent.Value()
		}
		if text := get("helpText").InnerLabel().Text(); row == nil || text == "" || text != row.Attribute("title") {
			panic("Settings footer and tooltip disagree")
		}
		get("navPlugins").UI.ExecuteEvent(ui.EventTypeClick)
		w.RequestReload()
	})
	host.RunAfterFrames(38, func() {
		if doc == w.Doc {
			panic("expected a new Settings document")
		}
		moveToPaintedCenter(host, get("projectLua").UI)
	})
	host.RunAfterFrames(52, func() {
		check(".cache/settings/plugin-tooltip.png")
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}

type settingsExtensionEditor struct {
	*workspaceTestEditor
	reloads int
}

func (ed *settingsExtensionEditor) LuaExtensions() ([]editor_plugin.LuaExtension, string) {
	return []editor_plugin.LuaExtension{{
		ID: "org.example.stairs", Name: "Stair Generator", Version: "1.0.0",
		Description: "Create stairs from blocks.", Path: ed.projectDir, Enabled: true,
	}}, ""
}

func (ed *settingsExtensionEditor) ReloadLuaExtensions() { ed.reloads++ }

func testSettingsInputs(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.actions = editor_action.NewService()
	err = ed.actions.Register(editor_action.Definition{ID: "stage.save", Label: "Save stage", Visible: true}, func(editor_action.Context, editor_action.Request) editor_action.Result { return editor_action.Result{} }, nil)
	if err != nil {
		panic(err)
	}
	ed.project.Settings.Name = "Mesh Test"
	ed.project.Settings.Android.RootProjectName = "MeshTest"

	ed.project.Settings.EntryPointStage = "af705082-bce6-4efa-aa5e-f4588f537933"
	ed.cache.IndexCachedContent(content_database.CachedContent{Config: content_database.ContentConfig{ID: ed.project.Settings.EntryPointStage, Type: "Stage", Name: "Main.stage"}})
	ed.settings.BatteryRefreshRate = 30
	ed.settings.ShowFirstTimePopups = true
	ed.settings.ShowGrid = true
	ed.settings.UseBatteryRefreshRate = true
	ed.settings.MCP.Port = editor_settings.DefaultMCPPort
	ed.settings.MCP.APIKey = "sample-test-key"
	for _, id := range []string{"stage", "content", "vfx", "settings"} {
		ed.settings.Workspaces = append(ed.settings.Workspaces, editor_settings.WorkspaceConfig{ID: id, Enabled: true})
	}
	w := new(settings_workspace.SettingsWorkspace)
	extensions := &settingsExtensionEditor{workspaceTestEditor: ed}
	if err := w.Initialize(extensions); err != nil {
		panic(err)
	}
	// A prompt in Stage can set the preference after Settings was initialized.
	ed.settings.StagePreview = editor_settings.StagePreviewFaster
	w.Open()
	updateID := host.Updater.AddUpdate(w.Update)
	doc := w.Doc
	element := func(id string) *document.Element {
		elm, ok := doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return elm
	}
	element("Display.Aspect").UI.ToInput().SetText("16:9")
	element("Display.Startup").UI.ToInput().SetText("1280x720")
	element("Display.Locked").UI.ExecuteEvent(ui.EventTypeClick)
	element("PreviewPresets").UI.ToInput().SetText("Phone=9:20")
	host.RunAfterFrames(8, func() {
		if cfg := ed.project.Settings.Display; cfg.Aspect != "16:9" || !cfg.Locked || cfg.Startup != "1280x720" || ed.project.Settings.PreviewPresets != "Phone=9:20" {
			panic(fmt.Sprintf("invalid display controls %+v", cfg))
		}
	})
	stage := element("EntryPointStage").UI.ToSelect()
	renderer := element("Renderer").UI.ToSelect()
	if renderer.Name() != "Vulkan" || renderer.Value() != "vulkan" {
		panic("new projects should show Vulkan")
	}
	renderer.PickOption(1)
	if renderer.Name() != "D3D12" || ed.project.Settings.Renderer != "d3d12" {
		panic("renderer selector did not update the game renderer")
	}
	destination := element("CrashReporting.Destination").UI.ToSelect()
	for i, value := range []string{"", "github", "https", ""} {
		destination.PickOption(i % 3)
		if destination.Value() != value || ed.project.Settings.CrashReporting.Destination != value {
			panic("crash reporting selector did not update project settings")
		}
	}
	name, empty := element("Name").UI.ToInput(), element("ArchiveEncryptionKey").UI.ToInput()
	// Compare identical glyphs in the value and placeholder.
	empty.SetPlaceholder(ed.project.Settings.Name)
	// New Project also focuses its first field before CSS layout has run.
	initialFocus := element("Android.ApplicationId").UI.ToInput()
	initialFocus.Focus()

	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_settings_inputs.png"); err != nil {
			panic(err)
		}
		for _, input := range []*ui.Input{name, empty} {
			field := elementBoundsRectangle(host, img.Bounds(), input.Base())
			var ink image.Rectangle
			for y := field.Min.Y; y < field.Max.Y; y++ {
				for x := field.Min.X; x < field.Max.X-int(input.Base().Layout().Padding().Right()); x++ {
					c := img.RGBAAt(x, y)
					if min(c.R, c.G, c.B) > 100 {
						ink = ink.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			layout := input.Base().Layout()
			left := ink.Min.X - field.Min.X
			wantLeft := int(layout.Border().Left() + layout.Padding().Left())
			top, bottom := ink.Min.Y-field.Min.Y, field.Max.Y-ink.Max.Y
			if ink.Empty() || left < wantLeft-1 || left > wantLeft+3 || top < bottom-3 || top > bottom+3 {
				panic(fmt.Errorf("input text %v in field %v: left inset %d (expected %d), top/bottom gaps %d/%d", ink, field, left, wantLeft, top, bottom))
			}
		}
		if initialFocus.Cursor().Base().Layout().Offset().X() != initialFocus.Base().Layout().Padding().Left() {
			panic("the initially focused field did not position its caret at the text inset")
		}
		empty.SetPlaceholder("No key set")
		initialFocus.SetText("com.example.meshtest")
		name.Focus()
		name.SetCursorOffset(0)
	})
	host.RunAfterFrames(16, func() {
		layout := name.Base().Layout()
		caret := name.Cursor().Base().Layout()
		if caret.Offset().X() != layout.Padding().Left() ||
			name.Label().Base().Layout().Offset().X() != caret.Offset().X() {
			panic("the initial caret and text have different left insets")
		}
		text := strings.Repeat("M", 160)
		name.SetText(text)
		name.SetCursorOffset(len(text))
	})
	host.RunAfterFrames(20, func() {
		layout := name.Base().Layout()
		caret := name.Cursor().Base().Layout()
		right := caret.Offset().X() + caret.PixelSize().Width()
		want := layout.Padding().Left() + layout.ContentSize().Width()
		if right < want-1 || right > want+1 || name.Label().Base().Layout().Offset().X() >= 0 {
			panic(fmt.Errorf("long value did not scroll to the caret at the content edge: got %g, want %g", right, want))
		}
		name.RemoveFocus()
		name.SetText("Mesh Test")
	})
	// Move the pointer between rows so this exercises hover as well as selection.
	clickNav := func(frame int, id string) {
		// Keep the synthetic pointer on the row throughout the click, even
		// if a native mouse move arrives between the press and release.
		var center image.Point
		for i := range 5 {
			host.RunAfterFrames(frame+i, func() {
				win := host.Window
				if i == 0 {
					bounds := elementBoundsRectangle(host, image.Rect(0, 0, win.Width(), win.Height()), element(id).UI)
					center = bounds.Min.Add(bounds.Max).Div(2)
				}
				win.Mouse.SetPosition(float32(center.X), float32(center.Y), float32(win.Width()), float32(win.Height()))
				switch i {
				case 2:
					host.Window.Mouse.SetDown(hid.MouseButtonLeft)
				case 4:
					host.Window.Mouse.SetUp(hid.MouseButtonLeft)
				}
			})
		}
		host.RunAfterFrames(frame+6, func() {
			if !element(id).HasClass("selected") {
				panic(id + " was not selected")
			}
		})
	}
	clickNav(20, "navEditor")
	host.RunAfterFrames(23, func() {
		preview := element("StagePreview").UI.ToSelect()
		if preview.Name() != "Faster" {
			panic("Stage preview choice missing from Settings")
		}
		for i, want := range []string{editor_settings.StagePreviewAsk, editor_settings.StagePreviewStandard, editor_settings.StagePreviewFaster, editor_settings.StagePreviewAsk} {
			preview.PickOption(i % 3)
			if ed.settings.StagePreview != want {
				panic("Stage preview preference did not follow picker")
			}
		}
		picker := element("TouchpadMode").UI.ToSelect()
		if picker.Name() != "Automatic" {
			panic("wrong initial touchpad mode")
		}
		for i, want := range []string{"touchpad", "mouse", ""} {
			picker.PickOption((i + 1) % 3)
			if ed.settings.TouchpadMode != want {
				panic("touchpad preference did not follow picker")
			}
		}
	})
	snapshot := func(file string) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_settings_"+file+".png"); err != nil {
			panic(err)
		}
	}
	host.RunAfterFrames(30, func() {
		snapshot("editor")
		if !element("RefreshRate").UI.IsActive() {
			panic("mouse click on Editor did not switch settings")
		}
		element("UseBatteryRefreshRate").UI.ExecuteEvent(ui.EventTypeClick)
		element("displayHeader").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(36, func() {
		if ed.settings.UseBatteryRefreshRate || !element("BatteryRefreshRate").UI.IsDisabled() {
			panic("battery toggle did not disable frame rate input")
		}
		if element("RefreshRate").UI.IsActive() {
			panic("display group did not collapse")
		}
		element("apiLink").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(45, func() {
		snapshot("api")
		if element("settingsScroll").UIPanel.ScrollY() <= 0 {
			panic("subsection link did not scroll")
		}
		if strings.Contains(element("MCP.APIKey").UI.ToInput().Label().Text(), ed.settings.MCP.APIKey) {
			panic("API key was visible by default")
		}
		modifier := hid.KeyboardKeyLeftCtrl
		if runtime.GOOS == "darwin" {
			modifier = hid.KeyboardKeyLeftMeta
		}
		host.Window.Keyboard.SetKeyDown(modifier)
		host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyF)
		host.RunAfterFrames(2, func() {
			host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyF)
			host.Window.Keyboard.SetKeyUp(modifier)
			search := element("settingsSearch").UI.ToInput()
			if !search.IsFocused() {
				panic("find shortcut did not focus search")
			}
			search.SetText("fly")
		})
	})
	host.RunAfterFrames(54, func() {
		snapshot("search")
		if !element("EditorCamera.FlySpeed").UI.IsActive() || element("Name").UI.IsActive() {
			panic("incorrect settings search results")
		}
		element("EditorCamera.FlySpeed").UI.ToInput().SetText("15")
		element("settingsSearch").UI.ToInput().SetText("no-match")
	})
	host.RunAfterFrames(58, func() {
		if ed.settings.EditorCamera.FlySpeed != 15 || !element("noResults").UI.IsActive() {
			panic("search failed to edit a setting or show the empty state")
		}
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(61, func() {
		if element("noResults").UI.IsActive() || !element("EditorCamera.FlySpeed").UI.IsActive() || element("RefreshRate").UI.IsActive() {
			panic("Escape did not restore the filtered page and collapsed groups")
		}
	})
	clickNav(62, "navWorkspaces")
	host.RunAfterFrames(69, func() { snapshot("workspaces") })
	clickNav(70, "navShortcuts")
	host.RunAfterFrames(77, func() { snapshot("shortcuts") })
	clickNav(78, "navPlugins")
	host.RunAfterFrames(85, func() {
		snapshot("plugins")
		check := element("luaExtension0").UI
		scope := element("projectLua").UI
		if !check.IsActive() || !check.ToCheckbox().IsChecked() || !element("luaPluginUrl").UI.IsActive() ||
			!scope.IsActive() || scope.ToCheckbox().IsChecked() {
			panic("missing Lua installation controls")
		}
		check.ExecuteEvent(ui.EventTypeChange)
		check.ExecuteEvent(ui.EventTypeChange)
		if extensions.reloads != 2 {
			panic("toggling a Lua extension did not request a reload")
		}
	})
	clickNav(86, "navWorkspaces")
	host.RunAfterFrames(93, func() {
		snapshot("sidebar")
		for _, id := range []string{"navEditor", "navShortcuts", "navPlugins"} {
			if color := element(id).UIPanel.Color(); color.A() != 0 {
				panic(fmt.Errorf("%s retained a hover background %s after deselection", id, color.Hex()))
			}
		}
		element("navProject").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(101, func() {
		snapshot("project")
		if name.Label().Base().Layout().Offset().X() != name.Base().Layout().Padding().Left() {
			panic("replacing a scrolled value after blur left the new text outside the field")
		}
		if stage.Name() != "Main.stage" || stage.Value() != ed.project.Settings.EntryPointStage {
			panic("stage was not resolved from its ID")
		}
		stage.Base().ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(109, func() {
		if !stage.IsOpen() {
			panic("stage list did not open")
		}
		snapshot("stages")
		id := stage.Value()
		stage.PickOption(0)
		if ed.project.Settings.EntryPointStage != "" {
			panic("stage selection was not cleared")
		}
		stage.PickOption(1)
		if ed.project.Settings.EntryPointStage != id {
			panic("stage picker did not store its ID")
		}
		host.Window.SetSize(620, 660)
	})
	// The native resize can lag behind the frame counter in uncapped builds.
	// Verify the rendered size before accepting the narrow layout screenshot.
	var finish, checkNarrow func()
	var resizeDeadline time.Time
	finish = func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if img.Bounds().Size() != image.Pt(620, 660) {
			if time.Now().After(resizeDeadline) {
				panic(fmt.Errorf("settings resize timed out at %v", img.Bounds().Size()))
			}
			host.RunAfterFrames(5, finish)
			return
		}
		// Native window resizing can reposition the pointer over any field.
		// Exercise stage help, then move off the scrollport before capture.
		moveToPaintedCenter(host, stage.Base())
		host.RunAfterFrames(3, func() {
			host.Window.Mouse.SetPosition(2, 2, 620, 660)
		})
		host.RunAfterFrames(7, checkNarrow)
	}
	checkNarrow = func() {
		snapshot("narrow")
		if ed.project.Settings.Android.ApplicationId != "com.example.meshtest" {
			panic("nested project setting did not update")
		}
		w.Close()
		var saved project.Settings
		data, err := os.ReadFile(ed.ProjectFileSystem().FullPath(project_file_system.ProjectConfigFile))
		if err != nil {
			panic(err)
		}
		if err = json.Unmarshal(data, &saved); err != nil || saved != ed.project.Settings {
			panic("project settings did not round trip")
		}
		w.RequestReload()
		w.Open()
		doc = w.Doc
		if element("Display.Aspect").UI.ToInput().Text() != "16:9" || element("PreviewPresets").UI.ToInput().Text() != "Phone=9:20" || !saved.Display.Locked {
			panic("display settings changed on reopen")
		}
		renderer = element("Renderer").UI.ToSelect()
		if renderer.Value() != "d3d12" || saved.Renderer != "d3d12" {
			panic("renderer changed on reopen")
		}
		renderer.PickOption(0)
		if ed.project.Settings.Renderer != "vulkan" {
			panic("could not switch back to Vulkan")
		}
		stage = element("EntryPointStage").UI.ToSelect()
		if stage.Value() != ed.project.Settings.EntryPointStage {
			panic("stage changed on reopen")
		}
		element("navPlugins").UI.ExecuteEvent(ui.EventTypeClick)
		element("luaPluginUrl").UI.ToInput().SetTextWithoutEvent("https://github.com/org/test")
		element("projectLua").UI.ToCheckbox().SetCheckedWithoutEvent(true)
		w.RequestReload()
		host.RunAfterFrames(6, func() {
			if w.Doc == doc {
				panic("extension list did not reload")
			}
			doc = w.Doc
			if !element("luaExtension0").UI.IsActive() || element("luaPluginUrl").UI.ToInput().Text() != "https://github.com/org/test" ||
				!element("projectLua").UI.ToCheckbox().IsChecked() {
				panic("extension reload did not preserve plugin page, URL and project scope")
			}
			host.Updater.RemoveUpdate(&updateID)
			ed.cleanup()
			os.Exit(0)
		})
	}
	host.RunAfterFrames(129, func() {
		resizeDeadline = time.Now().Add(5 * time.Second)
		finish()
	})
}
