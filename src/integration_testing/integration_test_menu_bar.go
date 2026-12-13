//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"os"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/global_interface/menu_bar"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/platform/hid"
)

type menuTestHandler struct {
	menu_bar.MenuBarHandler
	project   project.Project
	bar       menu_bar.MenuBar
	workspace ui.Manager
	blurDepth int
	newStages int
}

func (h *menuTestHandler) Project() *project.Project           { return &h.project }
func (h *menuTestHandler) Settings() *editor_settings.Settings { return &editor_settings.Settings{} }
func (h *menuTestHandler) CreateNewStage()                     { h.newStages++ }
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
		for y := scale(4); y < scale(24); y++ {
			for x := scale(36); x < scale(66); x++ {
				peak = max(peak, img.RGBAAt(x, y).R)
			}
		}
		return peak
	}
	var idle, hovered, exited uint8
	var coversHierarchy, coversTray bool
	host.RunAfterFrames(8, func() {
		idle = fileBrightness(shot())
		move(48, 15) // File
	})
	host.RunAfterFrames(14, func() {
		hovered = fileBrightness(shot())
		move(145, 15) // Create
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
		// Glyphs can cover some pixels, but the row's fill should cover
		// most of each sample where the dropdown overlaps another panel.
		rowVisible := func(area image.Rectangle) bool {
			count := 0
			for y := area.Min.Y; y < area.Max.Y; y++ {
				for x := area.Min.X; x < area.Max.X; x++ {
					if img.RGBAAt(x, y) == (color.RGBA{43, 41, 39, 255}) {
						count++
					}
				}
			}
			return count > area.Dx()*area.Dy()/2
		}
		coversHierarchy = rowVisible(image.Rect(scale(130), scale(34), scale(150), scale(44)))
		content, _ := tray.GetElementById("contentArea")
		trayY := elementBoundsRectangle(host, img.Bounds(), content.UI).Min.Y + scale(12)
		coversTray = trayY >= scale(465) || rowVisible(image.Rect(scale(200), trayY, scale(218), trayY+scale(8)))
		move(48, 15) // Switch to File while Create is open.
	})
	host.RunAfterFrames(34, func() {
		move(100, 39) // New stage, overlapping the hierarchy.
		win.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(36, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(42, func() {
		h.project.FileSystem().Close()
		os.Remove(dir)
		if idle >= 200 || int(hovered) <= int(idle)+20 || exited != idle || !coversHierarchy || !coversTray || h.newStages != 1 || h.blurDepth != 0 {
			panic(fmt.Errorf("menu caption brightness idle/hover/exit %d/%d/%d, covered hierarchy/tray %t/%t, New stage calls %d, remaining blur depth %d", idle, hovered, exited, coversHierarchy, coversTray, h.newStages, h.blurDepth))
		}
		os.Exit(0)
	})
}
