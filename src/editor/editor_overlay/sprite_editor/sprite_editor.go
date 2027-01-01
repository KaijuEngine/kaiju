/******************************************************************************/
/* sprite_editor.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package sprite_editor

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"kaijuengine.com/localization"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type TabMode string

const (
	TabNineSlice       TabMode = "nineslice"
	TabSprites         TabMode = "sprites"
	TabAnimations      TabMode = "animations"
	spriteListPageSize         = 30
)

type Config struct {
	TextureName string
	TextureData []byte
	Filter      textures.Filter
	InitialMeta *textures.TextureMeta
	InitialTab  TabMode
	OnSave      func(meta *textures.TextureMeta)
	OnCancel    func()
}

type templateData struct {
	Title      string
	Dimensions string
}

type SpriteEditorOverlay struct {
	host           *engine.Host
	doc            *document.Document
	uiMan          ui.Manager
	config         Config
	meta           *textures.TextureMeta
	img            *image.NRGBA
	tex            *rendering.Texture
	checkerTex     *rendering.Texture
	darkTex        *rendering.Texture
	previewTex     *rendering.Texture
	overlayTex     *rendering.Texture
	overlayPix     []byte
	overlayW       int
	overlayH       int
	overlayDirty   bool
	tab            TabMode
	zoom           float32
	pan            matrix.Vec2
	showChecker    bool
	sliceScope     string // "texture" or "sprite"
	sliceDrag      *sliceDrag
	previewPreset  string // "wide", "tall", "box"
	selectedSprite int
	spritePage     int
	multiSelected  map[int]bool
	selectedAnim   int
	animPlaying    bool
	animElapsed    float64
	animLastFrame  int
	bgColor        color.NRGBA
	eyedropperOn   bool
	dragMode       string // "", "pan", "sliceTop", "sliceRight", "sliceBottom", "sliceLeft", "marquee", "marqueeSelect", "marqueeDeselect"
	dragStart      matrix.Vec2
	dragStartPan   matrix.Vec2
	marqueeStartPx [2]int
	marqueeCurPx   [2]int
	pressedBoxIdx  int
	history        spriteEditorHistory
	updateId       engine.UpdateId
	keyCbId        hid.KeyCallbackId
	closed         bool
}

func Show(host *engine.Host, cfg Config) (*SpriteEditorOverlay, error) {
	defer tracing.NewRegion("sprite_editor.Show").End()
	decoded, _, err := textures.DecodeImage(cfg.TextureData)
	if err != nil {
		return nil, fmt.Errorf("decoding texture image: %w", err)
	}
	b := decoded.Bounds()
	nrgba, ok := decoded.(*image.NRGBA)
	if !ok || b.Min != (image.Point{}) {
		nrgba = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(nrgba, nrgba.Bounds(), decoded, b.Min, draw.Src)
	}

	meta := cfg.InitialMeta.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	tab := cfg.InitialTab
	if tab == "" {
		if meta.IsSprite && len(meta.Sprites) > 0 {
			tab = TabSprites
		} else {
			tab = TabNineSlice
		}
	}

	o := &SpriteEditorOverlay{
		host:           host,
		config:         cfg,
		meta:           meta,
		img:            nrgba,
		tab:            tab,
		zoom:           1,
		showChecker:    true,
		sliceScope:     "texture",
		previewPreset:  "wide",
		selectedSprite: -1,
		multiSelected:  make(map[int]bool),
		selectedAnim:   -1,
		animPlaying:    true,
		animLastFrame:  -1,
		bgColor:        nrgba.NRGBAAt(0, 0),
		pressedBoxIdx:  -1,
	}
	if len(meta.Sprites) > 0 {
		o.selectedSprite = 0
		o.multiSelected[0] = true
	}
	if len(meta.Animations) > 0 {
		o.selectedAnim = 0
	}

	o.uiMan.Init(host)
	data := templateData{
		Title:      host.Messages.Label("editor.content.spriteEditor", "Sprite & Nine-Slice Editor") + " — " + cfg.TextureName,
		Dimensions: fmt.Sprintf("%dx%d px", nrgba.Bounds().Dx(), nrgba.Bounds().Dy()),
	}
	o.doc, err = markup.DocumentFromHTMLAsset(&o.uiMan, "editor/ui/overlay/sprite_editor.go.html", data, o.callbacks())
	if err != nil {
		return nil, err
	}

	// Build GPU textures for the main canvas and checkerboard backdrop.
	filter := cfg.Filter
	tex, err := host.TextureCache().InsertRawTexture(textures.GenerateUniqueTextureKey, cfg.TextureData, 0, 0, filter)
	if err != nil {
		o.doc.Destroy()
		return nil, err
	}
	o.tex = tex
	o.checkerTex = o.buildCheckerTexture()
	o.darkTex = o.buildSolidTexture(color.NRGBA{R: 18, G: 21, B: 26, A: 255})

	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		o.tex.DelayedCreate(device)
		if o.checkerTex != nil {
			o.checkerTex.DelayedCreate(device)
		}
		if o.darkTex != nil {
			o.darkTex.DelayedCreate(device)
		}
	})

	canvasTex := o.el("canvasTex")
	canvasTex.UIPanel.SetBackground(o.tex)
	canvasTex.UI.ShaderData().BorderLen = matrix.Vec2Zero()
	if o.checkerTex != nil {
		bg := o.el("canvasBg")
		bg.UIPanel.SetColor(matrix.ColorWhite())
		bg.UIPanel.SetBackground(o.checkerTex)
		bg.UI.ShaderData().BorderLen = matrix.Vec2Zero()
	}

	o.el("spriteListRowTemplate").UI.Hide()
	o.el("animListRowTemplate").UI.Hide()
	o.el("animFrameRowTemplate").UI.Hide()
	o.el("marqueeWidthTag").UI.Hide()
	o.el("marqueeHeightTag").UI.Hide()
	o.el("nsScale").UI.ToInput().SetSubmitOnBlur(true)

	o.syncAllUI()
	o.updateId = host.Updater.AddUpdate(o.update)
	o.keyCbId = host.Window.Keyboard.AddKeyCallback(o.onKey)
	host.RunAfterFrames(2, func() {
		if !o.closed {
			o.zoomFit(nil)
		}
	})
	return o, nil
}

func (o *SpriteEditorOverlay) callbacks() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"selectTabNineSlice":     func(*document.Element) { o.setTab(TabNineSlice) },
		"selectTabSprites":       func(*document.Element) { o.setTab(TabSprites) },
		"selectTabAnimations":    func(*document.Element) { o.setTab(TabAnimations) },
		"zoomIn":                 o.zoomIn,
		"zoomOut":                o.zoomOut,
		"zoomFit":                o.zoomFit,
		"toggleCanvasBg":         o.toggleCanvasBg,
		"clickUndo":              func(*document.Element) { o.undo() },
		"clickRedo":              func(*document.Element) { o.redo() },
		"toggleIsSprite":         o.toggleIsSprite,
		"resetPPU":               o.resetPPU,
		"changePPU":              o.changePPU,
		"changeSliceScope":       o.changeSliceScope,
		"toggleNineSlice":        o.toggleNineSlice,
		"changeNineSliceInput":   o.changeNineSliceInput,
		"changeDisplayScale":     o.changeDisplayScale,
		"previewWide":            func(*document.Element) { o.setPreviewPreset("wide") },
		"previewTall":            func(*document.Element) { o.setPreviewPreset("tall") },
		"previewBox":             func(*document.Element) { o.setPreviewPreset("box") },
		"changeDetectMode":       o.changeDetectMode,
		"toggleEyedropper":       o.toggleEyedropper,
		"runAutoDetect":          o.runAutoDetect,
		"runGridSlice":           o.runGridSlice,
		"joinSelectedSprites":    o.joinSelectedSprites,
		"createClipFromSelected": o.createClipFromSelected,
		"selectSpriteRow":        o.selectSpriteRow,
		"dblClickSpriteRow":      o.dblClickSpriteRow,
		"spritePagePrev":         o.spritePagePrev,
		"spritePageNext":         o.spritePageNext,
		"editSelectedSprite":     o.editSelectedSprite,
		"pivotCenter":            func(*document.Element) { o.setSelectedPivot(0.5, 0.5) },
		"pivotBottom":            func(*document.Element) { o.setSelectedPivot(0.5, 1.0) },
		"deleteSelectedSprite":   o.deleteSelectedSprite,
		"newAnimClip":            o.newAnimClip,
		"selectAnimRow":          o.selectAnimRow,
		"editSelectedAnim":       o.editSelectedAnim,
		"toggleAnimPlay":         o.toggleAnimPlay,
		"addSelectedToAnim":      o.addSelectedToAnim,
		"addAllToAnim":           o.addAllToAnim,
		"moveFrameUp":            o.moveFrameUp,
		"moveFrameDown":          o.moveFrameDown,
		"removeAnimFrame":        o.removeAnimFrame,
		"deleteSelectedAnim":     o.deleteSelectedAnim,
		"clickCancel":            o.clickCancel,
		"clickSave":              o.clickSave,
	}
}

func (o *SpriteEditorOverlay) el(id string) *document.Element {
	e, _ := o.doc.GetElementById(id)
	return e
}

func (o *SpriteEditorOverlay) Close() {
	if o.closed {
		return
	}
	o.closed = true
	if o.updateId != 0 {
		o.host.Updater.RemoveUpdate(&o.updateId)
		o.updateId = 0
	}
	if o.keyCbId != 0 {
		o.host.Window.Keyboard.RemoveKeyCallback(o.keyCbId)
		o.keyCbId = 0
	}
	if o.doc != nil {
		o.doc.Destroy()
		o.doc = nil
	}
}

func (o *SpriteEditorOverlay) onKey(key int, state hid.KeyState) {
	if o.closed || state != hid.KeyStateDown {
		return
	}
	if key == hid.KeyboardKeyEscape {
		if o.sliceDrag != nil {
			o.finishSliceDrag(false)
			return
		}
		if o.eyedropperOn {
			o.eyedropperOn = false
			o.updateCanvasHint()
			return
		}
		o.clickCancel(nil)
		return
	}
	if o.sliceDrag != nil || o.uiMan.Group.IsFocusedOnInput() {
		return
	}
	kb := &o.host.Window.Keyboard
	if kb.HasCtrlOrMeta() && !kb.HasAlt() {
		switch key {
		case hid.KeyboardKeyZ:
			if kb.HasShift() {
				o.redo()
			} else {
				o.undo()
			}
			return
		case hid.KeyboardKeyY:
			o.redo()
			return
		}
	}
	if kb.HasCtrlOrMeta() || kb.HasAlt() {
		return
	}
	if key == hid.KeyboardKeyF && (o.tab == TabSprites || o.tab == TabAnimations) {
		o.focusSelectedSprites()
		return
	}
	if o.tab != TabSprites {
		return
	}
	switch key {
	case hid.KeyboardKeyDelete:
		o.deleteSelectedSprite(nil)
	case hid.KeyboardKeyJ:
		o.joinSelectedSprites(nil)
	}
}

func (o *SpriteEditorOverlay) setStatus(msg string) {
	if el := o.el("statusText"); el != nil {
		el.InnerLabel().SetText(msg)
	}
}

func (o *SpriteEditorOverlay) SetTab(tab TabMode) {
	o.setTab(tab)
}

func (o *SpriteEditorOverlay) setTab(tab TabMode) {
	if o.sliceDrag != nil {
		o.finishSliceDrag(false)
	}
	o.tab = tab
	o.eyedropperOn = false
	for _, pair := range []struct {
		mode  TabMode
		btn   string
		panel string
	}{
		{TabNineSlice, "tabNineSlice", "panelNineSlice"},
		{TabSprites, "tabSprites", "panelSprites"},
		{TabAnimations, "tabAnimations", "panelAnimations"},
	} {
		active := pair.mode == tab
		if active {
			o.doc.SetElementClassesWithoutApply(o.el(pair.btn), "tabBtn", "active")
		} else {
			o.doc.SetElementClassesWithoutApply(o.el(pair.btn), "tabBtn")
		}
		o.doc.ApplySubtreeStyles(o.el(pair.btn))
		o.el(pair.panel).UI.SetVisibility(active)
	}
	o.updateCanvasHint()
	o.layoutCanvas()
	if tab == TabNineSlice {
		o.refreshNineSliceUI()
	} else if tab == TabAnimations {
		o.refreshAnimPreviewFrame(true)
	}
}

func (o *SpriteEditorOverlay) updateCanvasHint() {
	hint := ""
	switch o.tab {
	case TabNineSlice:
		hint = o.host.Messages.Label("editor.content.dragRedHandlesInwardToSetBordersOr", "Drag red handles inward to set borders, or back to the edge to clear. Middle-drag or right-drag to pan.")
	case TabSprites:
		if o.eyedropperOn {
			hint = o.host.Messages.Label("editor.content.clickAnyPixelOnTheTextureToSample", "Click any pixel on the texture to sample the background color (Esc to cancel).")
		} else {
			hint = o.host.Messages.Label("editor.content.dragBoxHoldSpaceToRepositionShiftDrag", "Drag box (hold Space to reposition) • Shift+drag select • Ctrl+drag deselect • F focus • J join • Del remove")
		}
	case TabAnimations:
		hint = o.host.Messages.Label("editor.content.selectSpritesOnTheCanvasOrClickAll", "Select sprites on the canvas or click '+ All' to populate animation frames.")
	}
	if el := o.el("canvasHint"); el != nil {
		el.InnerLabel().SetText(hint)
	}
}

func (o *SpriteEditorOverlay) syncAllUI() {
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(o.meta.IsSprite)
	o.syncPPU()
	o.updateDetectModeUI()
	o.updateBgSwatch()
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.refreshNineSliceUI()
	o.setTab(o.tab)
}

func (o *SpriteEditorOverlay) toggleIsSprite(e *document.Element) {
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.toggle", "toggle sprite"))
	o.meta.IsSprite = e.UI.ToCheckbox().IsChecked()
	if o.meta.IsSprite {
		o.setStatus(o.host.Messages.Label("editor.content.textureMarkedAsSprite", "Texture marked as Sprite"))
	} else {
		o.setStatus(o.host.Messages.Label("editor.content.textureSetToStandardMode", "Texture set to standard mode"))
	}
}

func (o *SpriteEditorOverlay) syncPPU() {
	label := o.host.Messages.Label("editor.content.projectPpu", "Project PPU")
	if o.meta.PixelsPerUnit > 0 {
		label = o.host.Messages.Label("editor.content.overridePpu", "Override PPU")
	}
	o.el("ppuSource").InnerLabel().SetText(label)
	value := o.meta.ResolvePPU(o.host.PixelsPerUnit())
	o.el("ppuInput").UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(value), 'f', -1, 32))
}

func (o *SpriteEditorOverlay) resetPPU(*document.Element) {
	if o.meta.PixelsPerUnit != 0 {
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.inherit", "inherit project PPU"))
		o.meta.PixelsPerUnit = 0
		o.syncPPU()
		o.setStatus(o.host.Messages.Label("editor.content.usingProjectPixelsPerUnit", "Using project pixels per unit"))
	}
}

func (o *SpriteEditorOverlay) changePPU(e *document.Element) {
	v, err := strconv.ParseFloat(strings.TrimSpace(e.UI.ToInput().Text()), 32)
	if err != nil || !textures.ValidPPU(float32(v)) {
		o.setStatus(o.host.Messages.Label("editor.content.pixelsPerUnitMustBePositive", "Pixels per unit must be positive"))
	} else if float32(v) != o.meta.PixelsPerUnit {
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.changePPU", "change PPU"))
		o.meta.PixelsPerUnit = float32(v)
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.ppu", "Texture PPU {value}. Click Override PPU to restore the project value.", localization.Args{"value": strconv.FormatFloat(v, 'f', -1, 32)}))
	}
	o.syncPPU()
}

func (o *SpriteEditorOverlay) activeNineSlicePtr() **textures.NineSlice {
	if o.sliceScope == "sprite" && o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites) {
		return &o.meta.Sprites[o.selectedSprite].NineSlice
	}
	return &o.meta.NineSlice
}

func (o *SpriteEditorOverlay) activeNineSliceBounds() image.Rectangle {
	if o.sliceScope == "sprite" && o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites) {
		sp := o.meta.Sprites[o.selectedSprite]
		return image.Rect(sp.X, sp.Y, sp.X+sp.Width, sp.Y+sp.Height)
	}
	return o.img.Bounds()
}

func (o *SpriteEditorOverlay) changeSliceScope(e *document.Element) {
	val := e.UI.ToSelect().Value()
	if val == "sprite" && (o.selectedSprite < 0 || o.selectedSprite >= len(o.meta.Sprites)) {
		o.sliceScope = "texture"
		e.UI.ToSelect().PickOptionByLabelWithoutEvent("texture")
		o.setStatus(o.host.Messages.Label("editor.content.selectASpriteFirstToEditPerSprite", "Select a sprite first to edit per-sprite nine-slice"))
	} else {
		o.sliceScope = val
	}
	o.refreshNineSliceUI()
	o.layoutCanvas()
}

func (o *SpriteEditorOverlay) toggleNineSlice(e *document.Element) {
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.toggleSlice", "toggle nine-slice"))
	ptr := o.activeNineSlicePtr()
	if e.UI.ToCheckbox().IsChecked() {
		if *ptr == nil || !(*ptr).HasBorders() {
			b := o.activeNineSliceBounds()
			defX := max(1, b.Dx()/4)
			defY := max(1, b.Dy()/4)
			*ptr = &textures.NineSlice{Left: defX, Right: defX, Top: defY, Bottom: defY}
		}
	} else {
		*ptr = nil
	}
	o.refreshNineSliceUI()
	o.layoutCanvas()
}

func (o *SpriteEditorOverlay) sliceOptions() textures.NineSlice {
	repeat := o.el("nsRepeat").UI.ToSelect().Value()
	if repeat == "stretch" {
		repeat = ""
	}
	return textures.NineSlice{
		OmitCenter:           !o.el("nsFill").UI.ToCheckbox().IsChecked(),
		Repeat:               repeat,
		DisplayScale:         o.currentSlice().DisplayScale,
		PreserveTransparency: o.el("nsPreserve").UI.ToCheckbox().IsChecked(),
	}
}

func (o *SpriteEditorOverlay) changeDisplayScale(e *document.Element) {
	if o.sliceScope != "texture" {
		return
	}
	ns := o.meta.NineSlice
	text, percent := strings.CutSuffix(strings.TrimSpace(e.UI.ToInput().Text()), "%")
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), ",", "."), 64)
	if percent {
		v /= 100
	}
	scale := float32(v)
	switch {
	case !ns.HasBorders():
		o.setStatus(o.host.Messages.Label("editor.content.enableNineSlicingOrSetAnInsetFirst", "Enable nine-slicing or set an inset first."))
	case err != nil || !(scale > 0) || matrix.IsInf(scale, 0):
		o.setStatus(o.host.Messages.Label("editor.content.displayScaleMustBeAPositiveNumberOr", "Display scale must be a positive number or percentage."))
	case scale != ns.EffectiveDisplayScale():
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.scale", "change display scale"))
		if scale == 1 {
			scale = 0 // Omit the default in saved metadata.
		}
		ns.DisplayScale = scale
		o.updateNineSlicePreview()
	}
	o.syncSliceBorders(o.currentSlice())
}

func (o *SpriteEditorOverlay) changeNineSliceInput(*document.Element) {
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.editSlice", "edit nine-slice"))
	b := o.activeNineSliceBounds()
	parseInt := func(id string, limit int) int {
		v, _ := strconv.Atoi(strings.TrimSpace(o.el(id).UI.ToInput().Text()))
		return max(0, min(limit, v))
	}
	ns := o.sliceOptions()
	ns.Left = parseInt("nsLeft", b.Dx())
	ns.Right = parseInt("nsRight", b.Dx())
	ns.Top = parseInt("nsTop", b.Dy())
	ns.Bottom = parseInt("nsBottom", b.Dy())
	ptr := o.activeNineSlicePtr()
	if ns.HasBorders() {
		*ptr = &ns
	} else {
		*ptr = nil
	}
	o.syncSliceOptions(ns)
	o.layoutCanvas()
	o.updateNineSlicePreview()
}

func (o *SpriteEditorOverlay) setPreviewPreset(preset string) {
	o.previewPreset = preset
	for _, pair := range []struct{ key, id string }{
		{"wide", "nsPrevWide"},
		{"tall", "nsPrevTall"},
		{"box", "nsPrevBox"},
	} {
		if pair.key == preset {
			o.doc.SetElementClassesWithoutApply(o.el(pair.id), "active")
		} else {
			o.doc.SetElementClassesWithoutApply(o.el(pair.id))
		}
	}
	o.doc.ApplyStyles()
	o.updateNineSlicePreview()
}

func (o *SpriteEditorOverlay) refreshNineSliceUI() {
	hasSprite := o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites)
	o.el("sliceScopeRow").UI.SetVisibility(hasSprite)
	if !hasSprite {
		o.sliceScope = "texture"
	}
	ns := o.currentSlice()
	o.el("nsScaleRow").UI.SetVisibility(o.sliceScope == "texture")
	o.syncSliceBorders(ns)
	o.el("nsFill").UI.ToCheckbox().SetCheckedWithoutEvent(!ns.OmitCenter)
	rep := ns.Repeat
	if rep == "" {
		rep = "stretch"
	}
	o.el("nsRepeat").UI.ToSelect().PickOptionByLabelWithoutEvent(rep)
	o.updateNineSlicePreview()
}

func (o *SpriteEditorOverlay) currentSlice() textures.NineSlice {
	if o.sliceDrag != nil {
		return o.sliceDrag.current
	}
	if ns := *o.activeNineSlicePtr(); ns != nil {
		return *ns
	}
	return textures.NineSlice{}
}

func (o *SpriteEditorOverlay) syncSliceOptions(ns textures.NineSlice) {
	o.el("nsEnabled").UI.ToCheckbox().SetCheckedWithoutEvent(ns.HasBorders())
	o.el("nsPreserveRow").UI.SetVisibility(o.sliceScope == "texture" && ns.HasBorders())
	o.el("nsPreserve").UI.ToCheckbox().SetCheckedWithoutEvent(ns.HasBorders() && ns.PreserveTransparency)
}

func (o *SpriteEditorOverlay) syncSliceBorders(ns textures.NineSlice) {
	o.syncSliceOptions(ns)
	o.el("nsScale").UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(ns.EffectiveDisplayScale()), 'f', -1, 32))
	o.el("nsLeft").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(ns.Left))
	o.el("nsRight").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(ns.Right))
	o.el("nsTop").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(ns.Top))
	o.el("nsBottom").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(ns.Bottom))
}

func (o *SpriteEditorOverlay) updateNineSlicePreview() {
	prevEl := o.el("nineSlicePreview")
	noteEl := o.el("nsPreviewNote")
	ns := o.currentSlice()
	if !ns.HasBorders() {
		prevEl.UI.Hide()
		noteEl.InnerLabel().SetText(o.host.Messages.Label("editor.content.dragARedHandleInwardToPreviewNine", "Drag a red handle inward to preview nine-slicing."))
		return
	}
	pw, ph := float32(236), float32(64)
	switch o.previewPreset {
	case "tall":
		pw, ph = 84, 114
	case "box":
		pw, ph = 140, 108
	}
	srcRect := o.activeNineSliceBounds()
	srcImg := o.img.SubImage(srcRect).(*image.NRGBA)
	bi := paint.BackgroundSlices(srcImg, ns)
	raster, err := paint.RasterBorderImage(bi, pw, ph, matrix.Vec4Zero())
	if err != nil {
		slog.Warn("nine-slice preview", "error", err)
		noteEl.InnerLabel().SetText(o.host.Messages.Label("editor.content.sprite.preview", "Could not preview the nine-slice. Check the borders and display scale."))
		return
	}
	// Reuse the preview texture while dragging instead of caching a new image
	// for every source pixel the pointer crosses.
	w, h := raster.Rect.Dx(), raster.Rect.Dy()
	tex := o.previewTex
	if tex == nil || tex.Width != w || tex.Height != h {
		tex, err = o.host.TextureCache().InsertRawTexture(textures.GenerateUniqueTextureKey, raster.Pix, w, h, o.config.Filter)
		if err != nil {
			return
		}
		o.previewTex = tex
		o.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			tex.DelayedCreate(device)
		})
		prevEl.UIPanel.SetBackground(tex)
		prevEl.UI.ShaderData().BorderLen = matrix.Vec2Zero()
	} else {
		o.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			tex.WritePixels(device, []rendering.GPUImageWriteRequest{{
				Region: matrix.Vec4i{0, 0, int32(w), int32(h)}, Pixels: raster.Pix,
			}})
		})
	}
	prevEl.UI.Show()
	prevEl.UI.Layout().Scale(pw, ph)
	if ns.EffectiveDisplayScale() != 1 {
		noteEl.InnerLabel().SetText(o.host.Messages.FormatLabel("editor.content.sprite.corners", "UI background corners at {percent}%", localization.Args{"percent": fmt.Sprintf("%g", ns.EffectiveDisplayScale()*100)}))
	} else {
		noteEl.InnerLabel().SetText(fmt.Sprintf("CSS: border-image-slice: %s", ns.BorderImageSliceCSS()))
	}
}

func (o *SpriteEditorOverlay) changeDetectMode(*document.Element) {
	o.updateDetectModeUI()
}

func (o *SpriteEditorOverlay) updateDetectModeUI() {
	mode := o.el("detectMode").UI.ToSelect().Value()
	isColor := mode == string(textures.DetectBackgroundColor)
	o.el("detectAlphaRow").UI.SetVisibility(!isColor)
	o.el("detectColorRows").UI.SetVisibility(isColor)
}

func (o *SpriteEditorOverlay) updateBgSwatch() {
	sw := o.el("bgColorSwatch")
	if sw == nil {
		return
	}
	c := matrix.NewColor(float32(o.bgColor.R)/255, float32(o.bgColor.G)/255, float32(o.bgColor.B)/255, 1)
	sw.UIPanel.SetColor(c)
}

func (o *SpriteEditorOverlay) toggleEyedropper(*document.Element) {
	o.eyedropperOn = !o.eyedropperOn
	if o.eyedropperOn {
		o.el("detectAutoCorner").UI.ToCheckbox().SetCheckedWithoutEvent(false)
	}
	o.updateCanvasHint()
}

func (o *SpriteEditorOverlay) runAutoDetect(*document.Element) {
	opts := textures.DefaultDetectOptions()
	if o.el("detectMode").UI.ToSelect().Value() == string(textures.DetectBackgroundColor) {
		opts.Mode = textures.DetectBackgroundColor
		opts.AutoSampleCorner = o.el("detectAutoCorner").UI.ToCheckbox().IsChecked()
		opts.BackgroundColor = o.bgColor
		if tol, err := strconv.Atoi(strings.TrimSpace(o.el("detectTolerance").UI.ToInput().Text())); err == nil && tol >= 0 {
			opts.ColorTolerance = uint8(min(255, tol))
		}
	} else {
		opts.Mode = textures.DetectAlpha
		if a, err := strconv.Atoi(strings.TrimSpace(o.el("detectAlphaMin").UI.ToInput().Text())); err == nil && a > 0 {
			opts.AlphaThreshold = uint8(min(255, a))
		}
	}
	if merge, err := strconv.Atoi(strings.TrimSpace(o.el("detectMerge").UI.ToInput().Text())); err == nil && merge >= 0 {
		opts.MergeDistance = merge
	}
	if minSz, err := strconv.Atoi(strings.TrimSpace(o.el("detectMinSize").UI.ToInput().Text())); err == nil && minSz > 0 {
		opts.MinWidth = minSz
		opts.MinHeight = minSz
	}
	opts.NamePrefix = sanitizePrefix(o.config.TextureName)
	detected := textures.DetectSprites(o.img, opts)
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.detect", "auto-detect sprites"))
	o.meta.IsSprite = true
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	o.meta.Sprites = textures.MergeWithExisting(o.meta.Sprites, detected)
	o.pruneInvalidAnimationFrames()
	o.selectSingleSprite(0)
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.layoutCanvas()
	o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.found", "Auto-detected sprites: {count}", localization.Args{"count": len(o.meta.Sprites)}))
}

func (o *SpriteEditorOverlay) runGridSlice(*document.Element) {
	cols, _ := strconv.Atoi(strings.TrimSpace(o.el("gridCols").UI.ToInput().Text()))
	rows, _ := strconv.Atoi(strings.TrimSpace(o.el("gridRows").UI.ToInput().Text()))
	if cols <= 0 || rows <= 0 {
		o.setStatus(o.host.Messages.Label("editor.content.enterPositiveColumnsAndRowsForGridSlicing", "Enter positive Columns and Rows for grid slicing"))
		return
	}
	opts := textures.GridSliceOptions{
		Cols:       cols,
		Rows:       rows,
		SkipEmpty:  o.el("gridSkipEmpty").UI.ToCheckbox().IsChecked(),
		NamePrefix: sanitizePrefix(o.config.TextureName),
	}
	if o.el("detectMode").UI.ToSelect().Value() == string(textures.DetectBackgroundColor) {
		opts.Mode = textures.DetectBackgroundColor
		opts.BgColor = o.bgColor
		if o.el("detectAutoCorner").UI.ToCheckbox().IsChecked() {
			opts.BgColor = o.img.NRGBAAt(0, 0)
		}
		if tol, err := strconv.Atoi(strings.TrimSpace(o.el("detectTolerance").UI.ToInput().Text())); err == nil && tol >= 0 {
			opts.Tolerance = uint8(min(255, tol))
		}
	}
	sliced := textures.SliceGrid(o.img, o.img.Bounds().Dx(), o.img.Bounds().Dy(), opts)
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.grid", "grid slice"))
	o.meta.IsSprite = true
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	o.meta.Sprites = textures.MergeWithExisting(o.meta.Sprites, sliced)
	o.pruneInvalidAnimationFrames()
	o.selectSingleSprite(0)
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.layoutCanvas()
	o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.gridCount", "Grid {grid} · Sprites sliced: {count}", localization.Args{"grid": fmt.Sprintf("%dx%d", cols, rows), "count": len(o.meta.Sprites)}))
}

func (o *SpriteEditorOverlay) selectSingleSprite(idx int) {
	clear(o.multiSelected)
	if idx >= 0 && idx < len(o.meta.Sprites) {
		o.selectedSprite = idx
		o.multiSelected[idx] = true
	} else {
		o.selectedSprite = -1
	}
}

func (o *SpriteEditorOverlay) selectSpriteIndex(idx int, shift, ctrl bool) {
	if idx < 0 || idx >= len(o.meta.Sprites) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.selection", "selection"))
	if ctrl {
		if o.multiSelected[idx] {
			delete(o.multiSelected, idx)
			if o.selectedSprite == idx {
				o.selectedSprite = o.firstSelectedSprite()
			}
		} else {
			o.multiSelected[idx] = true
			o.selectedSprite = idx
		}
	} else if shift {
		if o.multiSelected[idx] && len(o.multiSelected) > 1 {
			delete(o.multiSelected, idx)
			if o.selectedSprite == idx {
				o.selectedSprite = o.firstSelectedSprite()
			}
		} else {
			o.multiSelected[idx] = true
			o.selectedSprite = idx
		}
	} else {
		o.selectSingleSprite(idx)
	}
	o.ensureSelectedSpritePage()
	o.refreshSpriteSelectionUI()
	o.overlayDirty = true
}

func (o *SpriteEditorOverlay) selectSpriteRow(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-index"))
	if err != nil || idx < 0 || idx >= len(o.meta.Sprites) {
		return
	}
	kb := &o.host.Window.Keyboard
	if kb.HasCtrlOrMeta() {
		o.selectSpriteIndex(idx, false, false)
		o.focusSprites([]int{idx})
		return
	}
	o.selectSpriteIndex(idx, kb.HasShift(), false)
}

func (o *SpriteEditorOverlay) dblClickSpriteRow(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-index"))
	if err != nil || idx < 0 || idx >= len(o.meta.Sprites) {
		return
	}
	o.selectSpriteIndex(idx, false, false)
	o.focusSprites([]int{idx})
}

func (o *SpriteEditorOverlay) focusSelectedSprites() {
	var indices []int
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) {
			indices = append(indices, idx)
		}
	}
	if len(indices) == 0 && o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites) {
		indices = []int{o.selectedSprite}
	}
	if len(indices) == 0 {
		o.zoomFit(nil)
		return
	}
	o.focusSprites(indices)
}

func (o *SpriteEditorOverlay) firstSelectedSprite() int {
	best := -1
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) && (best < 0 || idx < best) {
			best = idx
		}
	}
	return best
}

func (o *SpriteEditorOverlay) ensureSelectedSpritePage() {
	if o.selectedSprite < 0 || o.selectedSprite >= len(o.meta.Sprites) {
		return
	}
	wantPage := o.selectedSprite / spriteListPageSize
	if wantPage != o.spritePage {
		o.spritePage = wantPage
		o.rebuildSpriteList()
	}
}

func (o *SpriteEditorOverlay) spritePagePrev(*document.Element) {
	if o.spritePage > 0 {
		o.spritePage--
		o.rebuildSpriteList()
	}
}

func (o *SpriteEditorOverlay) spritePageNext(*document.Element) {
	maxPage := (max(1, len(o.meta.Sprites)) - 1) / spriteListPageSize
	if o.spritePage < maxPage {
		o.spritePage++
		o.rebuildSpriteList()
	}
}

func (o *SpriteEditorOverlay) rebuildSpriteList() {
	list := o.el("spriteList")
	tmpl := o.el("spriteListRowTemplate")
	for len(list.Children) > 1 {
		o.doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	total := len(o.meta.Sprites)
	o.el("spriteCountTitle").InnerLabel().SetText(fmt.Sprintf("%s (%d)", o.host.Messages.Label("editor.content.spritesTitle", "Sprites"), total))
	maxPage := (max(1, total) - 1) / spriteListPageSize
	if o.spritePage > maxPage {
		o.spritePage = maxPage
	}
	if o.spritePage < 0 {
		o.spritePage = 0
	}
	start := o.spritePage * spriteListPageSize
	end := min(total, start+spriteListPageSize)
	if end > start {
		rows := o.doc.DuplicateElementRepeatWithoutApplyStyles(tmpl, end-start)
		for i := start; i < end; i++ {
			sp := o.meta.Sprites[i]
			row := rows[i-start]
			row.SetAttribute("data-index", strconv.Itoa(i))
			row.Children[0].InnerLabel().SetText(sp.Name)
			row.Children[1].InnerLabel().SetText(fmt.Sprintf("%dx%d", sp.Width, sp.Height))
			row.UI.Show()
		}
	}
	o.doc.ApplySubtreeStyles(list)
	pager := o.el("spriteListPager")
	pager.UI.SetVisibility(total > spriteListPageSize)
	if total > spriteListPageSize {
		o.el("spritePageLabel").InnerLabel().SetText(fmt.Sprintf("%d-%d / %d", start+1, end, total))
	}
	o.refreshSpriteSelectionUI()
	o.overlayDirty = true
}

func styleSpriteRowElement(row *document.Element, selected bool) {
	if selected {
		row.UIPanel.SetColor(matrix.NewColor(0.255, 0.098, 0.137, 1.0)) // --selected (#411923)
	} else {
		row.UIPanel.SetColor(matrix.NewColor(0.047, 0.055, 0.071, 1.0)) // --base (#0C0E12)
	}
}

func (o *SpriteEditorOverlay) refreshSpriteSelectionUI() {
	list := o.el("spriteList")
	for i := 1; i < len(list.Children); i++ {
		idx, err := strconv.Atoi(list.Children[i].Attribute("data-index"))
		if err != nil {
			continue
		}
		want := o.multiSelected[idx]
		has := list.Children[i].HasClass("selected")
		if want != has {
			if want {
				o.doc.SetElementClassesWithoutApply(list.Children[i], "listRow", "selected")
			} else {
				o.doc.SetElementClassesWithoutApply(list.Children[i], "listRow")
			}
			styleSpriteRowElement(list.Children[i], want)
		}
	}

	hasSel := o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites)
	o.el("selectedSpriteProps").UI.SetVisibility(hasSel)
	if hasSel {
		sp := o.meta.Sprites[o.selectedSprite]
		piv := sp.EffectivePivot()
		o.el("spName").UI.ToInput().SetTextWithoutEvent(sp.Name)
		o.el("spX").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(sp.X))
		o.el("spY").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(sp.Y))
		o.el("spW").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(sp.Width))
		o.el("spH").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(sp.Height))
		o.el("spPivotX").UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(piv[0]), 'f', 2, 32))
		o.el("spPivotY").UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(piv[1]), 'f', 2, 32))
	}
}

func (o *SpriteEditorOverlay) editSelectedSprite(*document.Element) {
	if o.selectedSprite < 0 || o.selectedSprite >= len(o.meta.Sprites) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.edit", "edit sprite"))
	sp := &o.meta.Sprites[o.selectedSprite]
	if name := strings.TrimSpace(o.el("spName").UI.ToInput().Text()); name != "" {
		sp.Name = name
	}
	b := o.img.Bounds()
	if v, err := strconv.Atoi(strings.TrimSpace(o.el("spX").UI.ToInput().Text())); err == nil {
		sp.X = max(0, min(b.Dx()-1, v))
	}
	if v, err := strconv.Atoi(strings.TrimSpace(o.el("spY").UI.ToInput().Text())); err == nil {
		sp.Y = max(0, min(b.Dy()-1, v))
	}
	if v, err := strconv.Atoi(strings.TrimSpace(o.el("spW").UI.ToInput().Text())); err == nil {
		sp.Width = max(1, min(b.Dx()-sp.X, v))
	}
	if v, err := strconv.Atoi(strings.TrimSpace(o.el("spH").UI.ToInput().Text())); err == nil {
		sp.Height = max(1, min(b.Dy()-sp.Y, v))
	}
	px, errX := strconv.ParseFloat(strings.TrimSpace(o.el("spPivotX").UI.ToInput().Text()), 32)
	py, errY := strconv.ParseFloat(strings.TrimSpace(o.el("spPivotY").UI.ToInput().Text()), 32)
	if errX == nil && errY == nil {
		p := [2]float32{float32(matrix.Clamp(float32(px), 0, 1)), float32(matrix.Clamp(float32(py), 0, 1))}
		sp.Pivot = &p
	}
	o.rebuildSpriteList()
	o.overlayDirty = true
}

func (o *SpriteEditorOverlay) setSelectedPivot(px, py float32) {
	if o.selectedSprite < 0 || o.selectedSprite >= len(o.meta.Sprites) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.pivot", "set pivot"))
	p := [2]float32{px, py}
	o.meta.Sprites[o.selectedSprite].Pivot = &p
	o.refreshSpriteSelectionUI()
}

func (o *SpriteEditorOverlay) deleteSelectedSprite(*document.Element) {
	var indices []int
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) {
			indices = append(indices, idx)
		}
	}
	if len(indices) == 0 && o.selectedSprite >= 0 && o.selectedSprite < len(o.meta.Sprites) {
		indices = []int{o.selectedSprite}
	}
	if len(indices) == 0 {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.delete", "delete sprites"))
	slices.Sort(indices)
	for i := len(indices) - 1; i >= 0; i-- {
		delIdx := indices[i]
		o.meta.Sprites = slices.Delete(o.meta.Sprites, delIdx, delIdx+1)
	}
	o.pruneInvalidAnimationFrames()
	nextSel := indices[0]
	if nextSel >= len(o.meta.Sprites) {
		nextSel = len(o.meta.Sprites) - 1
	}
	o.selectSingleSprite(nextSel)
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.overlayDirty = true
	if len(indices) == 1 {
		o.setStatus(o.host.Messages.Label("editor.content.deleted1Sprite", "Deleted 1 sprite"))
	} else {
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.deleted", "Deleted {count} sprites", localization.Args{"count": len(indices)}))
	}
}

func (o *SpriteEditorOverlay) joinSelectedSprites(*document.Element) {
	var indices []int
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) {
			indices = append(indices, idx)
		}
	}
	if len(indices) < 2 {
		o.setStatus(o.host.Messages.Label("editor.content.shiftClickOrShiftDragToSelect2", "Shift+click or Shift+drag to select 2 or more sprites to join"))
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.join", "join sprites"))
	slices.Sort(indices)
	updated, keepIdx, removedKeys := textures.CombineSprites(o.meta.Sprites, indices)
	if keepIdx < 0 {
		return
	}
	o.meta.Sprites = updated
	kept := o.meta.Sprites[keepIdx]

	// Repoint any animation frames referencing merged keys to the combined sprite.
	if len(removedKeys) > 0 {
		removedSet := make(map[string]bool, len(removedKeys))
		for _, k := range removedKeys {
			removedSet[k] = true
		}
		for i := range o.meta.Animations {
			for j := range o.meta.Animations[i].Frames {
				if removedSet[o.meta.Animations[i].Frames[j].SpriteKey] {
					o.meta.Animations[i].Frames[j].SpriteKey = kept.Key
				}
			}
		}
	}

	o.selectSingleSprite(keepIdx)
	o.spritePage = keepIdx / spriteListPageSize
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.overlayDirty = true
	o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.joined", "Joined {count} sprites into {name} ({size})", localization.Args{"count": len(indices), "name": strconv.Quote(kept.Name), "size": fmt.Sprintf("%dx%d", kept.Width, kept.Height)}))
}

func (o *SpriteEditorOverlay) pruneInvalidAnimationFrames() {
	valid := make(map[string]struct{}, len(o.meta.Sprites))
	for _, sp := range o.meta.Sprites {
		valid[sp.Key] = struct{}{}
	}
	for i := range o.meta.Animations {
		frames := o.meta.Animations[i].Frames[:0]
		for _, f := range o.meta.Animations[i].Frames {
			if _, ok := valid[f.SpriteKey]; ok {
				frames = append(frames, f)
			}
		}
		o.meta.Animations[i].Frames = frames
	}
}

func (o *SpriteEditorOverlay) uniqueAnimName(base string) string {
	used := make(map[string]bool, len(o.meta.Animations))
	for _, a := range o.meta.Animations {
		used[a.Name] = true
	}
	if !used[base] {
		return base
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s_%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

func (o *SpriteEditorOverlay) createClipFromSelected(*document.Element) {
	if len(o.meta.Sprites) == 0 {
		o.setStatus(o.host.Messages.Label("editor.content.detectOrDrawSpritesBeforeCreatingAnAnimation", "Detect or draw sprites before creating an animation clip"))
		return
	}
	var indices []int
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) {
			indices = append(indices, idx)
		}
	}
	slices.Sort(indices)
	if len(indices) <= 1 {
		indices = indices[:0]
		for i := range o.meta.Sprites {
			indices = append(indices, i)
		}
	}
	frames := make([]textures.SpriteAnimationFrame, len(indices))
	for i, idx := range indices {
		frames[i] = textures.SpriteAnimationFrame{SpriteKey: o.meta.Sprites[idx].Key, Hold: 1}
	}
	clip := textures.SpriteAnimation{
		Name:   o.uniqueAnimName("clip"),
		FPS:    textures.DefaultAnimationFPS,
		Loop:   "loop",
		Frames: frames,
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.createClip", "create clip"))
	o.meta.IsSprite = true
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	o.meta.Animations = append(o.meta.Animations, clip)
	o.selectedAnim = len(o.meta.Animations) - 1
	o.animElapsed = 0
	o.animLastFrame = -1
	o.rebuildAnimList()
	o.setTab(TabAnimations)
	o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.created", "Created clip {name} · Frames: {count}", localization.Args{"name": strconv.Quote(clip.Name), "count": len(frames)}))
}

func (o *SpriteEditorOverlay) newAnimClip(*document.Element) {
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.newClip", "new clip"))
	clip := textures.SpriteAnimation{
		Name: o.uniqueAnimName("clip"),
		FPS:  textures.DefaultAnimationFPS,
		Loop: "loop",
	}
	o.meta.IsSprite = true
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	o.meta.Animations = append(o.meta.Animations, clip)
	o.selectedAnim = len(o.meta.Animations) - 1
	o.animElapsed = 0
	o.animLastFrame = -1
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) selectAnimRow(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-index"))
	if err != nil || idx < 0 || idx >= len(o.meta.Animations) {
		return
	}
	o.selectedAnim = idx
	o.animElapsed = 0
	o.animLastFrame = -1
	o.refreshAnimSelectionUI()
}

func (o *SpriteEditorOverlay) rebuildAnimList() {
	list := o.el("animList")
	tmpl := o.el("animListRowTemplate")
	for len(list.Children) > 1 {
		o.doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	o.el("animCountTitle").InnerLabel().SetText(fmt.Sprintf("%s (%d)", o.host.Messages.Label("editor.content.clipsTitle", "Animation Clips"), len(o.meta.Animations)))
	if len(o.meta.Animations) > 0 {
		rows := o.doc.DuplicateElementRepeatWithoutApplyStyles(tmpl, len(o.meta.Animations))
		for i, a := range o.meta.Animations {
			rows[i].SetAttribute("data-index", strconv.Itoa(i))
			rows[i].Children[0].InnerLabel().SetText(a.Name)
			rows[i].Children[1].InnerLabel().SetText(o.host.Messages.FormatLabel("editor.content.sprite.frameBadge", "{count}f", localization.Args{"count": len(a.Frames)}))
			rows[i].UI.Show()
		}
	}
	o.doc.ApplySubtreeStyles(list)
	if o.selectedAnim >= len(o.meta.Animations) {
		o.selectedAnim = len(o.meta.Animations) - 1
	}
	o.refreshAnimSelectionUI()
}

func (o *SpriteEditorOverlay) refreshAnimSelectionUI() {
	list := o.el("animList")
	for i := 1; i < len(list.Children); i++ {
		want := i-1 == o.selectedAnim
		if want != list.Children[i].HasClass("selected") {
			if want {
				o.doc.SetElementClassesWithoutApply(list.Children[i], "listRow", "selected")
			} else {
				o.doc.SetElementClassesWithoutApply(list.Children[i], "listRow")
			}
			o.doc.ApplySubtreeStyles(list.Children[i])
		}
	}

	hasAnim := o.selectedAnim >= 0 && o.selectedAnim < len(o.meta.Animations)
	o.el("selectedAnimProps").UI.SetVisibility(hasAnim)
	if !hasAnim {
		return
	}
	a := o.meta.Animations[o.selectedAnim]
	o.el("animName").UI.ToInput().SetTextWithoutEvent(a.Name)
	o.el("animFPS").UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(a.EffectiveFPS()), 'f', -1, 32))
	loop := a.EffectiveLoop()
	o.el("animLoop").UI.ToSelect().PickOptionByLabelWithoutEvent(loop)
	o.rebuildAnimFrameList()
	o.refreshAnimPreviewFrame(true)
}

func (o *SpriteEditorOverlay) rebuildAnimFrameList() {
	list := o.el("animFrameList")
	tmpl := o.el("animFrameRowTemplate")
	for len(list.Children) > 1 {
		o.doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		return
	}
	frames := o.meta.Animations[o.selectedAnim].Frames
	if len(frames) > 0 {
		rows := o.doc.DuplicateElementRepeatWithoutApplyStyles(tmpl, len(frames))
		for i, f := range frames {
			label := f.SpriteKey
			if sp, ok := o.meta.SpriteByKey(f.SpriteKey); ok {
				label = sp.Name
			}
			rows[i].SetAttribute("data-frame", strconv.Itoa(i))
			rows[i].Children[0].InnerLabel().SetText(fmt.Sprintf("%d. %s", i+1, label))
			rows[i].Children[1].SetAttribute("data-frame", strconv.Itoa(i))
			rows[i].Children[2].SetAttribute("data-frame", strconv.Itoa(i))
			rows[i].Children[3].SetAttribute("data-frame", strconv.Itoa(i))
			rows[i].UI.Show()
		}
	}
	o.doc.ApplySubtreeStyles(list)
}

func (o *SpriteEditorOverlay) editSelectedAnim(*document.Element) {
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.editClip", "edit clip"))
	a := &o.meta.Animations[o.selectedAnim]
	if name := strings.TrimSpace(o.el("animName").UI.ToInput().Text()); name != "" {
		a.Name = name
	}
	if fps, err := strconv.ParseFloat(strings.TrimSpace(o.el("animFPS").UI.ToInput().Text()), 32); err == nil && fps > 0 {
		a.FPS = float32(fps)
	}
	a.Loop = o.el("animLoop").UI.ToSelect().Value()
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) toggleAnimPlay(*document.Element) {
	o.animPlaying = !o.animPlaying
	if o.animPlaying {
		o.el("animPlayBtn").InnerLabel().SetText(o.host.Messages.Label("editor.content.pause", "Pause"))
	} else {
		o.el("animPlayBtn").InnerLabel().SetText(o.host.Messages.Label("editor.content.play", "Play"))
	}
}

func (o *SpriteEditorOverlay) addSelectedToAnim(*document.Element) {
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.addFrames", "add frames"))
	var indices []int
	for idx := range o.multiSelected {
		if idx >= 0 && idx < len(o.meta.Sprites) {
			indices = append(indices, idx)
		}
	}
	slices.Sort(indices)
	for _, idx := range indices {
		o.meta.Animations[o.selectedAnim].Frames = append(
			o.meta.Animations[o.selectedAnim].Frames,
			textures.SpriteAnimationFrame{SpriteKey: o.meta.Sprites[idx].Key, Hold: 1},
		)
	}
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) addAllToAnim(*document.Element) {
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.addAll", "add all frames"))
	for _, sp := range o.meta.Sprites {
		o.meta.Animations[o.selectedAnim].Frames = append(
			o.meta.Animations[o.selectedAnim].Frames,
			textures.SpriteAnimationFrame{SpriteKey: sp.Key, Hold: 1},
		)
	}
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) moveFrameUp(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-frame"))
	if err != nil || o.selectedAnim < 0 || idx <= 0 || idx >= len(o.meta.Animations[o.selectedAnim].Frames) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.reorder", "reorder frame"))
	frames := o.meta.Animations[o.selectedAnim].Frames
	frames[idx-1], frames[idx] = frames[idx], frames[idx-1]
	o.rebuildAnimFrameList()
	o.refreshAnimPreviewFrame(true)
}

func (o *SpriteEditorOverlay) moveFrameDown(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-frame"))
	if err != nil || o.selectedAnim < 0 || idx < 0 || idx+1 >= len(o.meta.Animations[o.selectedAnim].Frames) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.reorder", "reorder frame"))
	frames := o.meta.Animations[o.selectedAnim].Frames
	frames[idx+1], frames[idx] = frames[idx], frames[idx+1]
	o.rebuildAnimFrameList()
	o.refreshAnimPreviewFrame(true)
}

func (o *SpriteEditorOverlay) removeAnimFrame(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-frame"))
	if err != nil || o.selectedAnim < 0 || idx < 0 || idx >= len(o.meta.Animations[o.selectedAnim].Frames) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.remove", "remove frame"))
	a := &o.meta.Animations[o.selectedAnim]
	a.Frames = slices.Delete(a.Frames, idx, idx+1)
	o.animLastFrame = -1
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) deleteSelectedAnim(*document.Element) {
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		return
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.deleteClip", "delete clip"))
	o.meta.Animations = slices.Delete(o.meta.Animations, o.selectedAnim, o.selectedAnim+1)
	if o.selectedAnim >= len(o.meta.Animations) {
		o.selectedAnim = len(o.meta.Animations) - 1
	}
	o.rebuildAnimList()
}

func (o *SpriteEditorOverlay) refreshAnimPreviewFrame(force bool) {
	prev := o.el("animPreview")
	lbl := o.el("animFrameLabel")
	if o.selectedAnim < 0 || o.selectedAnim >= len(o.meta.Animations) {
		prev.UI.Hide()
		lbl.InnerLabel().SetText("0 / 0")
		return
	}
	a := o.meta.Animations[o.selectedAnim]
	if len(a.Frames) == 0 {
		prev.UI.Hide()
		lbl.InnerLabel().SetText("0 / 0")
		return
	}
	idx := a.FrameIndexAt(o.animElapsed)
	if idx < 0 || idx >= len(a.Frames) {
		idx = 0
	}
	if !force && idx == o.animLastFrame {
		return
	}
	o.animLastFrame = idx
	lbl.InnerLabel().SetText(fmt.Sprintf("%d / %d", idx+1, len(a.Frames)))
	sp, ok := o.meta.SpriteByKey(a.Frames[idx].SpriteKey)
	if !ok {
		prev.UI.Hide()
		return
	}
	// Fit sprite aspect ratio into 92x92 preview area.
	maxBox := float32(92)
	scale := min(maxBox/float32(max(1, sp.Width)), maxBox/float32(max(1, sp.Height)))
	pw := max(8, float32(sp.Width)*scale)
	ph := max(8, float32(sp.Height)*scale)
	prev.UI.Show()
	prev.UI.Layout().Scale(pw, ph)
	prev.UIPanel.SetBackground(o.tex)
	prev.UI.ShaderData().BorderLen = matrix.Vec2Zero()
	uvs := sp.ShaderUVs(o.img.Bounds().Dx(), o.img.Bounds().Dy())
	prev.UI.ShaderData().UVs = matrix.NewVec4(uvs[0], uvs[1], uvs[2], uvs[3])
}

func (o *SpriteEditorOverlay) clickCancel(*document.Element) {
	o.Close()
	if o.config.OnCancel != nil {
		o.config.OnCancel()
	}
}

func (o *SpriteEditorOverlay) clickSave(*document.Element) {
	if err := o.meta.Validate(); err != nil {
		slog.Warn("invalid sprite metadata", "error", err)
		o.setStatus(spriteDiagnostic(o.host.Messages, err))
		return
	}
	out := o.meta.Clone()
	o.Close()
	if o.config.OnSave != nil {
		o.config.OnSave(out)
	}
}

func sanitizePrefix(name string) string {
	base := strings.TrimSpace(name)
	if idx := strings.LastIndex(base, "."); idx > 0 {
		base = base[:idx]
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "sprite"
	}
	return strings.ToLower(res)
}
