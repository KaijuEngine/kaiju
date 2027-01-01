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
	"kaijuengine.com/localization"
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
	return localizedProjectGroups(p, nil)
}

func localizedProjectGroups(p *project.Settings, m *localization.Messages) []inspectorGroup {
	return []inspectorGroup{
		{"general", m.Label("editor.settings.general", "General"), []inspectorField{
			{"Name", m.Label("editor.projectName", "Project name"), m.Label("editor.settings.Name.help", "Sets the project name shown in the editor and the game title generated for builds."), p.Name, ""},
			{"EntryPointStage", m.Label("editor.settings.EntryPointStage", "Entry point stage"), m.Label("editor.settings.EntryPointStage.help", "Chooses the stage the game loads at startup. Select None to clear the entry point."), p.EntryPointStage, ""},
			{"Renderer", m.Label("editor.settings.Renderer", "Renderer"), m.Label("editor.settings.Renderer.help", "Chooses Vulkan or D3D12 for Play and game builds on Windows x64. Other platforms use Vulkan. Rebuild to apply. The editor keeps its own renderer."), p.Renderer, ""},
			{"ArchiveEncryptionKey", m.Label("editor.settings.ArchiveEncryptionKey", "Archive encryption key"), m.Label("editor.settings.ArchiveEncryptionKey.help", "Obfuscates asset data in game.dat with a key included in the built game. Leave blank to skip obfuscation."), p.ArchiveEncryptionKey, ""},
			{"MaterialQuality", m.Label("editor.settings.MaterialQuality", "Material quality"), m.Label("editor.settings.MaterialQuality.help", "Packages approved material alternatives for Desktop, Handheld or Mobile. Leave blank to ship the original materials."), p.MaterialQuality, ""},
			{"KeepAssets", m.Label("editor.settings.KeepAssets", "Always package"), m.Label("editor.settings.KeepAssets.help", "Comma-separated content paths, IDs or stock names selected at runtime. Use * within a folder, e.g. Music/*.wav, OpenSans-*.bin. Dependencies are included."), p.KeepAssets, ""},
			{"WebChunkSizeMB", m.Label("editor.settings.WebChunkSizeMB", "Web archive chunk size"), m.Label("editor.settings.WebChunkSizeMB.help", "Maximum size of each downloadable content file in web builds. Defaults to 64 MB."), p.EffectiveWebChunkSizeMB(), "MB"},
		}},
		{"sprites2d", "2D", []inspectorField{
			{"PixelsPerUnit", m.Label("editor.settings.PixelsPerUnit", "Pixels per unit"), m.Label("editor.settings.PixelsPerUnit.help", "Source pixels in one world unit. Textures can override this value. Rebuild to update packaged games."), p.PixelsPerUnit, ""},
		}},
		{"gameDisplay", m.Label("editor.settings.display", "Display"), []inspectorField{
			{"Display.Aspect", m.Label("editor.settings.Display.Aspect", "PC aspect ratio"), m.Label("editor.settings.Display.Aspect.help", "Optional width:height, e.g. 16:9. Without a startup size, fit within 80% of the desktop."), p.Display.Aspect, ""},
			{"Display.Locked", m.Label("editor.settings.Display.Locked", "Lock aspect ratio"), m.Label("editor.settings.Display.Locked.help", "Constrain window resizing and center the game with black bars when needed. Mobile always adapts."), p.Display.Locked, ""},
			{"Display.Startup", m.Label("editor.settings.Display.Startup", "Startup size"), m.Label("editor.settings.Display.Startup.help", "Optional client width x height in pixels, e.g. 1600x900. Game code can override this."), p.Display.Startup, ""},
			{"Display.Resolutions", m.Label("editor.settings.Display.Resolutions", "Resolutions"), m.Label("editor.settings.Display.Resolutions.help", "Comma-separated sizes, e.g. 1280x720, 1600x900. Fullscreen sizes control scene resolution."), p.Display.Resolutions, ""},
			{"Display.Restricted", m.Label("editor.settings.Display.Restricted", "Only listed sizes"), m.Label("editor.settings.Display.Restricted.help", "Disable free resizing. Requires at least one resolution."), p.Display.Restricted, ""},
			{"Display.AndroidRenderPercent", m.Label("editor.settings.Display.AndroidRenderPercent", "Android render scale"), m.Label("editor.settings.Display.AndroidRenderPercent.help", "Render the scene, effects and UI at 25–100% per axis before scaling to the device surface. 0 uses native resolution. Rebuild the Android game after saving."), p.Display.AndroidRenderPercent, "%"},
			{"PreviewPresets", m.Label("editor.settings.PreviewPresets", "Preview presets"), m.Label("editor.settings.PreviewPresets.help", "Comma-separated ratios or named presets, e.g. Phone=9:20, Tablet=4:3, 16:9. These do not restrict mobile devices."), p.PreviewPresets, ""},
		}},
		{"virtualizedGeometry", m.Label("editor.settings.virtualizedGeometry", "Virtualized Geometry"), []inspectorField{
			{"VirtualizedGeometry.Enabled", m.Label("editor.settings.VirtualizedGeometry.Enabled", "Enabled by default"), m.Label("editor.settings.VirtualizedGeometry.Enabled.help", "Automatically prepares compatible static meshes for streamed detail. Per-asset choices in Content take priority. Closing Settings rebuilds affected meshes."), p.VirtualizedGeometry.Enabled, ""},
			{"VirtualizedGeometry.MinimumTriangles", m.Label("editor.settings.VirtualizedGeometry.MinimumTriangles", "Minimum triangles"), m.Label("editor.settings.VirtualizedGeometry.MinimumTriangles.help", "Sets the smallest triangle count that qualifies for automatic streaming. Explicitly enabled meshes can be smaller. Values below 1 use 8192."), p.VirtualizedGeometry.MinimumTriangles, ""},
			{"VirtualizedGeometry.PixelError", m.Label("editor.settings.VirtualizedGeometry.PixelError", "Target screen error"), m.Label("editor.settings.VirtualizedGeometry.PixelError.help", "Sets the target error in screen pixels for each view. Lower values preserve finer mesh detail. Values at or below zero use 1 pixel."), p.VirtualizedGeometry.PixelError, "px"},
			{"VirtualizedGeometry.MemoryBudgetMiB", m.Label("editor.settings.VirtualizedGeometry.MemoryBudgetMiB", "Geometry memory budget"), m.Label("editor.settings.VirtualizedGeometry.MemoryBudgetMiB.help", "Limits memory for streamed geometry detail across all views. The maximum is 1024 MiB. Values below 1 use 128 MiB."), p.VirtualizedGeometry.MemoryBudgetMiB, "MiB"},
			{"VirtualizedGeometry.UploadBudgetMiB", m.Label("editor.settings.VirtualizedGeometry.UploadBudgetMiB", "Upload budget per frame"), m.Label("editor.settings.VirtualizedGeometry.UploadBudgetMiB.help", "Limits new geometry detail uploaded per frame. Higher values load detail faster. Values below 1 use 2 MiB, capped by the memory budget."), p.VirtualizedGeometry.UploadBudgetMiB, "MiB"},
		}},
		{"crashReporting", m.Label("editor.settings.crashReporting", "Crash reporting"), []inspectorField{
			{"CrashReporting.Destination", m.Label("editor.settings.CrashReporting.Destination", "Destination"), m.Label("editor.settings.CrashReporting.Destination.help", "Choose where desktop players can report a crash. Off disables the monitor. Rebuild to apply."), p.CrashReporting.Destination, ""},
			{"CrashReporting.Target", m.Label("editor.settings.CrashReporting.Target", "Repository or endpoint"), m.Label("editor.settings.CrashReporting.Target.help", "Enter owner/repository for GitHub or a public HTTPS submission URL. Never include secrets."), p.CrashReporting.Target, ""},
			{"CrashReporting.Version", m.Label("editor.settings.CrashReporting.Version", "Game version"), m.Label("editor.settings.CrashReporting.Version.help", "Public version shown in crash reports alongside the build revision."), p.CrashReporting.Version, ""},
			{"CrashReporting.Hardware", m.Label("editor.settings.CrashReporting.Hardware", "Include GPU model"), m.Label("editor.settings.CrashReporting.Hardware.help", "Adds the graphics device name if the renderer started."), p.CrashReporting.Hardware, ""},
			{"CrashReporting.Logs", m.Label("editor.settings.CrashReporting.Logs", "Include warning and error locations"), m.Label("editor.settings.CrashReporting.Logs.help", "Adds source file names and line numbers for recent warnings and errors. Messages and arguments stay private."), p.CrashReporting.Logs, ""},
			{"CrashReporting.Debug", m.Label("editor.settings.CrashReporting.Debug", "Enable in debug builds"), m.Label("editor.settings.CrashReporting.Debug.help", "Also show the crash reporter during interactive debug runs."), p.CrashReporting.Debug, ""},
			{"CrashReporting.Restart", m.Label("editor.settings.CrashReporting.Restart", "Offer restart"), m.Label("editor.settings.CrashReporting.Restart.help", "Allow the player to restart the application after closing the report."), p.CrashReporting.Restart, ""},
		}},
		{"android", "Android", []inspectorField{
			{"Android.RootProjectName", m.Label("editor.settings.Android.RootProjectName", "Root project name"), m.Label("editor.settings.Android.RootProjectName.help", "Sets the Gradle root project name and the app name displayed on Android."), p.Android.RootProjectName, ""},
			{"Android.ApplicationId", m.Label("editor.settings.Android.ApplicationId", "Application ID"), m.Label("editor.settings.Android.ApplicationId.help", "Sets the Android app identifier, namespace and activity package. Use a unique name such as com.example.game."), p.Android.ApplicationId, ""},
		}},
		{"ios", "iOS", []inspectorField{
			{"IOS.BundleID", m.Label("editor.settings.IOS.BundleID", "Bundle identifier"), m.Label("editor.settings.IOS.BundleID.help", "Use a unique identifier such as com.studio.my-game for device signing. Unsigned builds and simulators can use the project name by default."), p.IOS.BundleID, ""},
		}},
	}
}

func editorGroups(e *editor_settings.Settings) []inspectorGroup {
	return localizedEditorGroups(e, nil)
}

func localizedEditorGroups(e *editor_settings.Settings, m *localization.Messages) []inspectorGroup {
	scaleLabel := m.Label("editor.settings.scale", "UI scale")
	scaleHelp := m.Label("editor.settings.scale.help", "Change the editor font size, icons and controls. Automatic follows the display. Custom accepts whole percentages from 100 to 300.")
	if rendering.HasUIScaleOverride() {
		scaleLabel += fmt.Sprintf(" (%g%%)", rendering.UIScale*100)
		scaleHelp = m.Label("editor.settings.override", "KAIJU_UI_SCALE overrides this setting. Restart without it to use the saved preference.") + " " + scaleHelp
	}
	groups := []inspectorGroup{
		{"display", m.Label("editor.settings.display", "Display"), []inspectorField{
			{"RefreshRate", m.Label("editor.settings.RefreshRate", "Refresh rate"), m.Label("editor.settings.RefreshRate.help", "Caps the editor at up to 320 fps unless the battery rate applies. Zero removes the cap."), e.RefreshRate, "fps"},
			{"StagePreview", m.Label("editor.settings.StagePreview", "Stage preview"), m.Label("editor.settings.StagePreview.help", "On Vulkan GPUs without hardware ray queries, Ask when slow offers a faster preview below 30 FPS. Standard keeps native resolution. Faster lowers 3D resolution and skips some effects. Full quality and Camera passes override Faster."), e.StagePreview, ""},
			{"UseBatteryRefreshRate", m.Label("editor.settings.UseBatteryRefreshRate", "Use battery refresh rate"), m.Label("editor.settings.UseBatteryRefreshRate.help", "Switches to the battery frame rate when the computer runs on battery power. Turn off to use the normal rate on all power sources."), e.UseBatteryRefreshRate, ""},
			{"BatteryRefreshRate", m.Label("editor.settings.BatteryRefreshRate", "Battery refresh rate"), m.Label("editor.settings.BatteryRefreshRate.help", "Caps the editor frame rate on battery power when the override is enabled. Zero removes the cap. The maximum is 320 fps."), e.BatteryRefreshRate, "fps"},
		}},
		{"interface", m.Label("editor.settings.interface", "Interface"), []inspectorField{
			{"Language", m.Label("editor.language", "Language"), m.Label("editor.restart", "Applies after restarting the editor."), e.Language, ""},
			{"UIScalePercent", scaleLabel, scaleHelp, e.UIScalePercent, "%"},
			{"TouchpadMode", m.Label("editor.settings.TouchpadMode", "Touchpad detection"), m.Label("editor.settings.TouchpadMode.help", "Automatic uses native gestures. Prefer touchpad to pan on unidentified scrolling, or prefer mouse for wheel zoom."), e.TouchpadMode, ""},
			{"UIScrollSpeed", m.Label("editor.settings.UIScrollSpeed", "UI scroll speed"), m.Label("editor.settings.UIScrollSpeed.help", "Multiplies mouse wheel movement when scrolling editor panels. Larger values scroll farther per step. Zero uses 1."), e.UIScrollSpeed, ""},
			{"ShowGrid", m.Label("editor.settings.ShowGrid", "Show viewport grid"), m.Label("editor.settings.ShowGrid.help", "Shows or hides the placement grid in the editor viewport. Snapping works independently."), e.ShowGrid, ""},
			{"UseSystemFileBrowser", m.Label("editor.settings.UseSystemFileBrowser", "Use system file browser"), m.Label("editor.settings.UseSystemFileBrowser.help", "Uses the operating system’s file and folder picker where available. Turn off to use Kaiju’s built-in browser."), e.UseSystemFileBrowser, ""},
			{"ShowFirstTimePopups", m.Label("editor.tips", "Show first-time tips"), m.Label("editor.settings.ShowFirstTimePopups.help", "Shows introductory prompts in the editor, including the getting-started tips in Stage."), e.ShowFirstTimePopups, ""},
		}},
		{"camera", m.Label("editor.settings.camera", "Camera"), []inspectorField{
			{"EditorCamera.ViewDistance", m.Label("editor.settings.EditorCamera.ViewDistance", "View distance"), m.Label("editor.settings.EditorCamera.ViewDistance.help", "Sets the editor camera’s far clipping plane in world units. Enter 1 to 10,000. Other values restore 10,000. Game cameras keep their own clipping planes."), e.EditorCamera.ViewDistance, ""},
			{"EditorCamera.ZoomSpeed", m.Label("editor.settings.EditorCamera.ZoomSpeed", "Zoom speed"), m.Label("editor.settings.EditorCamera.ZoomSpeed.help", "Limits how much mouse wheel input the viewport uses for zoom in one update. Lower values soften large scroll steps."), e.EditorCamera.ZoomSpeed, ""},
			{"EditorCamera.FlySpeed", m.Label("editor.settings.EditorCamera.FlySpeed", "Fly speed"), m.Label("editor.settings.EditorCamera.FlySpeed.help", "Sets the base movement speed in world units per second in fly mode. The wheel adjusts it while flying. Values at or below zero use 10."), e.EditorCamera.FlySpeed, ""},
			{"EditorCamera.FlyBoostMultiplier", m.Label("editor.settings.EditorCamera.FlyBoostMultiplier", "Fly boost multiplier"), m.Label("editor.settings.EditorCamera.FlyBoostMultiplier.help", "Multiplies fly speed while Shift is held. Use 1 for unchanged speed. Values at or below zero use 4."), e.EditorCamera.FlyBoostMultiplier, "×"},
			{"EditorCamera.FlyXSensitivity", m.Label("editor.settings.EditorCamera.FlyXSensitivity", "Fly X sensitivity"), m.Label("editor.settings.EditorCamera.FlyXSensitivity.help", "Sets how many degrees the camera turns per unit of horizontal mouse movement in fly mode. Negative values reverse the direction."), e.EditorCamera.FlyXSensitivity, ""},
			{"EditorCamera.FlyYSensitivity", m.Label("editor.settings.EditorCamera.FlyYSensitivity", "Fly Y sensitivity"), m.Label("editor.settings.EditorCamera.FlyYSensitivity.help", "Sets how many degrees the camera tilts per unit of vertical mouse movement in fly mode. Negative values reverse the direction."), e.EditorCamera.FlyYSensitivity, ""},
		}},
		{"gizmo", m.Label("editor.settings.gizmo", "Transform gizmos"), []inspectorField{
			{"Gizmo.Size", m.Label("editor.settings.Gizmo.Size", "Handle length"), m.Label("editor.settings.Gizmo.Size.help", "Sets the on-screen length of a transform axis from the pivot to its tip, between 60 and 220 pixels."), e.Gizmo.Size, "px"},
			{"Gizmo.Thickness", m.Label("editor.settings.Gizmo.Thickness", "Line thickness"), m.Label("editor.settings.Gizmo.Thickness.help", "Sets the visible width of transform shafts and rotation rings, from 1 to 8 pixels. Hit radius controls how easy they are to select."), e.Gizmo.Thickness, "px"},
			{"Gizmo.HitRadius", m.Label("editor.settings.Gizmo.HitRadius", "Hit radius"), m.Label("editor.settings.Gizmo.HitRadius.help", "Sets how far on either side of a handle a click can land and still select it. Increase from 4 to 20 pixels for easier picking."), e.Gizmo.HitRadius, "px"},
			{"Gizmo.Opacity", m.Label("editor.settings.Gizmo.Opacity", "Opacity"), m.Label("editor.settings.Gizmo.Opacity.help", "Sets the opacity of transform handles. At 0.2 they are faint and at 1 they are fully opaque."), e.Gizmo.Opacity, ""},
			{"Gizmo.Animation", m.Label("editor.settings.Gizmo.Animation", "Animation strength"), m.Label("editor.settings.Gizmo.Animation.help", "Controls how long handle highlighting and expansion take. Zero makes changes instant and 1 gives the full transition."), e.Gizmo.Animation, ""},
		}},
		{"snapping", m.Label("editor.settings.snapping", "Snapping"), []inspectorField{
			{"Snapping.TranslateIncrement", m.Label("editor.settings.Snapping.TranslateIncrement", "Translate increment"), m.Label("editor.settings.Snapping.TranslateIncrement.help", "Sets the distance in world units per snapped move. Hold Ctrl or Command while dragging a move handle to snap."), e.Snapping.TranslateIncrement, ""},
			{"Snapping.RotateIncrement", m.Label("editor.settings.Snapping.RotateIncrement", "Rotate increment"), m.Label("editor.settings.Snapping.RotateIncrement.help", "Sets the angle in degrees per snapped turn. Hold Ctrl or Command while dragging a rotation ring to snap."), e.Snapping.RotateIncrement, "°"},
			{"Snapping.ScaleIncrement", m.Label("editor.settings.Snapping.ScaleIncrement", "Scale increment"), m.Label("editor.settings.Snapping.ScaleIncrement.help", "Sets the change in scale per step when snapping. Hold Ctrl or Command while dragging a scale handle to snap."), e.Snapping.ScaleIncrement, ""},
		}},
		{"external", m.Label("editor.settings.external", "External editors"), []inspectorField{
			{"CodeEditor", m.Label("editor.settings.CodeEditor", "Code editor"), m.Label("editor.settings.CodeEditor.help", "Sets the command used to open the project and source files. The editor appends the folder or file path to the command."), e.CodeEditor, ""},
			{"ImageEditor", m.Label("editor.settings.ImageEditor", "Image editor"), m.Label("editor.settings.ImageEditor.help", "Sets the external program that opens a texture’s source image from Content. Enter its command or executable path."), e.ImageEditor, ""},
			{"SVGEditor", m.Label("editor.settings.SVGEditor", "SVG editor"), m.Label("editor.settings.SVGEditor.help", "Opens SVG sources from Content. Enter a command or executable path, or leave blank to use the code editor."), e.SVGEditor, ""},
			{"MeshEditor", m.Label("editor.settings.MeshEditor", "Mesh editor"), m.Label("editor.settings.MeshEditor.help", "Sets the external program that opens a mesh’s source file from Content. Enter its command or executable path."), e.MeshEditor, ""},
			{"AudioEditor", m.Label("editor.settings.AudioEditor", "Audio editor"), m.Label("editor.settings.AudioEditor.help", "Sets the external program that opens music and sound source files from Content. Enter its command or executable path."), e.AudioEditor, ""},
		}},
		{"build", m.Label("editor.settings.build", "Build tools"), []inspectorField{
			{"BuildTools.AndroidNDK", "Android NDK", m.Label("editor.settings.BuildTools.AndroidNDK.help", "Points Android builds to the Native Development Kit directory containing the toolchain that compiles native game code."), e.BuildTools.AndroidNDK, ""},
			{"BuildTools.JavaHome", m.Label("editor.settings.BuildTools.JavaHome", "Java home"), m.Label("editor.settings.BuildTools.JavaHome.help", "Sets the Java installation directory used to run Gradle for Android builds. Select the JDK folder containing bin."), e.BuildTools.JavaHome, ""},
			{"BuildTools.IOSTeamID", m.Label("editor.settings.BuildTools.IOSTeamID", "Apple team ID"), m.Label("editor.settings.BuildTools.IOSTeamID.help", "Enter the 10-character team ID from your Xcode account to sign iOS apps automatically. Leave blank to build unsigned apps."), e.BuildTools.IOSTeamID, ""},
			{"BuildTools.IOSDevice", m.Label("editor.settings.BuildTools.IOSDevice", "iOS device"), m.Label("editor.settings.BuildTools.IOSDevice.help", "Optional name or UDID of the paired iPhone or iPad to install on when more than one is available."), e.BuildTools.IOSDevice, ""},
			{"BuildTools.MoltenVK", "MoltenVK XCFramework", m.Label("editor.settings.BuildTools.MoltenVK.help", "Optional path to the dynamic MoltenVK.xcframework. Defaults to MOLTENVK_XCFRAMEWORK or the iOS framework in ~/VulkanSDK."), e.BuildTools.MoltenVK, ""},
		}},
		{"api", "MCP", []inspectorField{
			{"MCP.Enabled", m.Label("editor.settings.MCP.Enabled", "Enable MCP"), m.Label("editor.settings.MCP.Enabled.help", "Starts or stops the editor’s local automation server at /mcp. Clients must authenticate with the API key."), e.MCP.Enabled, ""},
			{"MCP.AllowSave", m.Label("editor.settings.MCP.AllowSave", "Allow saving"), m.Label("editor.settings.MCP.AllowSave.help", "Allows connected automation clients to write project changes, including saving stages and UI files and importing assets."), e.MCP.AllowSave, ""},
			{"MCP.AllowBuild", m.Label("editor.settings.MCP.AllowBuild", "Allow builds"), m.Label("editor.settings.MCP.AllowBuild.help", "Allows connected automation clients to compile project code. Launching the result requires separate permission."), e.MCP.AllowBuild, ""},
			{"MCP.AllowPluginRebuild", m.Label("editor.settings.MCP.AllowPluginRebuild", "Allow plugin rebuilds and editor restarts"), m.Label("editor.settings.MCP.AllowPluginRebuild.help", "Allows MCP to replace the editor with a build of enabled Go plugins. Requires Build and Launch."), e.MCP.AllowPluginRebuild, ""},
			{"MCP.AllowLaunch", m.Label("editor.settings.MCP.AllowLaunch", "Allow launching"), m.Label("editor.settings.MCP.AllowLaunch.help", "Allows connected automation clients to start the game or a playtest. Actions that compile code also need build permission."), e.MCP.AllowLaunch, ""},
			{"MCP.Port", m.Label("editor.settings.MCP.Port", "Port"), m.Label("editor.settings.portHelp", "Sets the local port for automation. For values outside 1–65535 the default port is used.") + fmt.Sprintf(" (%d)", editor_settings.DefaultMCPPort), e.MCP.Port, ""},
			{"MCP.APIKey", m.Label("editor.settings.MCP.APIKey", "API key"), m.Label("editor.settings.MCP.APIKey.help", "Sets the bearer token clients use to connect. Rotate replaces the key immediately. A blank field generates a new key."), e.MCP.APIKey, ""},
		}},
	}
	if editor_settings.SupportsD3D12 {
		help := m.Label("editor.settings.rendererHelp", "Choose Vulkan or DirectX 12 (D3D12) for all editor windows. Leave Settings to save, then restart the editor. Play and game builds use the project renderer.")
		if os.Getenv("KAIJU_RENDERER") != "" {
			help = m.Label("editor.settings.forceRenderer", "KAIJU_RENDERER overrides this preference. Restart without it to use your choice.") + " " + help
		}
		groups[0].Fields = slices.Insert(groups[0].Fields, 0, inspectorField{"EditorRenderer", m.Label("editor.settings.EditorRenderer", "Editor renderer (restart required)"), help, e.EditorRenderer, ""})
	}
	return groups
}

func (w *SettingsWorkspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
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
	sel.AddOption(w.messages().Label("editor.settings.automatic", "Automatic"), "")
	sel.AddOption(w.messages().Label("editor.settings.touchpad", "Prefer touchpad"), "touchpad")
	sel.AddOption(w.messages().Label("editor.settings.mouse", "Prefer mouse"), "mouse")
	sel.PickOptionWithoutEvent(max(0, slices.Index([]string{"", "touchpad", "mouse"}, w.editorSettings.TouchpadMode)))
	sel = w.element("StagePreview").UI.ToSelect()
	sel.AddOption(w.messages().Label("editor.settings.ask", "Ask when slow"), editor_settings.StagePreviewAsk)
	sel.AddOption(w.messages().Label("editor.settings.standard", "Standard"), editor_settings.StagePreviewStandard)
	sel.AddOption(w.messages().Label("editor.settings.faster", "Faster"), editor_settings.StagePreviewFaster)
	w.syncStagePreview()
	setupRendererSelector(w.element("Renderer").UI.ToSelect(), w.projectSettings.Renderer)
	if editor_settings.SupportsD3D12 {
		setupRendererSelector(w.element("EditorRenderer").UI.ToSelect(), w.editorSettings.EditorRenderer)
	}

	sel = w.element("CrashReporting.Destination").UI.ToSelect()
	sel.AddOption(w.messages().Label("editor.settings.off", "Off"), "")
	sel.AddOption("GitHub Issues", crashreport.GitHub)
	sel.AddOption(w.messages().Label("editor.settings.https", "HTTPS endpoint"), crashreport.HTTPS)
	sel.PickOptionWithoutEvent(max(0, slices.Index([]string{"", crashreport.GitHub, crashreport.HTTPS}, w.projectSettings.CrashReporting.Destination)))
}

func (w *SettingsWorkspace) refreshStages() {
	stages := w.editor.Cache().ListByType(content_database.Stage{}.TypeName())
	slices.SortFunc(stages, func(a, b content_database.CachedContent) int {
		return cmp.Or(strings.Compare(a.Config.Name, b.Config.Name), strings.Compare(a.Id(), b.Id()))
	})
	sel := w.element("EntryPointStage").UI.ToSelect()
	sel.ClearOptions()
	sel.AddOption(w.messages().Label("editor.settings.none", "None"), "")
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
		sel.AddOption(w.messages().Label("editor.settings.missingStage", "Missing stage")+" ("+id+")", id)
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
			w.setHelp(title, nav.Attribute("data-help"))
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
	state := w.messages().Label("editor.settings.off", "Off")
	if e.UI.ToCheckbox().IsChecked() {
		state = w.messages().Label("editor.settings.on", "On")
	}
	w.element(e.Attribute("data-path") + "State").InnerLabel().SetText(state)
	if e.Attribute("data-path") == "UseBatteryRefreshRate" {
		w.element("BatteryRefreshRate").UI.SetDisabled(!w.editorSettings.UseBatteryRefreshRate)
	}
}

// The display parser returns diagnostics shared by the editor and game.
func displayDiagnostic(m *localization.Messages, english string) string {
	if m.Locale() == "" {
		return english
	}
	switch english {
	case "aspect lock requires a PC aspect ratio":
		return m.Label("editor.settings.aspectLock", english)
	case "restricted resizing requires at least one resolution":
		return m.Label("editor.settings.restrict", english)
	}
	if name, ok := strings.CutPrefix(english, "empty or duplicate preview name "); ok {
		return m.FormatLabel("editor.settings.presetName", "empty or duplicate preview name {name}", localization.Args{"name": name})
	}
	if size, ok := strings.CutSuffix(english, " does not match the locked aspect ratio"); ok {
		return m.FormatLabel("editor.settings.locked", "{size} does not match the locked aspect ratio", localization.Args{"size": size})
	}
	if rest, ok := strings.CutPrefix(english, "startup size "); ok {
		if size, ok := strings.CutSuffix(rest, " conflicts with the aspect lock or resolution list"); ok {
			return m.FormatLabel("editor.settings.startup", "startup size {size} conflicts with the aspect lock or resolution list", localization.Args{"size": size})
		}
	}
	if rest, ok := strings.CutPrefix(english, "invalid dimensions "); ok {
		if raw, suffix, ok := strings.Cut(rest, " (expected width"); ok {
			if sep, ok := strings.CutSuffix(suffix, "height)"); ok {
				return m.FormatLabel("editor.settings.dimensions", "invalid dimensions {raw} (expected width{sep}height)", localization.Args{"raw": raw, "sep": sep})
			}
		}
	}
	return english
}
