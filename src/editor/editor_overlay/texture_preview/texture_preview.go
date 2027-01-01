/******************************************************************************/
/* texture_preview.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package texture_preview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const (
	checkerTextureKey = "editor/generated/texture_preview_checker"
	checkerTilePx     = float32(24.0) // 2x2 squares -> 12 CSS px per square
)

type Config struct {
	AssetID string
	Name    string
	Filter  textures.Filter
	OnClose func()
}

type templateData struct {
	Name string
}

// Overlay is a read-only, interactive modal viewer for inspecting a texture asset
// at its original aspect ratio with checkerboard transparency backing.
type Overlay struct {
	host         *engine.Host
	uiMan        ui.Manager
	doc          *document.Document
	cfg          Config
	view         viewState
	checkerTex   *rendering.Texture
	texW         int
	texH         int
	loaded       bool
	loadErr      string
	dragging     bool
	dragStart    matrix.Vec2
	dragStartPan matrix.Vec2
	dpi          float32
	updateId     engine.UpdateId
	keyCbId      hid.KeyCallbackId
	closed       bool
}

// FilterFromName converts a content database filter string into a texture filter constant.
func FilterFromName(name string) textures.Filter {
	if strings.EqualFold(name, "Nearest") {
		return textures.TextureFilterNearest
	}
	return textures.TextureFilterLinear
}

// Show creates and displays the texture preview overlay.
func Show(host *engine.Host, cfg Config) (*Overlay, error) {
	defer tracing.NewRegion("texture_preview.Show").End()
	if cfg.Name == "" {
		cfg.Name = cfg.AssetID
	}
	o := &Overlay{
		host: host,
		cfg:  cfg,
		dpi:  host.UIScale(),
	}
	o.uiMan.Init(host)
	var err error
	o.doc, err = markup.DocumentFromHTMLAsset(&o.uiMan, "editor/ui/overlay/texture_preview.go.html",
		templateData{Name: cfg.Name}, map[string]func(*document.Element){
			"clickFit":   o.clickFit,
			"clickClose": o.clickClose,
		})
	if err != nil {
		o.uiMan.Shutdown()
		return nil, err
	}
	o.hideEl("checkerBg")
	o.hideEl("previewImage")
	o.doc.Clean()
	o.syncViewport()

	o.checkerTex = ensureCheckerTexture(host)
	o.updateId = host.Updater.AddUpdate(o.update)
	if host.Window != nil {
		o.keyCbId = host.Window.Keyboard.AddKeyCallback(o.onKey)
	}
	o.startLoad()
	return o, nil
}

func (o *Overlay) IsOpen() bool   { return !o.closed }
func (o *Overlay) IsLoaded() bool { return o.loaded }
func (o *Overlay) ErrorText() string {
	return o.loadErr
}
func (o *Overlay) Zoom() float32                   { return o.view.zoom }
func (o *Overlay) FitZoom() float32                { return o.view.fitZoom }
func (o *Overlay) ZoomPercent() int                { return o.view.ZoomPercent() }
func (o *Overlay) Pan() matrix.Vec2                { return o.view.pan }
func (o *Overlay) ImageRect() (x, y, w, h float32) { return o.view.ImageRect() }
func (o *Overlay) TextureSize() (int, int)         { return o.texW, o.texH }
func (o *Overlay) Fit()                            { o.clickFit(nil) }

func (o *Overlay) Element(id string) *document.Element {
	if o.doc == nil {
		return nil
	}
	el, _ := o.doc.GetElementById(id)
	return el
}

// Close destroys the overlay UI resources and invokes OnClose once.
// Shared textures in TextureCache are intentionally preserved.
func (o *Overlay) Close() {
	o.closeInternal(true)
}

// CloseSilent destroys the overlay UI resources without invoking OnClose.
func (o *Overlay) CloseSilent() {
	o.closeInternal(false)
}

func (o *Overlay) closeInternal(notify bool) {
	defer tracing.NewRegion("texture_preview.Close").End()
	if o.closed {
		return
	}
	o.closed = true
	o.dragging = false
	if o.updateId != 0 && o.host != nil {
		o.host.Updater.RemoveUpdate(&o.updateId)
		o.updateId = 0
	}
	if o.keyCbId != 0 && o.host != nil && o.host.Window != nil {
		o.host.Window.Keyboard.RemoveKeyCallback(o.keyCbId)
		o.keyCbId = 0
	}
	if o.doc != nil {
		o.doc.Destroy()
		o.doc = nil
	}
	o.uiMan.Shutdown()
	if notify && o.cfg.OnClose != nil {
		onClose := o.cfg.OnClose
		o.cfg.OnClose = nil
		onClose()
	}
}

func (o *Overlay) clickClose(*document.Element) {
	o.Close()
}

func (o *Overlay) clickFit(*document.Element) {
	if o.closed || !o.loaded {
		return
	}
	o.syncViewport()
	o.view.Fit()
	o.updateZoomLabel()
	o.layoutCanvas()
}

func (o *Overlay) onKey(key int, state hid.KeyState) {
	if o.closed || key != hid.KeyboardKeyEscape {
		return
	}
	if state != hid.KeyStateDown && state != hid.KeyStatePressedAndReleased {
		return
	}
	// Closing removes keyboard callbacks, so wait until dispatch finishes.
	o.host.RunNextFrame(o.Close)
}

func (o *Overlay) startLoad() {
	id := strings.TrimSpace(o.cfg.AssetID)
	if id == "" {
		o.showError(o.host.Messages.Label("editor.dialog.missingAsset", "missing asset ID"))
		return
	}
	filter := o.cfg.Filter
	host := o.host
	// goroutine
	go func() {
		tex, err := host.TextureCache().TextureWithPriority(id, filter, rendering.TextureUploadPriorityHigh)
		if err == nil && tex != nil {
			// Inspect pending CPU pixels before GPU upload; UI also enables blending unconditionally.
			tex.ReadPendingDataForTransparency()
		}
		host.RunOnMainThread(func() {
			if o.closed || o.doc == nil {
				return
			}
			if err != nil {
				o.showError(err.Error())
				return
			}
			if tex == nil || tex.Width <= 0 || tex.Height <= 0 {
				o.showError(o.host.Messages.Label("editor.dialog.invalidDimensions", "texture has invalid dimensions"))
				return
			}
			o.applyTexture(tex)
		})
	}()
}

func (o *Overlay) applyTexture(tex *rendering.Texture) {
	o.texW = tex.Width
	o.texH = tex.Height
	o.loaded = true
	o.loadErr = ""
	o.hideEl("previewStatus")

	if dims := o.Element("previewDims"); dims != nil {
		dims.InnerLabel().SetText(fmt.Sprintf("%dx%d px", tex.Width, tex.Height))
	}
	if bg := o.Element("checkerBg"); bg != nil && o.checkerTex != nil {
		bg.UIPanel.SetBackground(o.checkerTex)
		bg.UIPanel.SetColor(matrix.ColorWhite())
		bg.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		bg.UI.Show()
	}
	if img := o.Element("previewImage"); img != nil {
		img.UIPanel.SetBackground(tex)
		img.UIPanel.SetColor(matrix.ColorWhite())
		img.UIPanel.SetUseBlending(true)
		img.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		img.UI.ShaderData().UVs = matrix.NewVec4(0, 0, 1, 1)
		img.UI.Show()
	}

	o.doc.Clean()
	o.syncViewport()
	o.view.SetTextureSize(float32(tex.Width), float32(tex.Height))
	o.updateZoomLabel()
	o.layoutCanvas()
}

func (o *Overlay) showError(msg string) {
	o.loaded = false
	o.loadErr = msg
	o.hideEl("checkerBg")
	o.hideEl("previewImage")
	if dims := o.Element("previewDims"); dims != nil {
		dims.InnerLabel().SetText("-")
	}
	if zoom := o.Element("previewZoom"); zoom != nil {
		zoom.InnerLabel().SetText("-")
	}
	if status := o.Element("previewStatus"); status != nil {
		text := "Failed to load texture: " + msg
		if m := o.host.Messages; m != nil {
			text = m.Format("editor.dialog.textureFailed", localization.Args{"reason": msg})
		}
		status.InnerLabel().SetText(text)
		o.doc.SetElementClasses(status, "previewStatus", "error")
		status.UI.Show()
	}
}

func (o *Overlay) hideEl(id string) {
	if el := o.Element(id); el != nil {
		el.UI.Hide()
	}
}

func (o *Overlay) syncViewport() bool {
	vp := o.Element("previewViewport")
	if vp == nil {
		return false
	}
	size := vp.UI.Layout().PixelSize()
	dpi := o.host.UIScale()
	if dpi <= 0 {
		dpi = 1
	}
	o.dpi = dpi
	return o.view.SetViewport(float32(size.X()), float32(size.Y()), fitPaddingPx*dpi)
}

func (o *Overlay) update(float64) {
	if o.closed || o.doc == nil {
		return
	}
	resized := o.syncViewport()
	if !o.loaded {
		return
	}
	if resized {
		o.updateZoomLabel()
		o.layoutCanvas()
	}
	o.handlePointer()
}

func (o *Overlay) viewportLocalPointer() (matrix.Vec2, bool) {
	vp := o.Element("previewViewport")
	if vp == nil {
		return matrix.Vec2Zero(), false
	}
	mp := o.host.Window.NavigationPosition()
	vx, vy, vw, vh := vp.UI.ScreenBounds()
	local := matrix.NewVec2(mp.X()-matrix.Float(vx), mp.Y()-matrix.Float(vy))
	inside := vw > 0 && vh > 0 && local.X() >= 0 && local.Y() >= 0 && local.X() <= matrix.Float(vw) && local.Y() <= matrix.Float(vh)
	return local, inside
}

func (o *Overlay) handlePointer() {
	if o.host.Window == nil {
		return
	}
	m := &o.host.Window.Mouse
	local, inside := o.viewportLocalPointer()

	if !o.dragging {
		if g, ok := o.host.Window.Navigation.Take(o, inside); ok {
			if g.Scale != 1 {
				o.view.ZoomAt(o.view.zoom*float32(g.Scale), g.BeforePan(local))
			}
			o.view.PanBy(g.Pan)
			o.updateZoomLabel()
			o.layoutCanvas()
		}
	}
	if inside && m.Scrolled() {
		if o.view.ZoomWheel(float32(m.Scroll().Y()), local) {
			o.updateZoomLabel()
			o.layoutCanvas()
		}
	}

	if !o.dragging && inside && m.ButtonState(hid.MouseButtonLeft) == hid.MousePress {
		o.dragging = true
		o.dragStart = local
		o.dragStartPan = o.view.pan
		return
	}
	if o.dragging {
		if m.Held(hid.MouseButtonLeft) {
			targetPan := o.dragStartPan.Add(local.Subtract(o.dragStart))
			if o.view.PanBy(targetPan.Subtract(o.view.pan)) {
				o.layoutCanvas()
			}
		} else {
			o.dragging = false
		}
	}
}

func (o *Overlay) updateZoomLabel() {
	if el := o.Element("previewZoom"); el != nil {
		el.InnerLabel().SetText(fmt.Sprintf("%d%%", o.view.ZoomPercent()))
	}
}

func (o *Overlay) layoutCanvas() {
	if o.closed || o.doc == nil || !o.loaded {
		return
	}
	tx, ty, tw, th := o.view.ImageRect()
	if bg := o.Element("checkerBg"); bg != nil {
		bg.UI.Layout().Scale(tw, th)
		bg.UI.Layout().SetOffset(tx, ty)
		tile := max(float32(1), checkerTilePx*o.dpi)
		bg.UI.ShaderData().UVs = matrix.NewVec4(0, 0, tw/tile, th/tile)
	}
	if img := o.Element("previewImage"); img != nil {
		img.UI.Layout().Scale(tw, th)
		img.UI.Layout().SetOffset(tx, ty)
		img.UI.ShaderData().UVs = matrix.NewVec4(0, 0, 1, 1)
	}
}

func ensureCheckerTexture(host *engine.Host) *rendering.Texture {
	if host == nil || !host.HasRenderer() {
		return nil
	}
	if tex, ok := host.TextureCache().Find(checkerTextureKey, textures.TextureFilterNearest); ok {
		return tex
	}
	const sz = 16
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	c1 := color.NRGBA{R: 45, G: 51, B: 62, A: 255}
	c2 := color.NRGBA{R: 27, G: 31, B: 39, A: 255}
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			if ((x/8)+(y/8))%2 == 0 {
				img.SetNRGBA(x, y, c1)
			} else {
				img.SetNRGBA(x, y, c2)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	tex, err := host.TextureCache().InsertRawTextureWithPriority(
		checkerTextureKey, buf.Bytes(), 0, 0, textures.TextureFilterNearest, rendering.TextureUploadPriorityHigh)
	if err != nil {
		return nil
	}
	return tex
}
