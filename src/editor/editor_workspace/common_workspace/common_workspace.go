/******************************************************************************/
/* common_workspace.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package common_workspace

import (
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

// Match the shell dimensions in editor/ui/base.css for native layouts.
const (
	MenuBarHeight   = 32
	StatusBarHeight = 20
)

type CommonWorkspace struct {
	Host      *engine.Host
	Doc       *document.Document
	UiMan     ui.Manager
	IsBlurred bool
}

func (w *CommonWorkspace) InitializeWithUI(host *engine.Host, htmlPath string, withData any, funcMap map[string]func(*document.Element)) error {
	defer tracing.NewRegion("CommonWorkspace.InitializeWithUI").End()
	w.Host = host
	w.UiMan.Init(host)
	return w.ReloadUI(htmlPath, withData, funcMap)
}

func (w *CommonWorkspace) ReloadUI(htmlPath string, withData any, funcMap map[string]func(*document.Element)) error {
	if w.Doc != nil {
		w.Doc.Destroy()
		w.Doc = nil
	}
	var err error
	w.Doc, err = markup.DocumentFromHTMLAsset(&w.UiMan, htmlPath, withData, funcMap)
	if err == nil {
		editor_theme.StyleNativeControls(w.Doc)
		// Global menus and their popups live in separate documents. Order
		// the workspace below them regardless of when its manager was created.
		w.Doc.GetElementsByTagName("body")[0].UIPanel.SetSortKey(-1)
		w.Doc.Deactivate()
	}
	return err
}

func (w *CommonWorkspace) CommonOpen() {
	defer tracing.NewRegion("CommonWorkspace.CommonOpen").End()
	w.Doc.Activate()
	w.UiMan.EnableUpdate()
}

func (w *CommonWorkspace) CommonClose() {
	defer tracing.NewRegion("CommonWorkspace.CommonClose").End()
	w.Doc.Deactivate()
	// Closing from a palette can skip the final paint pass entirely.
	w.UiMan.Suspend()
}

func (w *CommonWorkspace) Focus() {
	defer tracing.NewRegion("CommonWorkspace.Focus").End()
	w.UiMan.EnableUpdate()
	w.IsBlurred = false
}

func (w *CommonWorkspace) Blur() {
	defer tracing.NewRegion("CommonWorkspace.Blur").End()
	w.UiMan.DisableUpdate()
	w.IsBlurred = true
}

func (w *CommonWorkspace) IsFocusedOnInput() bool {
	return w.UiMan.Group.IsFocusedOnInput()
}

// PrepareForClose commits the last edit through the normal blur handlers.
// A workspace with a nested dialog can return a function to resume it.
func (w *CommonWorkspace) PrepareForClose() func() {
	if w.UiMan.Group.IsFocusedOnInput() {
		w.UiMan.Group.ClearFocus()
	}
	return nil
}

// TypeIcon returns the Material Icons glyph shared by Content, the Stage shelf and the asset selector.
func TypeIcon(name string) string {
	switch name {
	case "Mesh":
		return "\ue9fe"
	case "Material":
		return "\ue3a5"
	case "Music", "Sound":
		return "\ue405"
	case "Texture":
		return "\ue3f4"
	case "SVG":
		return "\ue574" // Geometric shapes
	case "Html", "Kui", "Css", "Shader", "Spv":
		return "\ue86f"
	case "Stage":
		return "\ue564"
	case "Terrain":
		return "\ue3f7"
	case "Font":
		return "\ue262"
	default:
		return "\ue24d"
	}
}

// PositionTooltip keeps a measured tooltip beside the pointer, clear of the
// window edges and status bar.
func PositionTooltip(tooltip *ui.UI) {
	win := tooltip.Host().Window
	p := win.Mouse.ScreenPosition()
	layout := tooltip.Layout()
	size := layout.PixelSize()
	gapX, gapY, statusBarHeight := matrix.Float(win.ScalePixels(10)), matrix.Float(win.ScalePixels(20)), matrix.Float(win.ScalePixels(20))
	x, y := p.X()+gapX, p.Y()+gapY
	if x+size.Width() > matrix.Float(win.Width()) {
		x = max(0, p.X()-size.Width()-gapX)
	}
	if y+size.Height()+statusBarHeight > matrix.Float(win.Height()) {
		y = max(0, p.Y()-size.Height()-gapY)
	}
	layout.SetOffset(float32(x), float32(y))
}

// CommonShutdown tears down the workspace's UI document AND its UI manager.
// Called by a workspace's Shutdown() implementation when the editor disables
// the workspace at runtime. Embedding workspaces should drop any event
// subscriptions before calling this.
//
// The UiMan.Shutdown call is critical: without it, a subsequent re-init
// (when the workspace is re-enabled) would call UiMan.Init a second time,
// adding a second host.UIUpdater callback for the same Manager. Two
// concurrent updates would then race on the same Manager's iteration
// slices and panic with index-out-of-range.
func (w *CommonWorkspace) CommonShutdown() {
	defer tracing.NewRegion("CommonWorkspace.CommonShutdown").End()
	if w.Doc != nil {
		w.Doc.Destroy()
		w.Doc = nil
	}
	w.UiMan.Shutdown()
}

func (w *CommonWorkspace) Update(float64) {}
