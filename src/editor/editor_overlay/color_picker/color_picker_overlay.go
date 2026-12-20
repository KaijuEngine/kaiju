/******************************************************************************/
/* color_picker_overlay.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package color_picker

import (
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
)

type ColorPicker struct {
	doc          *document.Document
	uiMan        ui.Manager
	keyCallback  hid.KeyCallbackId
	r            *document.Element
	g            *document.Element
	b            *document.Element
	hex          *document.Element
	previewPanel *document.Element
	colorHue     *document.Element
	colorValue   *document.Element
	hueCursor    *document.Element
	valueCursor  *document.Element
	config       Config
	selection    HSV
	value        matrix.Color8
}

type HSV struct {
	h float32
	s float32
	v float32
}

type Config struct {
	Color    matrix.Color
	OnAccept func(color matrix.Color)
	OnCancel func()
}

func Show(host *engine.Host, config Config) (*ColorPicker, error) {
	defer tracing.NewRegion("color_picker.Show").End()
	p := &ColorPicker{config: config}
	p.uiMan.Init(host)
	var err error
	p.doc, err = markup.DocumentFromHTMLAsset(&p.uiMan, "editor/ui/overlay/color_picker_overlay.go.html",
		nil, map[string]func(*document.Element){
			"startPick":                p.startPick,
			"inputChangeUpdatePreview": p.inputChangeUpdatePreview,
			"clickAccept":              p.clickAccept,
			"clickCancel":              p.clickCancel,
		})
	if err != nil {
		return p, err
	}
	p.r, _ = p.doc.GetElementById("r")
	p.g, _ = p.doc.GetElementById("g")
	p.b, _ = p.doc.GetElementById("b")
	p.hex, _ = p.doc.GetElementById("hex")
	p.colorValue, _ = p.doc.GetElementById("colorPickerValue")
	p.valueCursor, _ = p.doc.GetElementById("colorPickerValueCursor")
	p.colorHue, _ = p.doc.GetElementById("colorPicker")
	p.hueCursor, _ = p.doc.GetElementById("cursorHue")
	p.previewPanel, _ = p.doc.GetElementById("preview")
	p.hueCursor.UI.ToPanel().AllowClickThrough()
	p.valueCursor.UI.ToPanel().AllowClickThrough()
	p.doc.Clean()
	p.setPreviewsToColor(config.Color)
	p.updateAllInputs()
	p.keyCallback = host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) {
			// Closing removes keyboard callbacks, so wait until dispatch finishes.
			host.RunNextFrame(func() { p.clickCancel(nil) })
		}
	})
	return p, err
}

func (p *ColorPicker) Close() {
	defer tracing.NewRegion("ColorPicker.Close").End()
	if p.doc == nil {
		return
	}
	host := p.uiMan.Host
	host.Window.Keyboard.RemoveKeyCallback(p.keyCallback)
	host.Window.CursorStandard()
	p.doc.Destroy()
	p.doc = nil
}

func (p *ColorPicker) rgbFromInputs() matrix.Color8 {
	rF, _ := strconv.ParseFloat(p.r.UI.ToInput().Text(), 64)
	gF, _ := strconv.ParseFloat(p.g.UI.ToInput().Text(), 64)
	bF, _ := strconv.ParseFloat(p.b.UI.ToInput().Text(), 64)
	return matrix.Color8{
		uint8(math.Floor(rF)),
		uint8(math.Floor(gF)),
		uint8(math.Floor(bF)),
		0xFF,
	}
}

// hueColor follows the six equal segments of the hue strip.
func hueColor(degrees float32) matrix.Color {
	h := degrees / 60
	return matrix.NewColor(
		float32(matrix.Clamp(matrix.Abs(h-3)-1, 0, 1)),
		float32(matrix.Clamp(2-matrix.Abs(h-2), 0, 1)),
		float32(matrix.Clamp(2-matrix.Abs(h-4), 0, 1)), 1)
}

func (p *ColorPicker) setPreviewsToColor(color matrix.Color) {
	hsv := rgb2hsv(color.R(), color.G(), color.B())
	if hsv.s == 0 {
		// An achromatic value has no hue. Keep the user's place on the strip.
		hsv.h = p.selection.h
	}
	p.selection = hsv
	p.value = color.AsColor8()
	p.value.SetA(255)
	p.updatePreview()
}

func markerOffset(fraction, length, size float32) float32 {
	return float32(matrix.Clamp(fraction*length-size/2, 0, max(0, length-size)))
}

func (p *ColorPicker) updatePreview() {
	hue := hueColor(p.selection.h)
	strip := p.colorHue.UI.Layout().PixelSize()
	handle := p.hueCursor.UI.Layout().PixelSize()
	p.hueCursor.UI.Layout().SetOffsetX(markerOffset(p.selection.h/360, float32(strip.X()), float32(handle.X())))
	p.hueCursor.UIPanel.SetColor(hue)

	field := p.colorValue.UI.Layout().PixelSize()
	marker := p.valueCursor.UI.Layout().PixelSize()
	p.valueCursor.UI.Layout().SetOffset(
		markerOffset(1-p.selection.s, float32(field.X()), float32(marker.X())),
		markerOffset(1-p.selection.v, float32(field.Y()), float32(marker.Y())))
	p.colorValue.UIPanel.SetColor(hue)
	p.valueCursor.UIPanel.SetColor(p.value.AsColor())
	p.previewPanel.UIPanel.SetColor(p.value.AsColor())
}

func (p *ColorPicker) updateRGBInputs(r, g, b uint8) {
	defer tracing.NewRegion("ColorPicker.updateRGBInputs").End()
	p.r.UI.ToInput().SetTextWithoutEvent(fmt.Sprintf("%d", r))
	p.g.UI.ToInput().SetTextWithoutEvent(fmt.Sprintf("%d", g))
	p.b.UI.ToInput().SetTextWithoutEvent(fmt.Sprintf("%d", b))
}

func (p *ColorPicker) updateHexInput(r, g, b uint8) {
	defer tracing.NewRegion("ColorPicker.updateHexInput").End()
	p.hex.UI.ToInput().SetTextWithoutEvent(rgb2hex(r, g, b))
}

func (p *ColorPicker) updateAllInputs() {
	defer tracing.NewRegion("ColorPicker.updateAllInputs").End()
	rgb := p.value
	p.updateRGBInputs(rgb.R(), rgb.G(), rgb.B())
	p.updateHexInput(rgb.R(), rgb.G(), rgb.B())
}

func (p *ColorPicker) startPick(e *document.Element) {
	p.pickColor(e)
	// Move events stop at the edge. Keep sampling the control that received
	// the press, even when the cursor crosses the other control.
	host := p.uiMan.Host
	var drag func()
	drag = func() {
		if p.doc == nil || !e.UI.IsDown() || !host.Window.Cursor.Held() {
			return
		}
		if host.Window.Cursor.Moved() {
			p.pickColor(e)
		}
		host.RunNextFrame(drag)
	}
	host.RunNextFrame(drag)
}

func (p *ColorPicker) pickColor(e *document.Element) {
	pos, ok := e.UI.CursorPositionInBox()
	if !ok {
		return
	}
	if e == p.colorHue {
		p.selection.h = float32(matrix.Clamp(pos.X(), 0, 1) * 360)
	} else {
		// The value shader fades from full saturation to white, then down to black.
		p.selection.s = float32(matrix.Clamp(1-pos.X(), 0, 1))
		p.selection.v = float32(matrix.Clamp(1-pos.Y(), 0, 1))
	}
	color := matrix.ColorMix(matrix.ColorWhite(), hueColor(p.selection.h), p.selection.s)
	p.value = matrix.ColorMix(matrix.ColorBlack(), color, p.selection.v).AsColor8()
	p.updatePreview()
	p.updateAllInputs()
}

func (p *ColorPicker) clickAccept(*document.Element) {
	defer tracing.NewRegion("ColorPicker.clickAccept").End()
	p.config.OnAccept(p.value.AsColor())
	p.Close()
}

func (p *ColorPicker) clickCancel(*document.Element) {
	defer tracing.NewRegion("ColorPicker.clickCancel").End()
	if p.doc == nil {
		return
	}
	if p.config.OnCancel != nil {
		p.config.OnCancel()
	}
	p.Close()
}

func (p *ColorPicker) inputChangeUpdatePreview(e *document.Element) {
	var rgb matrix.Color8
	if e == p.hex {
		rgb = hex2rgb(e.UI.ToInput().Text())
		p.updateRGBInputs(rgb.R(), rgb.G(), rgb.B())
	} else {
		rgb = p.rgbFromInputs()
		p.updateHexInput(rgb.R(), rgb.G(), rgb.B())
	}
	p.setPreviewsToColor(rgb.AsColor())
}

func rgb2hsv(r, g, b float32) HSV {
	const eps = 1e-6
	lo := r
	if g < lo {
		lo = g
	}
	if b < lo {
		lo = b
	}
	hi := r
	if g > hi {
		hi = g
	}
	if b > hi {
		hi = b
	}
	v := hi
	delta := hi - lo
	if delta <= eps {
		return HSV{h: -1, s: 0, v: v}
	}
	var s float32
	if hi > eps {
		s = delta / hi
	} else {
		s = 0
	}
	var h float32
	switch {
	case math.Abs(float64(r-hi)) < eps:
		h = (g - b) / delta
	case math.Abs(float64(g-hi)) < eps:
		h = 2 + (b-r)/delta
	default:
		h = 4 + (r-g)/delta
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return HSV{h: h, s: s, v: v}
}

func safeHex(hex string) string {
	if len(hex) == 6 {
		return hex
	}
	if len(hex) < 6 {
		padded := fmt.Sprintf("%6s", hex)
		return strings.ReplaceAll(padded, " ", "0")
	}
	return hex[:6]
}

func rgb2hex(r, g, b uint8) string {
	return fmt.Sprintf("%02x%02x%02x", r, g, b)
}

func hex2rgb(hex string) matrix.Color8 {
	sHex := safeHex(hex)
	var r, g, b int
	_, err := fmt.Sscanf(sHex, "%02x%02x%02x", &r, &g, &b)
	if err != nil {
		slog.Error("hex2rgb: failed to parse hex string", "hex", sHex, "err", err)
		return matrix.Color8{}
	}
	return matrix.Color8{
		uint8(r),
		uint8(g),
		uint8(b),
		0xFF,
	}
}
