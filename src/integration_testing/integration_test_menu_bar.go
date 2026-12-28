//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"runtime"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/build_dialog"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/global_interface/menu_bar"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type menuTestHandler struct {
	menu_bar.MenuBarHandler
	project   project.Project
	bar       menu_bar.MenuBar
	stage     editor_stage_view.StageView
	workspace ui.Manager
	blurDepth int
	newStages int
	launches  int
	actions   *editor_action.Service
	settings  editor_settings.Settings
}

func (h *menuTestHandler) HistoryLabels() (string, string)         { return "Move Entity", "Rename" }
func (h *menuTestHandler) Actions() *editor_action.Service         { return h.actions }
func (h *menuTestHandler) Project() *project.Project               { return &h.project }
func (h *menuTestHandler) StageView() *editor_stage_view.StageView { return &h.stage }
func (h *menuTestHandler) Settings() *editor_settings.Settings     { return &h.settings }
func (h *menuTestHandler) WorkspaceSelected(id string)             { h.bar.SetActiveTab(id) }
func (h *menuTestHandler) CreateNewStage()                         { h.newStages++ }
func (h *menuTestHandler) BuildAndRunCurrentStage() {
	h.launches++
	h.bar.SetRunStageProgress("Saving...")
}
func (h *menuTestHandler) BlurInterface() {
	h.blurDepth++
	if h.blurDepth == 1 {
		h.bar.Blur()
		h.workspace.DisableUpdate()
	}
}
func (h *menuTestHandler) FocusInterface() {
	h.blurDepth = max(0, h.blurDepth-1)
	if h.blurDepth == 0 {
		h.bar.Focus()
		h.workspace.EnableUpdate()
	}
}

func init() { tests["menu-bar"] = testMenuBar }

func testMenuBar(host *engine.Host) {
	h := new(menuTestHandler)
	h.actions = editor_action.NewService()
	var buildDoc *document.Document
	var dialog *build_dialog.Dialog
	var requests []build_dialog.Request
	if err := h.actions.Register(editor_action.Definition{
		ID: "editor.openBuild", Label: "Build...", DefaultBindings: []editor_action.ActionBinding{{
			Action: "editor.openBuild", Enabled: true, Chord: editor_action.KeyChord{CtrlOrMeta: true, Keys: []int{int(hid.KeyboardKeyB)}},
		}},
	}, func(editor_action.Context, editor_action.Request) editor_action.Result {
		markup.InspectDocument = func(_ string, doc *document.Document) { buildDoc = doc }
		defer func() { markup.InspectDocument = nil }()
		h.BlurInterface()
		var err error
		dialog, err = build_dialog.Show(host, build_dialog.Config{
			OnClose: h.FocusInterface, Remember: func(string) {},
			Start: func(r build_dialog.Request) (string, error) {
				requests = append(requests, r)
				return "build-test", nil
			},
		})
		if err != nil {
			panic(err)
		}
		return editor_action.Success("opened")
	}, nil); err != nil {
		panic(err)
	}
	h.settings.ActionBindings = []editor_action.ActionBinding{{Action: "editor.openBuild", Enabled: true, Chord: editor_action.KeyChord{Alt: true, Keys: []int{int(hid.KeyboardKeyB)}}}}
	// Opening File reads the project's engine configuration.
	dir, err := os.MkdirTemp("", "kaiju-menu-bar-*")
	if err != nil {
		panic(err)
	}
	h.project.FileSystem().Root, err = os.OpenRoot(dir)
	if err != nil {
		panic(err)
	}
	if err := h.bar.Initialize(host, h); err != nil {
		panic(err)
	}
	var menu *document.Document
	markup.InspectDocument = func(_ string, doc *document.Document) { menu = doc }
	h.bar.RebuildWorkspaceTabs([]menu_bar.WorkspaceTab{
		{ID: "stage", DisplayName: "Stage"},
		{ID: "content", DisplayName: "Content"},
		{ID: "vfx", DisplayName: "VFX"},
		{ID: "material", DisplayName: "Materials"},
		{ID: "ui", DisplayName: "UI"},
		{ID: "settings", DisplayName: "Settings"},
		{ID: "scripting", DisplayName: "Scripting"},
	}, "stage")
	markup.InspectDocument = nil
	contentTab, _ := menu.GetElementById("tab_content")
	// Stage creates its independent panel documents after the global menu.
	// Their backgrounds overlap the left side of the dropdown.
	h.workspace.Init(host)
	hierarchy, err := markup.DocumentFromHTMLAsset(&h.workspace, "editor/ui/workspace/stage_workspace_hierarchy.go.html", nil, stageHierarchyNoopFuncs())
	if err != nil {
		panic(err)
	}
	if err := populateStageHierarchyMock(hierarchy); err != nil {
		panic(err)
	}
	sidebar, _ := hierarchy.GetElementById("hierarchyArea")
	hierarchy.SetElementClasses(sidebar, "sideBarStandard")
	tray, err := markup.DocumentFromHTMLAsset(&h.workspace, "editor/ui/workspace/stage_workspace_content.go.html", stageViewportUIData(), stageHierarchyNoopFuncs())
	if err != nil {
		panic(err)
	}
	hideStageTrayOverlays(tray)
	win := host.Window
	scale := func(px int) int { return int(float32(px) * host.UIScale()) }
	move := func(x, y int) {
		win.Mouse.SetPosition(float32(scale(x)), float32(scale(y)), float32(win.Width()), float32(win.Height()))
	}
	shot := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	fileBrightness := func(img *image.RGBA) uint8 {
		var peak uint8
		rect := elementBoundsRectangle(host, img.Bounds(), menu.GetElementsByClass("menuEntry")[0].UI).Inset(2)
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				peak = max(peak, img.RGBAAt(x, y).R)
			}
		}
		return peak
	}
	fillColor := func(c matrix.Color) color.RGBA {
		p := c.AsColor8()
		return color.RGBA{p[0], p[1], p[2], p[3]}
	}
	var idle, hovered, exited uint8
	var coversHierarchy, coversTray bool
	checkTabs := func(img *image.RGBA, active string) {
		for _, tab := range menu.GetElementsByGroup("tabs") {
			id := tab.Attribute("data-workspace-id")
			rect := elementBoundsRectangle(host, img.Bounds(), tab.UI)
			// Sample the padding to avoid the rounded corners and text.
			fill := img.RGBAAt(rect.Min.X+scale(4), rect.Min.Y+rect.Dy()/2)
			want := fillColor(editor_theme.Base)
			if id == active {
				want = fillColor(editor_theme.Header)
			}
			if fill != want || tab.HasClass("tabSelected") != (id == active) {
				panic(fmt.Sprintf("active %s, tab %s at %v has fill %v and classes %v", active, id, rect, fill, tab.ClassList()))
			}
		}
	}
	host.RunAfterFrames(4, func() { move(2, 2) })
	host.RunAfterFrames(7, func() {
		checkTabs(shot(), "stage")
		h.bar.SetTabUnsaved("content", true)
		if contentTab.InnerLabel().Text() != "Content •" {
			panic("missing unsaved tab indicator")
		}
		contentTab.UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(10, func() {
		img := shot()
		checkTabs(img, "content")
		h.bar.SetTabUnsaved("content", false)
		if contentTab.InnerLabel().Text() != "Content" {
			panic("unsaved tab indicator remained after save")
		}
		idle = fileBrightness(img)
		moveToPaintedCenter(host, menu.GetElementsByClass("menuEntry")[0].UI) // File
	})
	host.RunAfterFrames(14, func() {
		hovered = fileBrightness(shot())
		moveToPaintedCenter(host, menu.GetElementsByClass("menuEntry")[2].UI) // Create
	})
	host.RunAfterFrames(20, func() {
		exited = fileBrightness(shot())
		win.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(22, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(28, func() {
		img := shot()
		if err := writeScreenshotImage(img, "integration_test_menu_bar.png"); err != nil {
			panic(err)
		}
		shortcut, _ := menu.GetElementById("buildShortcut")
		if shortcut.InnerLabel().Text() != "Alt+B" {
			panic("menu shortcut did not follow settings: " + shortcut.InnerLabel().Text())
		}
		// Glyphs can cover some pixels, but the row's fill should cover
		// most of each sample where the dropdown overlaps another panel.
		rowVisible := func(area image.Rectangle) bool {
			count := 0
			for y := area.Min.Y; y < area.Max.Y; y++ {
				for x := area.Min.X; x < area.Max.X; x++ {
					if img.RGBAAt(x, y) == fillColor(editor_theme.Header) {
						count++
					}
				}
			}
			return count > area.Dx()*area.Dy()/2
		}
		coversHierarchy = rowVisible(image.Rect(scale(135), scale(47), scale(147), scale(57)))
		content, _ := tray.GetElementById("contentArea")
		trayY := elementBoundsRectangle(host, img.Bounds(), content.UI).Min.Y + scale(12)
		coversTray = trayY >= scale(465) || rowVisible(image.Rect(scale(200), trayY, scale(218), trayY+scale(8)))
		moveToPaintedCenter(host, menu.GetElementsByClass("menuEntry")[1].UI) // Edit
	})
	host.RunAfterFrames(30, func() {
		for id, want := range map[string]string{"menuUndo": "Undo Move Entity", "menuRedo": "Redo Rename"} {
			entry, ok := menu.GetElementById(id)
			if !ok || !entry.UI.IsActive() || entry.InnerLabel().Text() != want {
				panic("incorrect history label for " + id)
			}
		}
		moveToPaintedCenter(host, menu.GetElementsByClass("menuEntry")[0].UI) // Switch to File.
	})
	// Let the File menu process hover before pressing New stage.
	host.RunAfterFrames(32, func() { move(100, 56) })
	host.RunAfterFrames(34, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(36, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(42, func() {
		opened := false
		h.stage.OnOpenDisplay = func() { opened = true }
		for _, el := range menu.Elements {
			if el.Attribute("data-target") == "viewPopup" {
				el.UI.ExecuteEvent(ui.EventTypeClick)
				break
			}
		}
		display, ok := menu.GetElementById("viewportDisplay")
		if !ok || !display.UI.Entity().IsActive() {
			panic("missing Viewport Display menu entry")
		}
		display.UI.ExecuteEvent(ui.EventTypeClick)
		if !opened {
			panic("View menu did not open Viewport Display")
		}
		h.project.FileSystem().Close()
		os.Remove(dir)
		if idle >= 235 || int(hovered) <= int(idle)+20 || exited != idle || !coversHierarchy || !coversTray || h.newStages != 1 || h.blurDepth != 0 {
			panic(fmt.Errorf("menu caption brightness idle/hover/exit %d/%d/%d, covered hierarchy/tray %t/%t, New stage calls %d, remaining blur depth %d", idle, hovered, exited, coversHierarchy, coversTray, h.newStages, h.blurDepth))
		}
		h.bar.SetActiveTab("stage")
		if win.Width() <= scale(1100) {
			win.SetSize(scale(1280), win.Height())
		}
	})

	run, _ := menu.GetElementById("runStage")
	icon, _ := menu.GetElementById("runStageIcon")
	label, _ := menu.GetElementById("runStageLabel")
	var idleBounds image.Rectangle
	checkRun := func(want string) {
		img := shot()
		bounds := elementBoundsRectangle(host, img.Bounds(), run.UI)
		if idleBounds.Empty() {
			idleBounds = bounds
		}
		busy := want != "Run stage"
		glyph, fill := "\ue037", editor_theme.Red
		if busy {
			glyph, fill = "\ue88b", editor_theme.Selected
		}
		pixel := img.RGBAAt(bounds.Min.X+scale(4), bounds.Min.Y+bounds.Dy()/2)
		if bounds != idleBounds || run.HasClass("busy") != busy || icon.InnerLabel().Text() != glyph ||
			label.InnerLabel().Text() != want || pixel != fillColor(fill) {
			panic(fmt.Sprintf("expected %q at %v, got %q %q at %v with fill %v", want, idleBounds,
				icon.InnerLabel().Text(), label.InnerLabel().Text(), bounds, pixel))
		}
		if want == "Building..." {
			if err := writeScreenshotImage(img, "integration_test_run_stage.png"); err != nil {
				panic(err)
			}
		}
	}
	host.RunAfterFrames(47, func() {
		checkRun("Run stage")
		moveToPaintedCenter(host, run.UI)
	})
	host.RunAfterFrames(50, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(52, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(55, func() {
		checkRun("Saving...")
		run.UI.ExecuteEvent(ui.EventTypeClick)
		if h.launches != 1 {
			panic("Run stage accepted a repeated click")
		}
		h.bar.SetRunStageProgress("Building...")
	})
	host.RunAfterFrames(59, func() {
		checkRun("Building...")
		h.bar.SetActiveTab("content")
		h.bar.SetRunStageProgress("Launching...")
	})
	host.RunAfterFrames(62, func() { h.bar.SetActiveTab("stage") })
	host.RunAfterFrames(66, func() {
		checkRun("Launching...")
		move(2, 2)
		h.bar.SetRunStageProgress("")
	})
	host.RunAfterFrames(70, func() {
		checkRun("Run stage")
		run.UI.ExecuteEvent(ui.EventTypeClick)
		if h.launches != 2 {
			panic("Run stage remained disabled")
		}
		h.bar.SetRunStageProgress("")
		moveToPaintedCenter(host, menu.GetElementsByClass("menuEntry")[0].UI)
	})
	host.RunAfterFrames(73, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(75, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(79, func() {
		entry, _ := menu.GetElementById("openBuild")
		moveToPaintedCenter(host, entry.UI)
	})
	host.RunAfterFrames(82, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(84, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	control := func(id string) *document.Element {
		if buildDoc == nil {
			panic("File > Build did not open")
		}
		el, ok := buildDoc.GetElementById(id)
		if !ok {
			panic("missing build control " + id)
		}
		return el
	}
	host.RunAfterFrames(90, func() {
		if control("platform").UI.ToSelect().Value() != runtime.GOOS || !control("debug").HasClass("active") || h.blurDepth != 1 {
			panic("wrong build defaults or modal focus")
		}
		if err := writeScreenshotImage(shot(), "integration_test_build.png"); err != nil {
			panic(err)
		}
		control("platform").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(94, func() {
		platform := control("platform").UI.ToSelect()
		if !platform.IsOpen() {
			panic("platform list did not open")
		}
		if err := writeScreenshotImage(shot(), "integration_test_build_targets.png"); err != nil {
			panic(err)
		}
		platform.PickOptionByLabel("Web")
	})
	host.RunAfterFrames(98, func() {
		if !control("release").HasClass("active") || !control("run").UI.IsDisabled() {
			panic("Web should require Release and disable Run")
		}
		control("platform").UI.ToSelect().PickOption(0)
	})
	host.RunAfterFrames(102, func() {
		moveToPaintedCenter(host, control("open").UI)
	})
	host.RunAfterFrames(105, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(107, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(111, func() {
		control("run").UI.ExecuteEvent(ui.EventTypeClick)
		if len(requests) != 1 || requests[0].Action != build_dialog.Open || !control("build").UI.IsDisabled() {
			panic(fmt.Sprintf("unexpected build requests: %+v", requests))
		}
		dialog.Progress("Building...")
	})
	host.RunAfterFrames(115, func() {
		if control("status").InnerLabel().Text() != "Building..." {
			panic("missing build progress")
		}
		dialog.Finish("Could not open the output folder.", false, true)
	})
	host.RunAfterFrames(119, func() {
		control("open").UI.ExecuteEvent(ui.EventTypeClick)
		if len(requests) != 2 || requests[1].RetryID != "build-test" {
			panic("expected a folder retry")
		}
		dialog.Finish("", false, false)
	})
	host.RunAfterFrames(123, func() {
		if h.blurDepth != 0 {
			panic("successful build did not release focus")
		}
		os.Exit(0)
	})
}
