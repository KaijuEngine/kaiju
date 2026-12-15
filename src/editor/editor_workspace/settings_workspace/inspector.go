package settings_workspace

import (
	"cmp"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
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
	case "EntryPointStage":
		return "stage"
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
			{"Name", "Project name", "The display name for this project.", p.Name, ""},
			{"EntryPointStage", "Entry point stage", "The stage to load when the game starts.", p.EntryPointStage, ""},
			{"ArchiveEncryptionKey", "Archive encryption key", "Optional key used to encrypt the game archive.", p.ArchiveEncryptionKey, ""},
			{"MaterialQuality", "Material quality", "Leave blank for authored materials. Enter Desktop, Handheld or Mobile to package approved alternatives.", p.MaterialQuality, ""},
		}},
		{"virtualizedGeometry", "Virtualized Geometry", []inspectorField{
			{"VirtualizedGeometry.Enabled", "Enabled by default", "Prepare supported static meshes automatically. Change individual assets in Content. Closing Settings rebuilds affected meshes.", p.VirtualizedGeometry.Enabled, ""},
			{"VirtualizedGeometry.MinimumTriangles", "Minimum triangles", "Minimum triangle count for automatic processing. Explicitly enabled meshes can be smaller.", p.VirtualizedGeometry.MinimumTriangles, ""},
			{"VirtualizedGeometry.PixelError", "Target screen error", "Lower values preserve more detail. Each viewport uses its own resolution and projection.", p.VirtualizedGeometry.PixelError, "px"},
			{"VirtualizedGeometry.MemoryBudgetMiB", "Geometry memory budget", "Memory available for streamed detail across all views. Maximum 1024 MiB.", p.VirtualizedGeometry.MemoryBudgetMiB, "MiB"},
			{"VirtualizedGeometry.UploadBudgetMiB", "Upload budget per frame", "Limits the amount of new geometry detail uploaded in a frame.", p.VirtualizedGeometry.UploadBudgetMiB, "MiB"},
		}},
		{"android", "Android", []inspectorField{
			{"Android.RootProjectName", "Root project name", "The root project name used by the Android build.", p.Android.RootProjectName, ""},
			{"Android.ApplicationId", "Application ID", "Unique Android package identifier, such as com.example.game.", p.Android.ApplicationId, ""},
		}},
	}
}

func editorGroups(e *editor_settings.Settings) []inspectorGroup {
	return []inspectorGroup{
		{"display", "Display", []inspectorField{
			{"RefreshRate", "Refresh rate", "Target frame rate for the editor.", e.RefreshRate, "fps"},
			{"UseBatteryRefreshRate", "Use battery refresh rate", "Use a separate frame rate on battery power.", e.UseBatteryRefreshRate, ""},
			{"BatteryRefreshRate", "Battery refresh rate", "Target frame rate on battery power.", e.BatteryRefreshRate, "fps"},
		}},
		{"interface", "Interface", []inspectorField{
			{"UIScrollSpeed", "UI scroll speed", "Controls how fast panels scroll.", e.UIScrollSpeed, ""},
			{"ShowGrid", "Show viewport grid", "Show the placement grid in the viewport.", e.ShowGrid, ""},
			{"UseSystemFileBrowser", "Use system file browser", "Open the operating system’s file picker by default.", e.UseSystemFileBrowser, ""},
			{"ShowFirstTimePopups", "Show first-time tips", "Show introductory tips in new projects.", e.ShowFirstTimePopups, ""},
		}},
		{"camera", "Camera", []inspectorField{
			{"EditorCamera.ZoomSpeed", "Zoom speed", "Controls how fast the camera zooms.", e.EditorCamera.ZoomSpeed, ""},
			{"EditorCamera.FlySpeed", "Fly speed", "Camera movement speed in fly mode.", e.EditorCamera.FlySpeed, ""},
			{"EditorCamera.FlyBoostMultiplier", "Fly boost multiplier", "Speed multiplier while boosting.", e.EditorCamera.FlyBoostMultiplier, "×"},
			{"EditorCamera.FlyXSensitivity", "Fly X sensitivity", "Horizontal mouse sensitivity in fly mode.", e.EditorCamera.FlyXSensitivity, ""},
			{"EditorCamera.FlyYSensitivity", "Fly Y sensitivity", "Vertical mouse sensitivity in fly mode.", e.EditorCamera.FlyYSensitivity, ""},
		}},
		{"gizmo", "Transform gizmos", []inspectorField{
			{"Gizmo.Size", "Handle length", "Length of a full axis in the active viewport (60–220).", e.Gizmo.Size, "px"},
			{"Gizmo.Thickness", "Line thickness", "Width of shafts and rings (1–8).", e.Gizmo.Thickness, "px"},
			{"Gizmo.HitRadius", "Hit radius", "Distance on either side of a handle that accepts a click (4–20).", e.Gizmo.HitRadius, "px"},
			{"Gizmo.Opacity", "Opacity", "Visibility of the gizmo (0.2–1).", e.Gizmo.Opacity, ""},
			{"Gizmo.Animation", "Animation strength", "Hover and expansion animation (0–1). Use zero for instant transitions.", e.Gizmo.Animation, ""},
		}},
		{"snapping", "Snapping", []inspectorField{
			{"Snapping.TranslateIncrement", "Translate increment", "Distance per translation step when snapping.", e.Snapping.TranslateIncrement, ""},
			{"Snapping.RotateIncrement", "Rotate increment", "Angle per rotation step when snapping.", e.Snapping.RotateIncrement, "°"},
			{"Snapping.ScaleIncrement", "Scale increment", "Amount per scale step when snapping.", e.Snapping.ScaleIncrement, ""},
		}},
		{"external", "External editors", []inspectorField{
			{"CodeEditor", "Code editor", "Command or path to the source code editor.", e.CodeEditor, ""},
			{"ImageEditor", "Image editor", "Command or path to the image editor.", e.ImageEditor, ""},
			{"MeshEditor", "Mesh editor", "Command or path to the mesh editor.", e.MeshEditor, ""},
			{"AudioEditor", "Audio editor", "Command or path to the audio editor.", e.AudioEditor, ""},
		}},
		{"build", "Build tools", []inspectorField{
			{"BuildTools.AndroidNDK", "Android NDK", "Path to the Android Native Development Kit.", e.BuildTools.AndroidNDK, ""},
			{"BuildTools.JavaHome", "Java home", "Path to the Java installation.", e.BuildTools.JavaHome, ""},
		}},
		{"api", "MCP", []inspectorField{
			{"MCP.Enabled", "Enable MCP", "Listen on localhost at /mcp using bearer authentication.", e.MCP.Enabled, ""},
			{"MCP.AllowSave", "Allow saving", "Allow scripts to save stages and UI files and import project assets.", e.MCP.AllowSave, ""},
			{"MCP.AllowBuild", "Allow builds", "Let scripts compile project code.", e.MCP.AllowBuild, ""},
			{"MCP.AllowLaunch", "Allow launching", "Let scripts launch the built game.", e.MCP.AllowLaunch, ""},
			{"MCP.Port", "Port", "Port used by the editor MCP.", e.MCP.Port, ""},
			{"MCP.APIKey", "API key", "Rotating this key invalidates the previous key.", e.MCP.APIKey, ""},
		}},
	}
}

func (w *SettingsWorkspace) element(id string) *document.Element {
	e, _ := w.Doc.GetElementById(id)
	return e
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

func (w *SettingsWorkspace) Update(float64) {
	if w.IsBlurred || w.shortcutCapture != nil {
		return
	}
	if w.reloadRequested && !w.isSettingKeybinding && (w.page == "plugin" || w.page == "keyboard" ||
		w.element("settingsSearch").UI.ToInput().Text() != "") {
		w.refreshPluginSettings()
	}
	kb := &w.Host.Window.Keyboard
	if kb.HasCtrlOrMeta() && kb.KeyDown(hid.KeyboardKeyF) && !kb.HasAlt() && !kb.HasShift() {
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
			w.setHelp(title, e.Attribute("data-help"))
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
		title = "Search results"
		scope = "All settings"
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
