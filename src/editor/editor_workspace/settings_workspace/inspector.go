package settings_workspace

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type inspectorPage struct {
	ID     string
	Groups []inspectorGroup
}

type inspectorGroup struct {
	ID, Title string
	Fields    []inspectorField
}

type inspectorField struct {
	Path, Label, Help string
	Value             any
	Unit              string
}

func (f inspectorField) Kind() string {
	switch f.Path {
	case "UIScalePercent":
		return "uiScale"
	case "EntryPointStage":
		return "stage"
	case "Language", "Renderer", "EditorRenderer", "CrashReporting.Destination", "TouchpadMode", "StagePreview":
		return "select"
	case "ArchiveEncryptionKey", "MCP.APIKey":
		return "password"
	}
	switch f.Value.(type) {
	case bool:
		return "checkbox"
	case string:
		return "text"
	default:
		return "number"
	}
}

// Keep the inspector order independent of serialization order. Bind to the
// loaded values, including explicit false and zero settings.
func projectGroups(p *project.Settings) []inspectorGroup {
	return []inspectorGroup{
		{"general", "General", []inspectorField{
			{"Name", "Project name", "Sets the project name shown in the editor and the game title generated for builds.", p.Name, ""},
			{"EntryPointStage", "Entry point stage", "Chooses the stage the game loads at startup. Select None to clear the entry point.", p.EntryPointStage, ""},
			{"Renderer", "Renderer", "Chooses Vulkan or D3D12 for Play and game builds on Windows x64. Other platforms use Vulkan. Rebuild to apply. The editor keeps its own renderer.", p.Renderer, ""},
			{"ArchiveEncryptionKey", "Archive encryption key", "Obfuscates asset data in game.dat with a key included in the built game. Leave blank to skip obfuscation.", p.ArchiveEncryptionKey, ""},
			{"MaterialQuality", "Material quality", "Packages approved material alternatives for Desktop, Handheld or Mobile. Leave blank to ship the original materials.", p.MaterialQuality, ""},
			{"KeepAssets", "Always package", "Comma-separated content paths, IDs or stock names selected at runtime. Use * within a folder, e.g. Music/*.wav, OpenSans-*.bin. Dependencies are included.", p.KeepAssets, ""},
			{"WebChunkSizeMB", "Web archive chunk size", "Maximum size of each downloadable content file in web builds. Defaults to 64 MB.", p.EffectiveWebChunkSizeMB(), "MB"},
		}},
		{"sprites2d", "2D", []inspectorField{
			{"PixelsPerUnit", "Pixels per unit", "Source pixels in one world unit. Textures can override this value. Rebuild to update packaged games.", p.PixelsPerUnit, ""},
		}},
		{"gameDisplay", "Display", []inspectorField{
			{"Display.Aspect", "PC aspect ratio", "Optional width:height, e.g. 16:9. Without a startup size, fit within 80% of the desktop.", p.Display.Aspect, ""},
			{"Display.Locked", "Lock aspect ratio", "Constrain window resizing and center the game with black bars when needed. Mobile always adapts.", p.Display.Locked, ""},
			{"Display.Startup", "Startup size", "Optional client width x height in pixels, e.g. 1600x900. Game code can override this.", p.Display.Startup, ""},
			{"Display.Resolutions", "Resolutions", "Comma-separated sizes, e.g. 1280x720, 1600x900. Fullscreen sizes control scene resolution.", p.Display.Resolutions, ""},
			{"Display.Restricted", "Only listed sizes", "Disable free resizing. Requires at least one resolution.", p.Display.Restricted, ""},
			{"Display.AndroidRenderPercent", "Android render scale", "Render the scene, effects and UI at 25–100% per axis before scaling to the device surface. 0 uses native resolution. Rebuild the Android game after saving.", p.Display.AndroidRenderPercent, "%"},
			{"PreviewPresets", "Preview presets", "Comma-separated ratios or named presets, e.g. Phone=9:20, Tablet=4:3, 16:9. These do not restrict mobile devices.", p.PreviewPresets, ""},
		}},
		{"virtualizedGeometry", "Virtualized Geometry", []inspectorField{
			{"VirtualizedGeometry.Enabled", "Enabled by default", "Automatically prepares compatible static meshes for streamed detail. Per-asset choices in Content take priority. Closing Settings rebuilds affected meshes.", p.VirtualizedGeometry.Enabled, ""},
			{"VirtualizedGeometry.MinimumTriangles", "Minimum triangles", "Sets the smallest triangle count that qualifies for automatic streaming. Explicitly enabled meshes can be smaller. Values below 1 use 8192.", p.VirtualizedGeometry.MinimumTriangles, ""},
			{"VirtualizedGeometry.PixelError", "Target screen error", "Sets the target error in screen pixels for each view. Lower values preserve finer mesh detail. Values at or below zero use 1 pixel.", p.VirtualizedGeometry.PixelError, "px"},
			{"VirtualizedGeometry.MemoryBudgetMiB", "Geometry memory budget", "Limits memory for streamed geometry detail across all views. The maximum is 1024 MiB. Values below 1 use 128 MiB.", p.VirtualizedGeometry.MemoryBudgetMiB, "MiB"},
			{"VirtualizedGeometry.UploadBudgetMiB", "Upload budget per frame", "Limits new geometry detail uploaded per frame. Higher values load detail faster. Values below 1 use 2 MiB, capped by the memory budget.", p.VirtualizedGeometry.UploadBudgetMiB, "MiB"},
		}},
		{"crashReporting", "Crash reporting", []inspectorField{
			{"CrashReporting.Destination", "Destination", "Choose where desktop players can report a crash. Off disables the monitor. Rebuild to apply.", p.CrashReporting.Destination, ""},
			{"CrashReporting.Target", "Repository or endpoint", "Enter owner/repository for GitHub or a public HTTPS submission URL. Never include secrets.", p.CrashReporting.Target, ""},
			{"CrashReporting.Version", "Game version", "Public version shown in crash reports alongside the build revision.", p.CrashReporting.Version, ""},
			{"CrashReporting.Hardware", "Include GPU model", "Adds the graphics device name if the renderer started.", p.CrashReporting.Hardware, ""},
			{"CrashReporting.Logs", "Include warning and error locations", "Adds source file names and line numbers for recent warnings and errors. Messages and arguments stay private.", p.CrashReporting.Logs, ""},
			{"CrashReporting.Debug", "Enable in debug builds", "Also show the crash reporter during interactive debug runs.", p.CrashReporting.Debug, ""},
			{"CrashReporting.Restart", "Offer restart", "Allow the player to restart the application after closing the report.", p.CrashReporting.Restart, ""},
		}},
		{"android", "Android", []inspectorField{
			{"Android.RootProjectName", "Root project name", "Sets the Gradle root project name and the app name displayed on Android.", p.Android.RootProjectName, ""},
			{"Android.ApplicationId", "Application ID", "Sets the Android app identifier, namespace and activity package. Use a unique name such as com.example.game.", p.Android.ApplicationId, ""},
		}},
		{"ios", "iOS", []inspectorField{
			{"IOS.BundleID", "Bundle identifier", "Use a unique identifier such as com.studio.my-game for device signing. Unsigned builds and simulators can use the project name by default.", p.IOS.BundleID, ""},
		}},
	}
}

func editorGroups(e *editor_settings.Settings) []inspectorGroup {
	scaleLabel := "UI scale"
	scaleHelp := "Change the editor font size, icons and controls. Automatic follows the display. Custom accepts whole percentages from 100 to 300."
	if rendering.HasUIScaleOverride() {
		scaleLabel += fmt.Sprintf(" (override %g%%)", rendering.UIScale*100)
		scaleHelp = "KAIJU_UI_SCALE overrides this setting. Restart without it to use the saved preference. " + scaleHelp
	}
	groups := []inspectorGroup{
		{"display", "Display", []inspectorField{
			{"RefreshRate", "Refresh rate", "Caps the editor at up to 320 fps unless the battery rate applies. Zero removes the cap.", e.RefreshRate, "fps"},
			{"StagePreview", "Stage preview", "On Vulkan GPUs without hardware ray queries, Ask when slow offers a faster preview below 30 FPS. Standard keeps native resolution. Faster lowers 3D resolution and skips some effects. Full quality and Camera passes override Faster.", e.StagePreview, ""},
			{"UseBatteryRefreshRate", "Use battery refresh rate", "Switches to the battery frame rate when the computer runs on battery power. Turn off to use the normal rate on all power sources.", e.UseBatteryRefreshRate, ""},
			{"BatteryRefreshRate", "Battery refresh rate", "Caps the editor frame rate on battery power when the override is enabled. Zero removes the cap. The maximum is 320 fps.", e.BatteryRefreshRate, "fps"},
		}},
		{"interface", "Interface", []inspectorField{
			{"Language", "Language", "Applies after restarting the editor.", e.Language, ""},
			{"UIScalePercent", scaleLabel, scaleHelp, e.UIScalePercent, "%"},
			{"TouchpadMode", "Touchpad detection", "Automatic uses native gestures. Prefer touchpad to pan on unidentified scrolling, or prefer mouse for wheel zoom.", e.TouchpadMode, ""},
			{"UIScrollSpeed", "UI scroll speed", "Multiplies mouse wheel movement when scrolling editor panels. Larger values scroll farther per step. Zero uses 1.", e.UIScrollSpeed, ""},
			{"ShowGrid", "Show viewport grid", "Shows or hides the placement grid in the editor viewport. Snapping works independently.", e.ShowGrid, ""},
			{"UseSystemFileBrowser", "Use system file browser", "Uses the operating system’s file and folder picker where available. Turn off to use Kaiju’s built-in browser.", e.UseSystemFileBrowser, ""},
			{"ShowFirstTimePopups", "Show first-time tips", "Shows introductory prompts in the editor, including the getting-started tips in Stage.", e.ShowFirstTimePopups, ""},
		}},
		{"camera", "Camera", []inspectorField{
			{"EditorCamera.ViewDistance", "View distance", "Sets the editor camera’s far clipping plane in world units. Enter 1 to 10,000. Other values restore 10,000. Game cameras keep their own clipping planes.", e.EditorCamera.ViewDistance, ""},
			{"EditorCamera.ZoomSpeed", "Zoom speed", "Limits how much mouse wheel input the viewport uses for zoom in one update. Lower values soften large scroll steps.", e.EditorCamera.ZoomSpeed, ""},
			{"EditorCamera.FlySpeed", "Fly speed", "Sets the base movement speed in world units per second in fly mode. The wheel adjusts it while flying. Values at or below zero use 10.", e.EditorCamera.FlySpeed, ""},
			{"EditorCamera.FlyBoostMultiplier", "Fly boost multiplier", "Multiplies fly speed while Shift is held. Use 1 for unchanged speed. Values at or below zero use 4.", e.EditorCamera.FlyBoostMultiplier, "×"},
			{"EditorCamera.FlyXSensitivity", "Fly X sensitivity", "Sets how many degrees the camera turns per unit of horizontal mouse movement in fly mode. Negative values reverse the direction.", e.EditorCamera.FlyXSensitivity, ""},
			{"EditorCamera.FlyYSensitivity", "Fly Y sensitivity", "Sets how many degrees the camera tilts per unit of vertical mouse movement in fly mode. Negative values reverse the direction.", e.EditorCamera.FlyYSensitivity, ""},
		}},
		{"gizmo", "Transform gizmos", []inspectorField{
			{"Gizmo.Size", "Handle length", "Sets the on-screen length of a transform axis from the pivot to its tip, between 60 and 220 pixels.", e.Gizmo.Size, "px"},
			{"Gizmo.Thickness", "Line thickness", "Sets the visible width of transform shafts and rotation rings, from 1 to 8 pixels. Hit radius controls how easy they are to select.", e.Gizmo.Thickness, "px"},
			{"Gizmo.HitRadius", "Hit radius", "Sets how far on either side of a handle a click can land and still select it. Increase from 4 to 20 pixels for easier picking.", e.Gizmo.HitRadius, "px"},
			{"Gizmo.Opacity", "Opacity", "Sets the opacity of transform handles. At 0.2 they are faint and at 1 they are fully opaque.", e.Gizmo.Opacity, ""},
			{"Gizmo.Animation", "Animation strength", "Controls how long handle highlighting and expansion take. Zero makes changes instant and 1 gives the full transition.", e.Gizmo.Animation, ""},
		}},
		{"snapping", "Snapping", []inspectorField{
			{"Snapping.TranslateIncrement", "Translate increment", "Sets the distance in world units per snapped move. Hold Ctrl or Command while dragging a move handle to snap.", e.Snapping.TranslateIncrement, ""},
			{"Snapping.RotateIncrement", "Rotate increment", "Sets the angle in degrees per snapped turn. Hold Ctrl or Command while dragging a rotation ring to snap.", e.Snapping.RotateIncrement, "°"},
			{"Snapping.ScaleIncrement", "Scale increment", "Sets the change in scale per step when snapping. Hold Ctrl or Command while dragging a scale handle to snap.", e.Snapping.ScaleIncrement, ""},
		}},
		{"external", "External editors", []inspectorField{
			{"CodeEditor", "Code editor", "Sets the command used to open the project and source files. The editor appends the folder or file path to the command.", e.CodeEditor, ""},
			{"ImageEditor", "Image editor", "Sets the external program that opens a texture’s source image from Content. Enter its command or executable path.", e.ImageEditor, ""},
			{"SVGEditor", "SVG editor", "Opens SVG sources from Content. Enter a command or executable path, or leave blank to use the code editor.", e.SVGEditor, ""},
			{"MeshEditor", "Mesh editor", "Sets the external program that opens a mesh’s source file from Content. Enter its command or executable path.", e.MeshEditor, ""},
			{"AudioEditor", "Audio editor", "Sets the external program that opens music and sound source files from Content. Enter its command or executable path.", e.AudioEditor, ""},
		}},
		{"build", "Build tools", []inspectorField{
			{"BuildTools.AndroidNDK", "Android NDK", "Points Android builds to the Native Development Kit directory containing the toolchain that compiles native game code.", e.BuildTools.AndroidNDK, ""},
			{"BuildTools.JavaHome", "Java home", "Sets the Java installation directory used to run Gradle for Android builds. Select the JDK folder containing bin.", e.BuildTools.JavaHome, ""},
			{"BuildTools.IOSTeamID", "Apple team ID", "Enter the 10-character team ID from your Xcode account to sign iOS apps automatically. Leave blank to build unsigned apps.", e.BuildTools.IOSTeamID, ""},
			{"BuildTools.IOSDevice", "iOS device", "Optional name or UDID of the paired iPhone or iPad to install on when more than one is available.", e.BuildTools.IOSDevice, ""},
			{"BuildTools.MoltenVK", "MoltenVK XCFramework", "Optional path to the dynamic MoltenVK.xcframework. Defaults to MOLTENVK_XCFRAMEWORK or the iOS framework in ~/VulkanSDK.", e.BuildTools.MoltenVK, ""},
		}},
		{"api", "MCP", []inspectorField{
			{"MCP.Enabled", "Enable MCP", "Starts or stops the editor’s local automation server at /mcp. Clients must authenticate with the API key.", e.MCP.Enabled, ""},
			{"MCP.AllowSave", "Allow saving", "Allows connected automation clients to write project changes, including saving stages and UI files and importing assets.", e.MCP.AllowSave, ""},
			{"MCP.AllowBuild", "Allow builds", "Allows connected automation clients to compile project code. Launching the result requires separate permission.", e.MCP.AllowBuild, ""},
			{"MCP.AllowPluginRebuild", "Allow plugin rebuilds and editor restarts", "Allows MCP to replace the editor with a build of enabled Go plugins. Requires Build and Launch.", e.MCP.AllowPluginRebuild, ""},
			{"MCP.AllowLaunch", "Allow launching", "Allows connected automation clients to start the game or a playtest. Actions that compile code also need build permission.", e.MCP.AllowLaunch, ""},
			{"MCP.Port", "Port", fmt.Sprintf("Sets the local port clients connect to for editor automation. Values outside 1–65535 use port %d.", editor_settings.DefaultMCPPort), e.MCP.Port, ""},
			{"MCP.APIKey", "API key", "Sets the bearer token clients use to connect. Rotate replaces the key immediately. A blank field generates a new key.", e.MCP.APIKey, ""},
		}},
	}
	if editor_settings.SupportsD3D12 {
		help := "Choose Vulkan or DirectX 12 (D3D12) for all editor windows. Leave Settings to save, then restart the editor. Play and game builds use the project renderer."
		if os.Getenv("KAIJU_RENDERER") != "" {
			help = "KAIJU_RENDERER overrides this preference. Restart without it to use your choice. " + help
		}
		groups[0].Fields = slices.Insert(groups[0].Fields, 0, inspectorField{"EditorRenderer", "Editor renderer (restart required)", help, e.EditorRenderer, ""})
	}
	return groups
}

func (w *SettingsWorkspace) element(id string) *document.Element {
	e, _ := w.Doc.GetElementById(id)
	return e
}

func (w *SettingsWorkspace) syncStagePreview() {
	values := []string{editor_settings.StagePreviewAsk, editor_settings.StagePreviewStandard, editor_settings.StagePreviewFaster}
	w.element("StagePreview").UI.ToSelect().PickOptionWithoutEvent(max(0, slices.Index(values, w.editorSettings.StagePreview)))
}

func setupRendererSelector(sel *ui.Select, value string) {
	sel.AddOption("Vulkan", rendering.BackendVulkan)
	sel.AddOption("D3D12", rendering.BackendD3D12)
	sel.PickOptionWithoutEvent(max(0, slices.Index([]string{rendering.BackendVulkan, rendering.BackendD3D12}, value)))
}

func (w *SettingsWorkspace) setupProjectSelectors() {
	sel := w.element("Language").UI.ToSelect()
	sel.AddOption(w.Host.Messages.Label("editor.system", "System"), "")
	selected := 0
	for i, l := range w.Host.Messages.Languages() {
		sel.AddOption(l.Name, l.Tag)
		if w.editorSettings.Language == l.Tag {
			selected = i + 1
		}
	}
	sel.PickOptionWithoutEvent(selected)
	sel = w.element("TouchpadMode").UI.ToSelect()
	sel.AddOption("Automatic", "")
	sel.AddOption("Prefer touchpad", "touchpad")
	sel.AddOption("Prefer mouse", "mouse")
	sel.PickOptionWithoutEvent(max(0, slices.Index([]string{"", "touchpad", "mouse"}, w.editorSettings.TouchpadMode)))
	sel = w.element("StagePreview").UI.ToSelect()
	sel.AddOption("Ask when slow", editor_settings.StagePreviewAsk)
	sel.AddOption("Standard", editor_settings.StagePreviewStandard)
	sel.AddOption("Faster", editor_settings.StagePreviewFaster)
	w.syncStagePreview()
	setupRendererSelector(w.element("Renderer").UI.ToSelect(), w.projectSettings.Renderer)
	if editor_settings.SupportsD3D12 {
		setupRendererSelector(w.element("EditorRenderer").UI.ToSelect(), w.editorSettings.EditorRenderer)
	}

	sel = w.element("CrashReporting.Destination").UI.ToSelect()
	sel.AddOption("Off", "")
	sel.AddOption("GitHub Issues", crashreport.GitHub)
	sel.AddOption("HTTPS endpoint", crashreport.HTTPS)
	sel.PickOptionWithoutEvent(max(0, slices.Index([]string{"", crashreport.GitHub, crashreport.HTTPS}, w.projectSettings.CrashReporting.Destination)))
}

func (w *SettingsWorkspace) refreshStages() {
	stages := w.editor.Cache().ListByType(content_database.Stage{}.TypeName())
	slices.SortFunc(stages, func(a, b content_database.CachedContent) int {
		return cmp.Or(strings.Compare(a.Config.Name, b.Config.Name), strings.Compare(a.Id(), b.Id()))
	})
	sel := w.element("EntryPointStage").UI.ToSelect()
	sel.ClearOptions()
	sel.AddOption("None", "")
	selected := 0
	for i, stage := range stages {
		name := stage.Config.Name
		if name == "" || i > 0 && stages[i-1].Config.Name == name || i+1 < len(stages) && stages[i+1].Config.Name == name {
			name += " (" + stage.Id() + ")"
		}
		sel.AddOption(name, stage.Id())
		if stage.Id() == w.projectSettings.EntryPointStage {
			selected = i + 1
		}
	}
	if id := w.projectSettings.EntryPointStage; id != "" && selected == 0 {
		sel.AddOption("Missing stage ("+id+")", id)
		selected = len(stages) + 1
	}
	sel.PickOptionWithoutEvent(selected)
}

func (w *SettingsWorkspace) Update(dt float64) {
	if w.IsBlurred || w.shortcutCapture != nil {
		w.tooltips.Hide()
		return
	}
	if w.packageDelay > 0 {
		w.packageDelay -= dt
		if w.packageDelay <= 0 {
			w.reviewPackaging()
		}
	}
	if w.reloadRequested && !w.isSettingKeybinding && (w.page == "plugin" || w.page == "keyboard" ||
		w.element("settingsSearch").UI.ToInput().Text() != "") {
		w.refreshPluginSettings()
	}
	w.tooltips.Update(dt)
	kb := &w.Host.Window.Keyboard
	for _, p := range kb.KeyPresses() {
		if p.Key != hid.KeyboardKeyF || !p.HasCtrlOrMeta() || p.Alt || p.Shift {
			continue
		}
		search := w.element("settingsSearch").UI.ToInput()
		search.Focus()
		search.SelectAll()
	}
}

func (w *SettingsWorkspace) showPage(e *document.Element) {
	w.element("settingsSearch").UI.ToInput().SetTextWithoutEvent("")
	w.maskSecrets()
	w.page = e.Attribute("data-page")
	w.filterSettings(nil)
}

func (w *SettingsWorkspace) setHelp(title, description string) {
	w.element("helpTitle").InnerLabel().SetText(title)
	w.element("helpText").InnerLabel().SetText(description)
}

func (w *SettingsWorkspace) fieldHelp(e *document.Element) {
	for ; e != nil; e = e.Parent.Value() {
		if title := e.Attribute("data-label"); title != "" {
			w.setHelp(title, e.Attribute("title"))
			return
		}
	}
}

func (w *SettingsWorkspace) filterSettings(*document.Element) {
	query := strings.TrimSpace(w.element("settingsSearch").UI.ToInput().Text())
	searching := query != ""
	var title, scope string
	anyResults := false
	for _, nav := range slices.Clone(w.Doc.GetElementsByClass("navItem")) {
		page := nav.Attribute("data-page")
		active := !searching && page == w.page
		if active != nav.HasClass("selected") {
			classes := []string{"navItem"}
			if active {
				classes = append(classes, "selected")
			}
			w.Doc.SetElementClassesWithoutApply(nav, classes...)
			w.Doc.ApplySubtreeStyles(nav)
		}
		if active {
			title = nav.Attribute("data-title")
			scope = nav.Attribute("data-scope")
			if page == "project" {
				scope = w.projectSettings.Name
			}
			w.setHelp(title+" settings", nav.Attribute("data-help"))
		}
		if links := w.element(page + "Links"); links != nil {
			links.UI.SetVisibility(active)
		}
		box := w.element(page + "SettingsBox")
		visible := active
		if searching || active {
			switch page {
			case "keyboard":
				visible = w.filterShortcutRows(query)
			case "editor", "project":
				visible = w.filterGroups(box, query)
			default:
				visible = filterRows(box, "listRow", query) || active
			}
		}
		box.UI.SetVisibility(visible)
		anyResults = anyResults || visible
	}
	if searching {
		title = w.Host.Messages.Label("editor.searchResults", "Search results")
		scope = w.Host.Messages.Label("editor.allSettings", "All settings")
	}
	w.element("pageTitle").InnerLabel().SetText(title)
	w.element("scope").InnerLabel().SetText(scope)
	w.element("help").UI.SetVisibility(!searching && (w.page == "editor" || w.page == "project"))
	w.element("noResults").UI.SetVisibility(!anyResults)
	w.element("settingsScroll").UIPanel.SetScrollY(0)
}

// Search temporarily expands matching sections without changing the
// user's collapsed groups when they return to a page.
func (w *SettingsWorkspace) filterGroups(box *document.Element, query string) bool {
	anyVisible := false
	for _, group := range box.Children {
		if !group.HasClass("inspectorGroup") {
			continue
		}
		id := group.Attribute("id")
		matched := filterRows(w.element(id+"Rows"), "settingRow", query)
		group.UI.SetVisibility(matched)
		anyVisible = anyVisible || matched
		w.setFold(id, query == "" && w.collapsed[id])
	}
	return anyVisible
}

func filterRows(parent *document.Element, class, query string) bool {
	matched := false
	for _, row := range parent.Children {
		if !row.HasClass(class) {
			continue
		}
		match := shortcutTextMatchesFilter(row.Attribute("data-search"), query)
		row.UI.SetVisibility(match)
		matched = matched || match
	}
	return matched
}

func (w *SettingsWorkspace) setFold(id string, collapsed bool) {
	w.element(id + "Rows").UI.SetVisibility(!collapsed)
	arrow := "\ue5cf"
	if collapsed {
		arrow = "\ue5cc"
	}
	w.element(id + "Arrow").InnerLabel().SetText(arrow)
}

func (w *SettingsWorkspace) toggleGroup(e *document.Element) {
	id := e.Attribute("data-group")
	closed := w.element(id + "Rows").UI.IsActive()
	if strings.TrimSpace(w.element("settingsSearch").UI.ToInput().Text()) == "" {
		w.collapsed[id] = closed
	}
	w.setFold(id, closed)
}

func (w *SettingsWorkspace) jumpToGroup(e *document.Element) {
	id := e.Attribute("data-group")
	w.collapsed[id] = false
	w.setFold(id, false)
	group := w.element(id)
	// Fragment scrolling uses the group's laid-out bounds after expansion.
	w.Host.RunNextFrame(func() {
		if w.Doc == nil || w.element(id) != group || !group.UI.IsActive() {
			return
		}
		w.Doc.ScrollToFragment(id)
	})
}

func (w *SettingsWorkspace) toggleSecret(e *document.Element) {
	input := w.element(e.Attribute("data-target")).UI.ToInput()
	if e.Attribute("data-revealed") == "true" {
		input.SetType(ui.InputTypePassword)
		e.SetAttribute("data-revealed", "false")
		e.InnerLabel().SetText("\ue8f4")
	} else {
		input.SetType(ui.InputTypeText)
		e.SetAttribute("data-revealed", "true")
		e.InnerLabel().SetText("\ue8f5")
	}
}

func (w *SettingsWorkspace) maskSecrets() {
	for _, button := range w.Doc.GetElementsByClass("reveal") {
		if button.Attribute("data-revealed") == "true" {
			w.toggleSecret(button)
		}
	}
}

func (w *SettingsWorkspace) syncToggle(e *document.Element) {
	state := "Off"
	if e.UI.ToCheckbox().IsChecked() {
		state = "On"
	}
	w.element(e.Attribute("data-path") + "State").InnerLabel().SetText(state)
	if e.Attribute("data-path") == "UseBatteryRefreshRate" {
		w.element("BatteryRefreshRate").UI.SetDisabled(!w.editorSettings.UseBatteryRefreshRate)
	}
}
